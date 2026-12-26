package main

import (
	"encoding/json"
	"errors"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

const billingAccount = "billing-address-v1"

type billingAction int

const (
	billingNone billingAction = iota
	billingSave
	billingRemove
)

func readBilling(store credentialStore) (mapAddress, bool, error) {
	if store == nil {
		return mapAddress{}, false, errKeychain
	}
	data, err := store.Get(billingAccount)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return mapAddress{}, false, nil
	}
	var addr mapAddress
	if err != nil || json.Unmarshal(data, &addr) != nil || addr.full() == "" {
		return mapAddress{}, false, errKeychain
	}
	addr.setCountryCode()
	return addr, true, nil
}

// The personal form never starts a geocoder or moves the map.
func (a *nativeApp) openBilling() {
	if a.pairOpen || a.proxyDialog != nil {
		return
	}
	a.closeAddress()
	d := &addressDialog{open: true, local: true}
	a.addressDialog = d
	var err error
	d.value, d.saved, err = readBilling(a.billingStore)
	d.unreadable = err != nil
}

// Require a separate user action to confirm initial saves, replacements
// and removals. Never overwrite an entry we could not read.
func (d *addressDialog) billingActions(c *ui.Context, pal palette, store credentialStore) bool {
	if store == nil || d.unreadable {
		return false
	}
	if d.pending == billingNone {
		if actionButton(c, pal, locales.BillingSave(), false).Disabled(d.value.full() == "").Clicked() {
			_, saved, err := readBilling(store)
			if err != nil {
				d.failed, d.feedback = true, locales.BillingReadError()
			} else {
				d.saved, d.pending, d.feedback = saved, billingSave, ""
			}
		}
		if d.local && d.saved && actionButton(c, pal, locales.BillingRemove(), false).Clicked() {
			d.pending, d.feedback = billingRemove, ""
		}
		return false
	}
	label := locales.BillingConfirm()
	if d.pending == billingRemove {
		label = locales.BillingConfirmRemove()
	} else if d.saved {
		label = locales.BillingReplace()
	}
	ui.Box(c).Grow(1)
	if actionButton(c, pal, locales.BtnCancel(), false).Clicked() {
		d.pending = billingNone
	}
	if actionButton(c, pal, label, true).Clicked() && d.pending != billingNone {
		var err error
		if d.pending == billingRemove {
			err = store.Delete(billingAccount)
			if err == nil || errors.Is(err, mygo.ErrSecretNotFound) {
				err = nil
				d.saved, d.value, d.feedback = false, mapAddress{}, locales.BillingRemoved()
			}
		} else {
			// Only the six editable fields are exported. No coordinates, lookup
			// history, geocoder metadata or account credentials go in this entry.
			var data []byte
			data, err = json.Marshal(d.value)
			if err == nil {
				err = store.Set(billingAccount, data)
			}
			if err == nil {
				d.saved, d.feedback = true, locales.BillingSaved()
			}
		}
		d.failed = err != nil
		if d.failed {
			d.feedback = locales.BillingWriteError()
		}
		d.pending = billingNone
	}
	return true
}
