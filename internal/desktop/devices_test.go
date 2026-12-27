package desktop

import (
	"context"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

// Each operation notifies the window before returning. Reading the queued
// update in the test also synchronizes access to the captured request.
type recordingDevices struct {
	onChange  func()
	available []device.Device
	state     device.State
	pair      device.PairingState
	request   device.Request
	cleared   string
	stopped   bool
}

func (d *recordingDevices) SetOnChange(f func())                 { d.onChange = f }
func (d *recordingDevices) GetState() device.State               { return d.state }
func (d *recordingDevices) GetPairingState() device.PairingState { return d.pair }
func (d *recordingDevices) ListDevices(context.Context) ([]device.Device, error) {
	return d.available, nil
}
func (d *recordingDevices) Shutdown() { d.stopped = true }

func (d *recordingDevices) SetLocation(_ context.Context, req device.Request) (device.State, error) {
	d.request = req
	result := device.State{Active: true, UDID: req.UDID, Latitude: req.Latitude, Longitude: req.Longitude, Label: req.Label, Method: "remotepairing"}
	d.state = result
	d.onChange()
	return result, nil
}

func (d *recordingDevices) ClearLocation(_ context.Context, udid string) (device.State, error) {
	d.cleared = udid
	result := device.State{}
	d.state = result
	d.onChange()
	return result, nil
}

func (d *recordingDevices) StartWifiPairing(host string) (device.PairingState, error) {
	result := device.PairingState{Active: true, Status: "pin", HostName: host, PIN: "012345"}
	d.pair = result
	d.onChange()
	return result, nil
}

func (d *recordingDevices) StopWifiPairing() device.PairingState {
	result := device.PairingState{Status: "idle"}
	d.pair = result
	d.onChange()
	return result
}

func TestLockAndRestoreSendWGSCoordinatesToSelectedDevice(t *testing.T) {
	q := make(pendingUpdates, 8)
	d := &recordingDevices{available: []device.Device{
		{UDID: "wired", Name: "USB phone", Transport: "usb"},
		{UDID: "target", Name: "Wi-Fi phone", Transport: "wifi"},
	}}
	a := newNativeApp(d, maps.Options{})
	a.attachWindow(q)
	tt := tester(t, a, func() {
		ui.Column().Style(s.Width(296)).Children(func() { a.buildDeviceRow(); a.buildTelemetryCard() })
	})
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.RefreshDevices())
	q.next(t)()
	tt.Frame()
	click(deviceLabel(d.available[0]))
	click(deviceLabel(d.available[1]))
	// The active map projects mainland China to GCJ-02. The iPhone must
	// still receive the original point, including all decimal places.
	const lat, lng = 39.9087212, 116.3974844
	a.setCamera(maps.Camera{Layer: maps.LayerAutoNavi, Lat: lat, Lng: lng, Zoom: 15})
	tt.Frame()
	click(locales.BtnLock())
	q.next(t)() // state notification
	q.next(t)() // command completion
	tt.Frame()
	if d.request.UDID != "target" || d.request.Latitude != lat || d.request.Longitude != lng || !tt.HasExactText(locales.MethodRemote()) || !tt.HasExactText(locales.ToastLocked()) {
		t.Fatalf("wrong lock request or state: %+v, %v", d.request, tt.Texts())
	}
	click(locales.BtnClear())
	q.next(t)()
	q.next(t)()
	tt.Frame()
	if d.cleared != "target" || a.state.Peek().Active || !tt.HasExactText(locales.StatusIdle()) || !tt.HasExactText(locales.ToastCleared()) {
		t.Fatalf("restore went to %q, UI %v", d.cleared, tt.Texts())
	}
	a.shutdown()
	if d.onChange != nil || !d.stopped {
		t.Fatal("shutdown left the device service attached")
	}
}

func TestPairingDialogCancelsAndRefreshesAfterPairing(t *testing.T) {
	q := make(pendingUpdates, 8)
	d := &recordingDevices{}
	a := newNativeApp(d, maps.Options{})
	a.attachWindow(q)
	tt := tester(t, a, func() {
		ui.Column().Style(s.Width(296)).Children(a.buildDeviceRow)
		a.buildPairingDialog()
	})
	start := func() {
		t.Helper()
		clickMapControl(t, tt, locales.WifiPairing())
		q.next(t)()
		tt.Frame()
		if !tt.HasExactText("012 345") || d.pair.HostName != "MacBook-Location" || !tt.HasExactText(locales.PairStep3(d.pair.HostName)) {
			t.Fatalf("missing pairing information: %v", tt.Texts())
		}
	}
	start()
	tt.Key(0, ui.KeyEscape)
	q.next(t)()
	tt.Frame()
	if a.pairOpen.Peek() || d.pair.Status != "idle" || tt.HasExactText("012 345") {
		t.Fatal("dismissal left pairing active")
	}
	start()
	d.available = []device.Device{{UDID: "paired", Name: "New phone", Transport: "wifi"}}
	d.pair = device.PairingState{Status: "paired", DeviceName: "New phone"}
	d.onChange()
	q.next(t)()
	q.next(t)()
	tt.Frame()
	if a.pairOpen.Peek() || a.selectedUDID.Peek() != "paired" || !tt.HasExactText(locales.ToastPaired("New phone")) || !tt.HasExactText(deviceLabel(d.available[0])) {
		t.Fatalf("pairing completion did not close and refresh: %v", tt.Texts())
	}
}
