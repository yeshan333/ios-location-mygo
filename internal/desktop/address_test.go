package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

const publicLibrarySample = `{"lat":"40.7532","lon":"-73.9822","address":{"house_number":"476","road":"Fifth Avenue","city":"New York","state":"New York","postcode":"10018","country":"United States","country_code":"us"}}`

func addressTester(t *testing.T, a *nativeApp) *ui.Tester {
	return tester(t, a, func() {
		ui.Column().Style(s.Width(296)).Children(a.buildTelemetryCard)
		a.buildAddressDialog()
	})
}

func editAddressField(t *testing.T, tt *ui.Tester, name, value string) {
	t.Helper()
	for _, f := range tt.AccessAll() {
		if f.Role == ui.RoleTextField && f.Name == name {
			b := f.Bounds
			tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			tt.Command("selectAll")
			tt.Type(value)
			tt.Frame()
			return
		}
	}
	t.Fatalf("missing editable field %s", name)
}

func TestAddressFieldsUseProxyAndCopyLocalEdits(t *testing.T) {
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		args := r.URL.Query()
		if r.URL.Host != "private.invalid" || r.URL.Path != "/reverse" || args.Get("lat") != "40.753200" || args.Get("lon") != "-73.982200" || args.Get("zoom") != "18" || args.Get("addressdetails") != "1" || args.Get("accept-language") != "en" || r.UserAgent() != maps.UserAgent("") {
			t.Errorf("unexpected reverse query %s", r.URL)
		}
		fmt.Fprint(w, publicLibrarySample)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "http://private.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	updates := make(pendingUpdates, 4)
	a := newTestApp(t, updates, maps.Options{})
	a.camera.Set(maps.Camera{Lat: 40.7532, Lng: -73.9822, Zoom: 18})
	saveProxy(t, a.network, maps.ProxySettings{Mode: maps.ProxyManual, Address: proxy.URL})
	tt := addressTester(t, a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	tt.SetClipboard("unchanged")
	click(locales.CopyCoordinates())
	if tt.Clipboard() != "40.753200, -73.982200" || hits.Load() != 0 {
		t.Fatal("copying coordinates must stay local")
	}
	click(locales.AddressLookup())
	updates.next(t)()
	tt.Frame()
	if a.addressDialog.Peek() == nil || a.addressDialog.Peek().result.Peek().err != nil || !tt.HasExactText("NY") || !tt.HasText("Nominatim") || !tt.HasText(locales.AddressDistance("0")) || tt.HasText(locales.AddressMissing()) {
		t.Fatalf("wrong address dialog: %v", tt.Texts())
	}
	editAddressField(t, tt, locales.AddressUnit(), "Suite QA")
	for _, tc := range []struct{ label, value string }{
		{locales.AddressStreet(), "476 Fifth Avenue"}, {locales.AddressUnit(), "Suite QA"},
		{locales.AddressCity(), "New York"}, {locales.AddressState(), "New York"},
		{locales.AddressAbbr(), "NY"}, {locales.AddressPostal(), "10018"}, {locales.AddressCountry(), "United States"},
	} {
		tt.SetClipboard("untouched")
		click(locales.AddressCopy(tc.label))
		if tt.Clipboard() != tc.value || !tt.HasText(locales.AddressCopied(tc.label)) {
			t.Fatalf("%s got %q %v", tc.label, tt.Clipboard(), tt.Texts())
		}
	}
	click(locales.AddressCopyAll())
	if tt.Clipboard() != "476 Fifth Avenue\nSuite QA\nNew York, NY 10018\nUnited States" || !tt.HasText(locales.AddressCopiedAll()) {
		t.Fatalf("wrong block %q", tt.Clipboard())
	}
	tt.FailClipboard(errors.New("clipboard locked"))
	click(locales.AddressCopy(locales.AddressPostal()))
	if !tt.HasText(locales.AddressCopyError()) || tt.HasText(locales.AddressCopiedAll()) {
		t.Fatal("reported success on clipboard failure")
	}
	click(locales.AddressDone())
	click(locales.AddressLookup())
	if a.addressDialog.Peek() == nil || a.addressDialog.Peek().cancel != nil || a.addressDialog.Peek().form.fields().Unit != "" || a.addressDialog.Peek().form.fields().Street != "476 Fifth Avenue" || hits.Load() != 1 {
		t.Fatal("reopening should reuse the unedited result and discard local edits")
	}
	for _, f := range tt.AccessAll() {
		if strings.Contains(f.Value, "Suite QA") {
			t.Fatal("previous edit survived in the field")
		}
	}
	if a.svc.GetState().Active || a.camera.Peek().Lat != 40.7532 || a.camera.Peek().Lng != -73.9822 || a.camera.Peek().Zoom != 18 {
		t.Fatal("lookup changed map or device")
	}
}

func TestAddressBuildingNameOnSecondLine(t *testing.T) {
	const building = "Willow Apartments, East Wing"
	const sample = `{"lat":"51.5000313","lon":"-0.1000645","category":"building","type":"apartments","address":{"building":"Willow Apartments, East Wing","house_number":"1","road":"Example Way","city":"Greater London","state":"England","postcode":"E1 0ZZ","country":"United Kingdom","country_code":"gb"}}`
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "https://local.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	updates := make(pendingUpdates, 2)
	var hits atomic.Int32
	a := newTestApp(t, updates, maps.Options{Transport: testutil.Transport(func(r *http.Request) (*http.Response, error) {
		hits.Add(1)
		if r.URL.Path != "/reverse" || r.URL.Query().Get("lat") != "51.500000" || r.URL.Query().Get("lon") != "-0.100000" {
			t.Errorf("unexpected lookup %s", r.URL)
		}
		return testutil.Response(200, []byte(sample)), nil
	})})
	a.camera.Set(maps.Camera{Lat: 51.5, Lng: -0.1, Zoom: 13})
	tt := addressTester(t, a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.AddressLookup())
	updates.next(t)()
	tt.Frame()
	if got := a.addressDialog.Peek().form.fields(); got.Unit != building || got.Street != "1 Example Way" || !tt.HasText(locales.AddressDistance("6")) {
		t.Fatalf("unexpected address: %+v, screen: %v", got, tt.Texts())
	}
	click(locales.AddressCopy(locales.AddressUnit()))
	if tt.Clipboard() != building {
		t.Fatalf("copied second line %q", tt.Clipboard())
	}
	click(locales.AddressCopyAll())
	if tt.Clipboard() != "1 Example Way\nWillow Apartments, East Wing\nGreater London, England E1 0ZZ\nUnited Kingdom" {
		t.Fatalf("copied address %q", tt.Clipboard())
	}
	editAddressField(t, tt, locales.AddressUnit(), "Suite QA")
	click(locales.AddressCopy(locales.AddressUnit()))
	if tt.Clipboard() != "Suite QA" {
		t.Fatal("could not replace the suggested building")
	}
	click(locales.AddressDone())
	click(locales.AddressLookup())
	if got := a.addressDialog.Peek().form.fields().Unit; got != building || hits.Load() != 1 {
		t.Fatalf("cached line %q, requests %d", got, hits.Load())
	}
}

func TestAddressCancellationAndLockedPoint(t *testing.T) {
	q := make(pendingUpdates, 4)
	started := make(chan struct{})
	tr := testutil.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("lat") == "20.000000" {
			close(started)
			<-r.Context().Done()
			return nil, context.Canceled
		}
		if r.URL.Query().Get("lat") != "40.753200" || r.URL.Query().Get("lon") != "-73.982200" {
			t.Error("wrong locked location")
		}
		return testutil.Response(200, []byte(publicLibrarySample)), nil
	})
	a := newTestApp(t, q, maps.Options{Transport: tr})
	a.camera.Set(maps.Camera{Lat: 20, Lng: 20})
	a.state.Set(device.State{Active: true, Latitude: 40.7532, Longitude: -73.9822})
	tt := addressTester(t, a)
	clickMapControl(t, tt, locales.AddressLookup())
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no first request")
	}
	tt.Key(0, ui.KeyEscape)
	stale := q.next(t)
	if a.addressDialog.Peek() != nil {
		t.Fatal("Escape did not dismiss lookup")
	}
	clickMapControl(t, tt, locales.AddressLocked())
	q.next(t)()
	tt.Frame()
	stale()
	tt.Frame()
	if a.addressDialog.Peek() == nil || !a.addressDialog.Peek().locked || a.addressDialog.Peek().form.fields().Postal != "10018" || !tt.HasText(locales.AddressLockedTitle()) || a.camera.Peek().Lat != 20 || a.camera.Peek().Lng != 20 {
		t.Fatalf("late response displaced locked address: %v", tt.Texts())
	}
}

func TestAddressFailureRetryAndLocalForm(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "https://geocoder.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	q := make(pendingUpdates, 4)
	var requests atomic.Int32
	tr := testutil.Transport(func(r *http.Request) (*http.Response, error) {
		switch requests.Add(1) {
		case 1:
			return nil, context.DeadlineExceeded
		case 2:
			if r.URL.Query().Get("lon") != "-75.165222" {
				t.Error("retry changed location")
			}
			return testutil.Response(200, []byte(testutil.RoadOnly)), nil
		default:
			return testutil.Response(404, nil), nil
		}
	})
	a := newTestApp(t, q, maps.Options{Transport: tr})
	a.camera.Set(maps.Camera{Lat: 39.952583, Lng: -75.165222})
	tt := addressTester(t, a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	fetch := func(label string) {
		t.Helper()
		click(label)
		q.next(t)()
		tt.Frame()
	}
	fetch(locales.AddressLookup())
	if !tt.HasText(locales.SearchTimeout()) || strings.Contains(strings.Join(tt.Texts(), " "), "geocoder.invalid") {
		t.Fatalf("wrong error or full URL shown: %v", tt.Texts())
	}
	fetch(locales.SearchRetry())
	if !tt.HasText(locales.AddressMissing()) || !tt.HasExactText("PA") {
		t.Fatal("street-only result needs a warning", tt.Texts())
	}
	click(locales.AddressCopy(locales.AddressStreet()))
	if tt.Clipboard() != "North 15th Street" {
		t.Fatal("invented a house number", tt.Clipboard())
	}
	click(locales.AddressDone())
	// A new route must not silently reuse an old provider's successful answer.
	saveProxy(t, a.network, maps.ProxySettings{Mode: maps.ProxyDirect})
	fetch(locales.AddressLookup())
	if !tt.HasText(locales.AddressEmpty()) {
		t.Fatal("missing the no-result state", tt.Texts())
	}
	click(locales.AddressManual())
	if !tt.HasText(locales.BillingTitle()) || a.addressDialog.Peek().form.fields().Full() != "" {
		t.Fatal("manual fallback carried a stale result", tt.Texts())
	}
	editAddressField(t, tt, locales.AddressPostal(), "02108")
	click(locales.AddressCopy(locales.AddressPostal()))
	if tt.Clipboard() != "02108" || requests.Load() != 3 {
		t.Fatal("offline form requires the geocoder or lost a leading zero")
	}
}
