package main

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"sync/atomic"
	"testing"

	"ios-location-mygo/locales"
)

func TestBillingDraftSaveReplaceAndRemove(t *testing.T) {
	store := &testKeychain{entries: map[string]string{mapTilerAccount: "unrelated"}}
	var hits atomic.Int32
	a := &nativeApp{svc: NewSpooferService(), win: make(pendingUpdates, 4), billingStore: store, wgsLat: 34, wgsLng: -118}
	a.svc.network.client.Transport = mapTransport(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("billing fields must stay local")
	})
	tt := addressTester(a)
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
	if tt.HasText("MA") {
		t.Fatal("US abbreviation remained after switching country")
	}
	editAddressField(t, tt, locales.AddressCountry(), "United States")
	click(locales.BillingSave())
	if !tt.HasText(locales.BillingConfirm()) || len(store.entries) != 1 {
		t.Fatal("unexpected save without confirmation", tt.Texts())
	}
	click(locales.BtnCancel())
	if len(store.entries) != 1 {
		t.Fatal("cancelled save persisted")
	}
	click(locales.BillingSave())
	editAddressField(t, tt, locales.AddressUnit(), "Suite B")
	if tt.HasText(locales.BillingConfirm()) || len(store.entries) != 1 {
		t.Fatal("editing did not cancel pending save")
	}
	editAddressField(t, tt, locales.AddressUnit(), "Apt 4")
	click(locales.BillingSave())
	click(locales.BillingConfirm())
	if !tt.HasText(locales.BillingSaved()) || len(store.entries) != 2 {
		t.Fatal("missing save", tt.Texts())
	}
	saved := store.entries[billingAccount]
	click(locales.AddressDone())
	click(locales.BillingOpen())
	click(locales.AddressCopyAll())
	if tt.Clipboard() != block || !tt.HasText("MA") {
		t.Fatalf("reopened address changed: %q", tt.Clipboard())
	}
	editAddressField(t, tt, locales.AddressUnit(), "Suite C")
	click(locales.BillingSave())
	if !tt.HasText(locales.BillingReplace()) || store.entries[billingAccount] != saved {
		t.Fatal("replacement was not gated")
	}
	store.denied = true
	click(locales.BillingReplace())
	if !tt.HasText(locales.BillingWriteError()) || store.entries[billingAccount] != saved {
		t.Fatal("denied write lost the original")
	}
	store.denied = false
	click(locales.BillingSave())
	click(locales.BillingReplace())
	if addr, ok, err := readBilling(store); err != nil || !ok || addr.Unit != "Suite C" {
		t.Fatal("confirmed replacement missing")
	}
	click(locales.BillingRemove())
	click(locales.BtnCancel())
	if _, ok := store.entries[billingAccount]; !ok {
		t.Fatal("cancelled removal deleted record")
	}
	click(locales.BillingRemove())
	click(locales.BillingConfirmRemove())
	if !tt.HasText(locales.BillingRemoved()) || a.addressDialog.value.full() != "" || !maps.Equal(store.entries, map[string]string{mapTilerAccount: "unrelated"}) {
		t.Fatal("remove failed or touched unrelated record", tt.Texts())
	}
	tt.SetClipboard("blank")
	click(locales.AddressCopyAll())
	if tt.Clipboard() != "blank" {
		t.Fatal("deleted address still on form")
	}
	if hits.Load() != 0 || a.wgsLat != 34 || a.wgsLng != -118 || a.svc.GetState().Active {
		t.Fatal("manual form unexpectedly accessed map or phone")
	}
}

func TestBillingFromMapStoresOnlyConfirmedFields(t *testing.T) {
	store := &testKeychain{entries: map[string]string{}}
	q := make(pendingUpdates, 3)
	a := &nativeApp{svc: NewSpooferService(), win: q, billingStore: store, wgsLat: 40.7532, wgsLng: -73.9822}
	a.svc.network.client.Transport = mapTransport(func(*http.Request) (*http.Response, error) { return mapResponse(200, []byte(publicLibrarySample)), nil })
	tt := addressTester(a)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.AddressLookup())
	q.next(t)()
	tt.Frame()
	editAddressField(t, tt, locales.AddressUnit(), "Test")
	click(locales.AddressCopyAll())
	click(locales.BillingSave())
	if len(store.entries) != 0 {
		t.Fatal("lookup, editing, copying and the first click must not persist data")
	}
	click(locales.BillingConfirm())
	var got map[string]string
	want := map[string]string{"Street": "476 Fifth Avenue", "Unit": "Test", "City": "New York", "State": "New York", "Country": "United States", "Postal": "10018"}
	if err := json.Unmarshal([]byte(store.entries[billingAccount]), &got); err != nil || !maps.Equal(got, want) {
		t.Fatalf("unexpected saved fields %v, %v", got, err)
	}
	click(locales.AddressDone())
	click(locales.BillingOpen())
	if a.addressDialog.value.source != "" || a.addressDialog.value.Unit != "Test" || !tt.HasText("NY") {
		t.Fatal("failed to load saved fields independently of map")
	}
	click(locales.AddressDone())
	click(locales.AddressLookup())
	if a.addressDialog.value.Unit != "" || a.addressDialog.value.source != "Nominatim" {
		t.Fatal("saved personal fields leaked into map result")
	}
}

func TestUnreadableBillingAddressPreservesStoredData(t *testing.T) {
	store := &testKeychain{entries: map[string]string{billingAccount: "broken"}}
	a := &nativeApp{svc: NewSpooferService(), billingStore: store}
	tt := addressTester(a)
	clickMapControl(t, tt, locales.BillingOpen())
	if !tt.HasText(locales.BillingReadError()) || tt.HasText(locales.BillingRemove()) || tt.HasText(locales.BillingSave()) {
		t.Fatal("unreadable data was not protected", tt.Texts())
	}
	editAddressField(t, tt, locales.AddressStreet(), "Temporary value")
	clickMapControl(t, tt, locales.AddressCopyAll())
	if tt.Clipboard() != "Temporary value" || store.entries[billingAccount] != "broken" {
		t.Fatal("temporary copy failed or overwrote saved entry")
	}
}
