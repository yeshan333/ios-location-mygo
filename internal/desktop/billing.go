package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/address"
	"github.com/yeshan333/ios-location-mygo/internal/keychain"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

type billingAction int

const (
	billingNone billingAction = iota
	billingSave
	billingRemove
)

// Opening the personal form never starts a geocoder or moves the map.
func (a *nativeApp) openBilling() {
	if a.pairOpen.Peek() || a.proxyDialog.Peek() != nil {
		return
	}
	a.closeAddress()
	fields, saved, err := address.ReadBilling(a.secrets)
	d := &addressDialog{local: true, unreadable: err != nil}
	d.saved.Set(saved)
	d.setResult(maps.Address{Fields: fields}, nil)
	a.addressDialog.Set(d)
}

func (d *addressDialog) requestSave(store keychain.Store) {
	_, saved, err := address.ReadBilling(store)
	if err != nil {
		d.feedback.Set(formMessage{locales.BillingReadError(), true})
		return
	}
	d.saved.Set(saved)
	d.pending.Set(billingSave)
	d.feedback.Set(formMessage{})
}

func (d *addressDialog) confirmBilling(store keychain.Store) {
	var err error
	var message string
	switch d.pending.Peek() {
	case billingRemove:
		err = address.RemoveBilling(store)
		if err == nil {
			d.saved.Set(false)
			d.form.load(address.Fields{})
			message = locales.BillingRemoved()
		}
	case billingSave:
		err = address.SaveBilling(store, d.form.fields())
		if err == nil {
			d.saved.Set(true)
			message = locales.BillingSaved()
		}
	default:
		return
	}
	if err != nil {
		message = locales.BillingWriteError()
	}
	d.feedback.Set(formMessage{message, err != nil})
	d.pending.Set(billingNone)
}

// Keep confirmation separate from the initial click. Editing any field
// invalidates a pending save, replacement or removal.
func (a *nativeApp) buildAddressActions(d *addressDialog) {
	c := ui.Current()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			pending, saved := d.pending.Get(), d.saved.Get()
			if pending != billingNone {
				label := locales.BillingConfirm()
				if pending == billingRemove {
					label = locales.BillingConfirmRemove()
				} else if saved {
					label = locales.BillingReplace()
				}
				spacer()
				actionButton(locales.BtnCancel(), false).OnClick(func() { d.pending.Set(billingNone) })
				actionButton(label, true).OnClick(func() { d.confirmBilling(a.secrets) })
				return
			}
			empty := func() bool { return d.form.fields().Full() == "" }
			if a.secrets != nil && !d.unreadable {
				actionButton(locales.BillingSave(), false).Disabled(empty).OnClick(func() { d.requestSave(a.secrets) })
				if d.local && saved {
					actionButton(locales.BillingRemove(), false).OnClick(func() {
						d.pending.Set(billingRemove)
						d.feedback.Set(formMessage{})
					})
				}
			}
			spacer()
			actionButton(locales.AddressDone(), false).OnClick(a.closeAddress)
			actionButton(locales.AddressCopyAll(), true).Disabled(empty).OnClick(func() { d.copy(c, d.form.fields().Full(), locales.AddressCopiedAll()) })
		})
	})
}
