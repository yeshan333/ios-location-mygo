package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/address"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

type addressForm struct {
	street, unit, city, state, postal, country, countryCode ui.Signal[string]
}

type formMessage struct {
	text   string
	failed bool
}

func (f *addressForm) load(fields address.Fields) {
	f.street.Set(fields.Street)
	f.unit.Set(fields.Unit)
	f.city.Set(fields.City)
	f.state.Set(fields.State)
	f.postal.Set(fields.Postal)
	f.country.Set(fields.Country)
	f.countryCode.Set(fields.CountryCode)
}

func (f *addressForm) fields() address.Fields {
	return address.Fields{
		Street: f.street.Get(), Unit: f.unit.Get(), City: f.city.Get(),
		State: f.state.Get(), Postal: f.postal.Get(), Country: f.country.Get(), CountryCode: f.countryCode.Get(),
	}
}

func (d *addressDialog) copy(c *ui.Context, value, success string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	c.WriteClipboardThen(value, func(err error) {
		if err != nil {
			d.feedback.Set(formMessage{locales.AddressCopyError(), true})
			return
		}
		d.feedback.Set(formMessage{text: success})
	})
}

func (d *addressDialog) field(label, hint string, value *ui.Signal[string]) {
	c := ui.Current()
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(105)).Children(func() { ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(pal.textSub)) })
		ui.TextInput(value).Placeholder(hint).OnChange(func() {
			d.feedback.Set(formMessage{})
			d.pending.Set(billingNone)
			if value == &d.form.country {
				fields := address.Fields{Country: value.Peek()}
				fields.SetCountryCode()
				d.form.countryCode.Set(fields.CountryCode)
			}
		}).Label(label).Style(
			s.Grow(1), s.MinWidth(0), s.Height(31), s.FontSize(12.5), s.Radius(8),
			s.Background(pal.inputBg), border(pal.divider),
		)
		if value == &d.form.state {
			ui.DynamicOn(func() string { return d.form.fields().StateCode() }, func(code string) {
				if code == "" {
					return
				}
				copyCode := locales.AddressCopy(locales.AddressAbbr())
				ui.ButtonBase().Label(copyCode).Tooltip(copyCode).Style(
					s.Padding(4, 7), s.Radius(6), s.Background(pal.accentSoft), s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Text(code).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(pal.accent))
				}).OnClick(func() { d.copy(c, code, locales.AddressCopied(locales.AddressAbbr())) })
			})
		}
		title := locales.AddressCopy(label)
		ui.ButtonBase().Label(title).Tooltip(title).Disabled(func() bool { return strings.TrimSpace(value.Get()) == "" }).
			Style(square(30), s.Radius(8), center(), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover))).
			Children(func() { glyph(icCopy, 15, pal.accent) }).OnClick(func() { d.copy(c, value.Peek(), locales.AddressCopied(label)) })
	})
}

func (d *addressDialog) buildFields(result *addressResult) {
	if !result.hasNumber && result.source != "" {
		ui.Text(locales.AddressMissing()).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(pal.amber))
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		d.field(locales.AddressStreet(), locales.AddressStreetHint(), &d.form.street)
		d.field(locales.AddressUnit(), locales.AddressUnitHint(), &d.form.unit)
		d.field(locales.AddressCity(), locales.AddressFill(), &d.form.city)
		d.field(locales.AddressState(), locales.AddressFill(), &d.form.state)
		d.field(locales.AddressPostal(), locales.AddressFill(), &d.form.postal)
		d.field(locales.AddressCountry(), locales.AddressFill(), &d.form.country)
	})
	ui.Column().Style(s.Gap(3)).Children(func() {
		warning := locales.AddressCheck()
		if d.local {
			warning = locales.BillingVerify()
		}
		ui.Text(warning).Style(s.FontSize(11.5), s.TextColor(pal.textSub))
		if d.unreadable {
			ui.Text(locales.BillingReadError()).Style(s.FontSize(11.5), s.TextColor(pal.red))
		}
		ui.DynamicOn(d.feedback.Get, func(msg formMessage) {
			if msg.text == "" {
				if !d.unreadable {
					ui.Text(locales.BillingLocalHint()).Style(s.FontSize(11.5), s.TextColor(pal.muted))
				}
				return
			}
			fg := pal.green
			if msg.failed {
				fg = pal.red
			}
			ui.Text(msg.text).Style(s.FontSize(11.5), s.FontWeight(550), s.TextColor(fg))
		})
		if result.source != "" {
			buildSearchCredit(result.source)
		}
	})
}
