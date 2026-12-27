package desktop

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/favorites"
	"github.com/yeshan333/ios-location-mygo/internal/keychain"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

type dispatcher interface{ Update(func()) }

// nativeApp owns services and UI signals. Workers post UI changes through
// the dispatcher for the window generation that started their work.
type nativeApp struct {
	svc       deviceBackend
	network   *maps.Network
	favorites *favorites.Store
	secrets   keychain.Store
	tiles     *maps.TileManager
	icon      *ui.Bitmap

	windowMu   sync.RWMutex
	win        dispatcher
	generation uint64
	ctx        *ui.Context

	camera     ui.Signal[maps.Camera]
	canvas     ui.Element
	windowSize ui.Size
	dragStart  ui.Point
	dragWorld  [2]float64
	dragMoved  bool

	state        ui.Signal[device.State]
	pairing      ui.Signal[device.PairingState]
	devices      ui.Signal[[]device.Device]
	selectedUDID ui.Signal[string]
	scanning     ui.Signal[bool]
	pairOpen     ui.Signal[bool]

	collapsed     ui.Signal[bool]
	tab           ui.Signal[int]
	logOpen       ui.Signal[bool]
	favFormOpen   ui.Signal[bool]
	favName       ui.Signal[string]
	places        ui.Signal[[]favorites.Favorite]
	copied        ui.Signal[bool]
	resetCopy     func()
	searchQuery   ui.Signal[string]
	searchInput   *ui.TextInputElement
	search        ui.Signal[*searchState]
	layerMenuOpen ui.Signal[bool]
	keyLoadError  error
	proxyDialog   ui.Signal[*proxyDialog]
	addressDialog ui.Signal[*addressDialog]
	addressCache  *cachedAddress
}

func newNativeApp(svc deviceBackend, options maps.Options) *nativeApp {
	a := &nativeApp{svc: svc, network: maps.NewNetwork(options), secrets: options.Secrets}
	a.camera.Set(maps.Camera{Lat: initialCity.lat, Lng: initialCity.lng, Zoom: 13, Layer: maps.LayerGoogleMaps})
	a.svc.SetOnChange(func() { a.post(a.syncBackendState) })
	return a
}

func (a *nativeApp) attachWindow(w dispatcher) {
	a.windowMu.Lock()
	a.generation++
	a.win = w
	a.windowMu.Unlock()
	a.syncBackendState()
	a.reloadFavorites()
}

func (a *nativeApp) detachWindow(w dispatcher) {
	a.windowMu.Lock()
	if a.win != w {
		a.windowMu.Unlock()
		return
	}
	a.generation++
	a.win = nil
	a.windowMu.Unlock()
	a.cleanupWindow()
}

func (a *nativeApp) cleanupWindow() {
	a.clearSearch()
	a.closeAddress()
	a.closeProxy()
	a.addressCache = nil
	if a.resetCopy != nil {
		a.resetCopy()
		a.resetCopy = nil
	}
	a.copied.Set(false)
	a.scanning.Set(false)
	a.layerMenuOpen.Set(false)
	cam := a.camera.Peek()
	cam.Dragging = false
	a.camera.Set(cam)
	a.windowSize = ui.Size{}
	a.ctx = nil
	a.searchInput = nil
	a.canvas = ui.Element{}
}

func (a *nativeApp) shutdown() {
	a.svc.SetOnChange(nil)
	a.windowMu.Lock()
	a.generation++
	a.win = nil
	a.windowMu.Unlock()
	a.cleanupWindow()
	if a.tiles != nil {
		a.tiles.Close()
	}
	a.svc.Shutdown()
}

// Capture this before starting a worker. Check the generation again on
// delivery, because a close can occur after Update queues its callback.
func (a *nativeApp) updateFunc() func(func()) {
	a.windowMu.RLock()
	w, gen := a.win, a.generation
	a.windowMu.RUnlock()
	return func(fn func()) {
		if w != nil {
			w.Update(func() {
				a.windowMu.RLock()
				valid := a.generation == gen
				a.windowMu.RUnlock()
				if valid {
					fn()
				}
			})
		}
	}
}

func (a *nativeApp) post(fn func()) { a.updateFunc()(fn) }
func (a *nativeApp) invalidate()    { a.post(a.refreshMap) }

func (a *nativeApp) toast(message string) {
	if a.ctx != nil {
		a.ctx.Toast(message)
	}
}

func (a *nativeApp) modalOpen() bool {
	return a.pairOpen.Peek() || a.proxyDialog.Peek() != nil || a.addressDialog.Peek() != nil
}

func (a *nativeApp) view() {
	c := ui.Current()
	a.ctx = c
	c.Locale() // Rebuild translated labels when macOS changes the window locale.
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() {
		if !a.modalOpen() {
			a.collapsed.Set(!a.collapsed.Peek())
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		if a.modalOpen() {
			return
		}
		a.collapsed.Set(false)
		c.Post(func() {
			if a.searchInput != nil {
				a.searchInput.Focus()
			}
		})
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.canvasBg)).Children(func() {
		a.buildMapCanvas()
		ui.Show(&a.collapsed, a.buildCollapsedPill, a.buildInspector)
		a.buildLayerBar()
		a.buildMapControls()
		a.buildBottomHUD()
		a.buildAttribution()
		a.buildPairingDialog()
		a.buildProxyDialog()
		a.buildAddressDialog()
	})
}
