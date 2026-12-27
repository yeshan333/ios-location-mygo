package desktop

import (
	"encoding/json"
	"errors"
	stdmaps "maps"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/yeshan333/ios-location-mygo/internal/address"
	"github.com/yeshan333/ios-location-mygo/internal/keychain"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

func TestBillingDraftSaveReplaceAndRemove(t *testing.T) {
	store := &testutil.Keychain{Entries: map[string]string{keychain.MapTiler: "unrelated"}}
	var hits atomic.Int32
	tr := testutil.Transport(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("billing fields must stay local")
	})
	a := newTestApp(t, make(pendingUpdates, 4), maps.Options{Transport: tr, Secrets: store})
	a.camera.Set(maps.Camera{Lat: 34, Lng: -118})
	tt := addressTester(t, a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.BillingOpen())
	if !tt.HasText(locales.BillingTitle()) || !tt.HasText(locales.BillingLocal()) {
		t.Fatal("missing local form", tt.Texts())
	}
	tt.SetClipboard("unchanged")
	click(locales.AddressCopyAll())
	if tt.Clipboard() != "unchanged" {
		t.Fatal("blank form cleared clipboard")
	}
	for _, item := range []struct{ label, text string }{
		{locales.AddressStreet(), "12 Example Street"}, {locales.AddressUnit(), "Apt 4"},
		{locales.AddressCity(), "Boston"}, {locales.AddressState(), "MASSACHUSETTS"},
		{locales.AddressPostal(), "02108"}, {locales.AddressCountry(), "United States"},
	} {
		editAddressField(t, tt, item.label, item.text)
	}
	click(locales.AddressCopyAll())
	const block = "12 Example Street\nApt 4\nBoston, MA 02108\nUnited States"
	if tt.Clipboard() != block {
		t.Fatalf("copied %q", tt.Clipboard())
	}
	editAddressField(t, tt, locales.AddressCountry(), "Canada")
	if tt.HasExactText("MA") || tt.HasExactText(locales.AddressCopy(locales.AddressAbbr())) || a.addressDialog.Peek().form.fields().StateCode() != "" {
		t.Fatal("US abbreviation remained after switching country", tt.Texts(), a.addressDialog.Peek().form.fields())
	}
	editAddressField(t, tt, locales.AddressCountry(), "United States")
	click(locales.BillingSave())
	if !tt.HasText(locales.BillingConfirm()) || len(store.Entries) != 1 {
		t.Fatal("unexpected save without confirmation", tt.Texts())
	}
	click(locales.BtnCancel())
	if len(store.Entries) != 1 {
		t.Fatal("cancelled save persisted")
	}
	click(locales.BillingSave())
	editAddressField(t, tt, locales.AddressUnit(), "Suite B")
	if tt.HasText(locales.BillingConfirm()) || len(store.Entries) != 1 {
		t.Fatal("editing did not cancel pending save")
	}
	editAddressField(t, tt, locales.AddressUnit(), "Apt 4")
	click(locales.BillingSave())
	click(locales.BillingConfirm())
	if !tt.HasText(locales.BillingSaved()) || len(store.Entries) != 2 {
		t.Fatal("missing save", tt.Texts())
	}
	saved := store.Entries[keychain.Billing]
	click(locales.AddressDone())
	click(locales.BillingOpen())
	click(locales.AddressCopyAll())
	if tt.Clipboard() != block || !tt.HasExactText("MA") || !tt.HasExactText(locales.AddressCopy(locales.AddressAbbr())) {
		t.Fatalf("reopened address changed: %q", tt.Clipboard())
	}
	editAddressField(t, tt, locales.AddressUnit(), "Suite C")
	click(locales.BillingSave())
	if !tt.HasText(locales.BillingReplace()) || store.Entries[keychain.Billing] != saved {
		t.Fatal("replacement was not gated")
	}
	store.DenyWrite = true
	click(locales.BillingReplace())
	if !tt.HasText(locales.BillingWriteError()) || store.Entries[keychain.Billing] != saved {
		t.Fatal("denied write lost the original")
	}
	store.DenyWrite = false
	click(locales.BillingSave())
	click(locales.BillingReplace())
	if addr, ok, err := address.ReadBilling(store); err != nil || !ok || addr.Unit != "Suite C" {
		t.Fatal("confirmed replacement missing")
	}
	click(locales.BillingRemove())
	click(locales.BtnCancel())
	if _, ok := store.Entries[keychain.Billing]; !ok {
		t.Fatal("cancelled removal deleted record")
	}
	click(locales.BillingRemove())
	click(locales.BillingConfirmRemove())
	if !tt.HasText(locales.BillingRemoved()) || a.addressDialog.Peek().form.fields().Full() != "" || !stdmaps.Equal(store.Entries, map[string]string{keychain.MapTiler: "unrelated"}) {
		t.Fatal("remove failed or touched unrelated record", tt.Texts())
	}
	tt.SetClipboard("blank")
	click(locales.AddressCopyAll())
	if tt.Clipboard() != "blank" {
		t.Fatal("deleted address still on form")
	}
	if hits.Load() != 0 || a.camera.Peek().Lat != 34 || a.camera.Peek().Lng != -118 || a.svc.GetState().Active {
		t.Fatal("manual form unexpectedly accessed map or phone")
	}
}

func TestBillingFromMapStoresOnlyConfirmedFields(t *testing.T) {
	store := &testutil.Keychain{}
	q := make(pendingUpdates, 3)
	tr := testutil.Transport(func(*http.Request) (*http.Response, error) {
		return testutil.Response(200, []byte(publicLibrarySample)), nil
	})
	a := newTestApp(t, q, maps.Options{Transport: tr, Secrets: store})
	a.camera.Set(maps.Camera{Lat: 40.7532, Lng: -73.9822})
	tt := addressTester(t, a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.AddressLookup())
	q.next(t)()
	tt.Frame()
	editAddressField(t, tt, locales.AddressUnit(), "Test")
	click(locales.AddressCopyAll())
	click(locales.BillingSave())
	if len(store.Entries) != 0 {
		t.Fatal("lookup, editing, copying and the first click must not persist data")
	}
	click(locales.BillingConfirm())
	var got map[string]string
	want := map[string]string{"Street": "476 Fifth Avenue", "Unit": "Test", "City": "New York", "State": "New York", "Country": "United States", "Postal": "10018"}
	if err := json.Unmarshal([]byte(store.Entries[keychain.Billing]), &got); err != nil || !stdmaps.Equal(got, want) {
		t.Fatalf("unexpected saved fields %v, %v", got, err)
	}
	click(locales.AddressDone())
	click(locales.BillingOpen())
	if a.addressDialog.Peek().result.Peek().source != "" || a.addressDialog.Peek().form.fields().Unit != "Test" || !tt.HasExactText("NY") {
		t.Fatal("failed to load saved fields independently of map")
	}
	click(locales.AddressDone())
	click(locales.AddressLookup())
	if a.addressDialog.Peek().form.fields().Unit != "" || a.addressDialog.Peek().result.Peek().source != "Nominatim" {
		t.Fatal("saved personal fields leaked into map result")
	}
}

func TestUnreadableBillingAddressPreservesStoredData(t *testing.T) {
	store := &testutil.Keychain{Entries: map[string]string{keychain.Billing: "broken"}}
	a := newTestApp(t, nil, maps.Options{Secrets: store})
	tt := addressTester(t, a)
	clickMapControl(t, tt, locales.BillingOpen())
	if !tt.HasText(locales.BillingReadError()) || tt.HasText(locales.BillingRemove()) || tt.HasText(locales.BillingSave()) {
		t.Fatal("unreadable data was not protected", tt.Texts())
	}
	editAddressField(t, tt, locales.AddressStreet(), "Temporary value")
	clickMapControl(t, tt, locales.AddressCopyAll())
	if tt.Clipboard() != "Temporary value" || store.Entries[keychain.Billing] != "broken" {
		t.Fatal("temporary copy failed or overwrote saved entry")
	}
}
