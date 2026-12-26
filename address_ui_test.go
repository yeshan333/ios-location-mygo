package main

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

	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

const publicLibrarySample = `{"lat":"40.7532","lon":"-73.9822","address":{"house_number":"476","road":"Fifth Avenue","city":"New York","state":"New York","postcode":"10018","country":"United States","country_code":"us"}}`

func addressTester(a *nativeApp) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		pal := makePalette(c.Theme())
		ui.Column(c).Width(296).Children(func() { a.buildTelemetryCard(c, pal) })
		a.buildAddressDialog(c, pal)
	}, 820, 560)
}

func editAddressField(t *testing.T, tt *ui.Tester, name, value string) {
	t.Helper()
	for _, f := range tt.AccessAll() {
		if f.Role == ui.RoleTextField && f.Name == name {
			b := f.Bounds
			tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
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
		if r.URL.Host != "private.invalid" || r.URL.Path != "/reverse" || args.Get("lat") != "40.753200" || args.Get("lon") != "-73.982200" || args.Get("zoom") != "18" || args.Get("addressdetails") != "1" || args.Get("accept-language") != "en" || r.UserAgent() != mapUserAgent {
			t.Errorf("unexpected reverse query %s", r.URL)
		}
		fmt.Fprint(w, publicLibrarySample)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "http://private.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	updates := make(pendingUpdates, 4)
	a := &nativeApp{svc: NewSpooferService(), win: updates, wgsLat: 40.7532, wgsLng: -73.9822, zoom: 18}
	a.svc.network.settings.Store(&proxySettings{Mode: proxyManual, Address: proxy.URL})
	tt := addressTester(a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	tt.SetClipboard("unchanged")
	click("Copy Coordinates")
	if tt.Clipboard() != "40.753200, -73.982200" || hits.Load() != 0 {
		t.Fatal("copying coordinates must stay local")
	}
	click(locales.AddressLookup())
	updates.next(t)()
	tt.Frame()
	if a.addressDialog == nil || a.addressDialog.err != nil || !tt.HasText("NY") || !tt.HasText("Nominatim") || !tt.HasText(locales.AddressDistance("0")) || tt.HasText(locales.AddressMissing()) {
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
	if a.addressDialog == nil || a.addressDialog.cancel != nil || a.addressDialog.value.Unit != "" || a.addressDialog.value.Street != "476 Fifth Avenue" || hits.Load() != 1 {
		t.Fatal("reopening should reuse the unedited result and discard local edits")
	}
	for _, f := range tt.AccessAll() {
		if strings.Contains(f.Value, "Suite QA") {
			t.Fatal("previous edit survived in the field")
		}
	}
	if a.svc.GetState().Active || a.wgsLat != 40.7532 || a.wgsLng != -73.9822 || a.zoom != 18 {
		t.Fatal("lookup changed map or device")
	}
}

func TestAddressCancellationAndLockedPoint(t *testing.T) {
	q := make(pendingUpdates, 4)
	a := &nativeApp{svc: NewSpooferService(), win: q, wgsLat: 20, wgsLng: 20, state: SpooferState{Active: true, Latitude: 40.7532, Longitude: -73.9822}}
	started := make(chan struct{})
	n := a.svc.network
	n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("lat") == "20.000000" {
			close(started)
			<-r.Context().Done()
			return nil, context.Canceled
		}
		if r.URL.Query().Get("lat") != "40.753200" || r.URL.Query().Get("lon") != "-73.982200" {
			t.Error("wrong locked location")
		}
		return mapResponse(200, []byte(publicLibrarySample)), nil
	})
	tt := addressTester(a)
	clickMapControl(t, tt, locales.AddressLookup())
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no first request")
	}
	tt.Key(0, ui.KeyEscape)
	stale := q.next(t)
	if a.addressDialog != nil {
		t.Fatal("Escape did not dismiss lookup")
	}
	clickMapControl(t, tt, locales.AddressLocked())
	q.next(t)()
	tt.Frame()
	stale()
	tt.Frame()
	if a.addressDialog == nil || !a.addressDialog.locked || a.addressDialog.value.Postal != "10018" || !tt.HasText(locales.AddressLockedTitle()) || a.wgsLat != 20 || a.wgsLng != 20 {
		t.Fatalf("late response displaced locked address: %v", tt.Texts())
	}
}

func TestAddressFailureRetryAndLocalForm(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "https://geocoder.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	q := make(pendingUpdates, 4)
	a := &nativeApp{svc: NewSpooferService(), win: q, wgsLat: 39.952583, wgsLng: -75.165222, billingStore: &testKeychain{entries: map[string]string{}}}
	n := a.svc.network
	var requests atomic.Int32
	n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		switch requests.Add(1) {
		case 1:
			return nil, context.DeadlineExceeded
		case 2:
			if r.URL.Query().Get("lon") != "-75.165222" {
				t.Error("retry changed location")
			}
			return mapResponse(200, []byte(roadOnly)), nil
		default:
			return mapResponse(404, nil), nil
		}
	})
	tt := addressTester(a)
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
	if !tt.HasText(locales.AddressMissing()) || !tt.HasText("PA") {
		t.Fatal("street-only result needs a warning", tt.Texts())
	}
	click(locales.AddressCopy(locales.AddressStreet()))
	if tt.Clipboard() != "North 15th Street" {
		t.Fatal("invented a house number", tt.Clipboard())
	}
	click(locales.AddressDone())
	// A new route must not silently reuse an old provider's successful answer.
	n.settings.Store(&proxySettings{Mode: proxyDirect})
	fetch(locales.AddressLookup())
	if !tt.HasText(locales.AddressEmpty()) {
		t.Fatal("missing the no-result state", tt.Texts())
	}
	click(locales.AddressManual())
	if !tt.HasText(locales.BillingTitle()) || a.addressDialog.value.full() != "" {
		t.Fatal("manual fallback carried a stale result", tt.Texts())
	}
	editAddressField(t, tt, locales.AddressPostal(), "02108")
	click(locales.AddressCopy(locales.AddressPostal()))
	if tt.Clipboard() != "02108" || requests.Load() != 3 {
		t.Fatal("offline form requires the geocoder or lost a leading zero")
	}
}
