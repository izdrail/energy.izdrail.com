package ui

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/pricing"
)

type priceRow struct {
	Name, Price, GBP, Type, Source, Updated string
	Country                                 string
}

type pricesTab struct {
	be      Backend
	content fyne.CanvasObject
	uk      *widget.Label
	note    *widget.Label
	sel     *widget.Select
	detail  *widget.Label
	table   *widget.Table
	rows    []priceRow
	manC    *widget.Select
	manP    *widget.Entry
	manCur  *widget.Entry
	status  *widget.Label
}

func newPrices(be Backend) *pricesTab {
	p := &pricesTab{be: be, uk: widget.NewLabel(""), note: widget.NewLabel(""), detail: widget.NewLabel("Select a country"), status: widget.NewLabel("")}
	p.uk.Wrapping, p.note.Wrapping, p.detail.Wrapping = fyne.TextWrapWord, fyne.TextWrapWord, fyne.TextWrapWord
	p.sel = widget.NewSelect(nil, func(s string) {
		for _, r := range p.rows {
			if r.Name == s {
				p.detail.SetText(fmt.Sprintf("%s: %s per kWh (%s). Type: %s. Source: %s. Updated: %s", r.Name, r.Price, r.GBP, r.Type, r.Source, r.Updated))
			}
		}
	})
	p.sel.PlaceHolder = "Country"
	p.table = widget.NewTable(
		func() (int, int) { return len(p.rows) + 1, 5 },
		func() fyne.CanvasObject { return widget.NewLabel("placeholder text here") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			if id.Row == 0 {
				l.TextStyle.Bold = true
				l.SetText([]string{"Country", "Per kWh", "GBP equivalent", "Type", "Period / date"}[id.Col])
				return
			}
			l.TextStyle.Bold = false
			r := p.rows[id.Row-1]
			l.SetText([]string{r.Name, r.Price, r.GBP, r.Type, r.Updated}[id.Col])
		})
	for i, w := range []float32{150, 120, 140, 100, 200} {
		p.table.SetColumnWidth(i, w)
	}
	p.manC = widget.NewSelect(nil, nil)
	p.manP, p.manCur = widget.NewEntry(), widget.NewEntry()
	p.manP.SetPlaceHolder("price per kWh, e.g. 0.31")
	p.manCur.SetPlaceHolder("EUR")
	save := widget.NewButton("Save manual price", func() { p.saveManual() })
	manual := container.NewVBox(widget.NewLabelWithStyle("Manual retail price entry", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(4, p.manC, p.manP, p.manCur, save), p.status)
	top := container.NewVBox(widget.NewLabelWithStyle("Your UK tariff", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), p.uk, p.note, widget.NewSeparator(),
		widget.NewLabelWithStyle("European household retail prices (not wholesale)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), p.sel, p.detail)
	p.content = container.NewBorder(top, manual, nil, nil, p.table)
	return p
}

func (p *pricesTab) saveManual() {
	v, err := strconv.ParseFloat(p.manP.Text, 64)
	cur := p.manCur.Text
	pr := pricing.Price{Country: codeOf(p.manC.Selected), PerKWh: v, Currency: cur, Type: pricing.Manual, Source: "entered manually"}
	if err != nil || pr.Validate() != nil {
		p.status.SetText("Not saved: enter a plausible price per kWh (in pounds/euros, not cents) and a 3 letter currency code.")
		return
	}
	cfg := p.be.Config()
	var keep []config.ManualPrice
	for _, m := range cfg.ManualPrices {
		if m.Country != pr.Country {
			keep = append(keep, m)
		}
	}
	cfg.ManualPrices = append(keep, config.ManualPrice{Country: pr.Country, PerKWh: v, Currency: cur, Date: p.be.Now().Format("2006-01-02")})
	if err := p.be.SaveConfig(cfg); err != nil {
		p.status.SetText("Save failed: " + err.Error())
		return
	}
	p.status.SetText("Saved. Manual prices override fetched data and are labelled as manual.")
	p.refresh()
}

func codeOf(label string) string {
	for c, n := range countryNames() {
		if n == label {
			return c
		}
	}
	return ""
}

func countryNames() map[string]string {
	m := map[string]string{"GB": "United Kingdom"}
	for _, v := range pricing.EU27 {
		m[v[0]] = v[1]
	}
	return m
}

func (p *pricesTab) refresh() {
	cfg := p.be.Config()
	now := p.be.Now()
	if cfg.TariffPence > 0 {
		eff := cfg.TariffEffective
		if eff == "" {
			eff = "date not set"
		}
		p.uk.SetText(fmt.Sprintf("%.2f p/kWh (manual, effective %s). Standing charge %.2f p/day, shown separately and never attributed to CPU/GPU.", cfg.TariffPence, eff, cfg.StandingPence))
	} else if ref, ok := pricing.UKReference(now); ok {
		p.uk.SetText(fmt.Sprintf("No tariff set. Ofgem price cap reference %.2f p/kWh, standing %.2f p/day (default tariff, direct debit, GB average, %s to %s).", ref.PencePerKWh, ref.StandingPence, ref.From.Format("2 Jan 2006"), ref.To.AddDate(0, 0, -1).Format("2 Jan 2006")))
	} else {
		p.uk.SetText("No tariff set and no known Ofgem period covers today. Enter your p/kWh in Settings.")
	}
	p.note.SetText("The cap is a typical default-tariff average, not your contract. Fixed-deal customers should enter their own rate in Settings.")
	rates := p.be.Rates()
	rows := []priceRow{}
	if ref, ok := pricing.UKReference(now); ok {
		rows = append(rows, priceRow{Country: "GB", Name: "United Kingdom", Price: fmt.Sprintf("£%.4f", ref.PencePerKWh/100), GBP: "£" + fmt.Sprintf("%.4f", ref.PencePerKWh/100), Type: "retail (cap)", Source: ref.Source, Updated: "from " + ref.From.Format("2006-01-02")})
	}
	prices, err := p.be.EUPrices()
	if err != nil {
		prices = nil
	}
	byC := map[string]pricing.Price{}
	for _, x := range prices {
		byC[x.Country] = x
	}
	for _, m := range cfg.ManualPrices {
		byC[m.Country] = pricing.Price{Country: m.Country, PerKWh: m.PerKWh, Currency: m.Currency, Type: pricing.Manual, Source: "entered manually", Effective: mustDate(m.Date)}
	}
	for c, x := range byC {
		gb := "no reliable rate"
		if v, ok := rates.ToGBP(x.PerKWh, x.Currency); ok {
			gb = fmt.Sprintf("£%.4f", v)
		}
		if c == "GB" {
			continue
		}
		rows = append(rows, priceRow{Country: c, Name: countryNames()[c], Price: fmt.Sprintf("%.4f %s", x.PerKWh, x.Currency), GBP: gb, Type: string(x.Type), Source: x.Source,
			Updated: x.Effective.Format("2006-01-02")})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	p.rows = rows
	var names, all []string
	for _, r := range rows {
		names = append(names, r.Name)
	}
	for _, n := range countryNames() {
		all = append(all, n)
	}
	sort.Strings(all)
	p.sel.Options = names
	p.sel.Refresh()
	p.manC.Options = all
	p.manC.Refresh()
	if len(rows) > 0 && rates != nil {
		p.status.SetText(fmt.Sprintf("GBP equivalents use %s, %s. Countries without published data are not listed: enter them manually.", rates.Source, rates.Date.Format("2 Jan 2006")))
	}
	p.table.Refresh()
}

func mustDate(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

type settingsTab struct {
	be      Backend
	content fyne.CanvasObject
}

func newSettings(be Backend, w fyne.Window) *settingsTab {
	cfg := be.Config()
	tariff := widget.NewEntry()
	if cfg.TariffPence > 0 {
		tariff.SetText(fmt.Sprint(cfg.TariffPence))
	}
	tariff.SetPlaceHolder("pence per kWh, e.g. 26.32")
	standing := widget.NewEntry()
	standing.SetText(fmt.Sprint(cfg.StandingPence))
	eff := widget.NewEntry()
	eff.SetText(cfg.TariffEffective)
	eff.SetPlaceHolder("YYYY-MM-DD")
	cur := widget.NewEntry()
	cur.SetText(cfg.Currency)
	interval := widget.NewEntry()
	interval.SetText(fmt.Sprint(cfg.SampleSeconds))
	retention := widget.NewEntry()
	retention.SetText(fmt.Sprint(cfg.RetentionDays))
	autostart := widget.NewCheck("Start on login (preference only: enable with `systemctl --user enable energy-tracker`)", nil)
	autostart.SetChecked(cfg.AutoStart)
	autotrack := widget.NewCheck("Start tracking when the background service starts", nil)
	autotrack.SetChecked(cfg.AutoTrack)
	msg := widget.NewLabel("")
	form := widget.NewForm(
		widget.NewFormItem("Electricity price (p/kWh)", tariff),
		widget.NewFormItem("Standing charge (p/day)", standing),
		widget.NewFormItem("Tariff effective date", eff),
		widget.NewFormItem("Currency", cur),
		widget.NewFormItem("Sampling interval (s)", interval),
		widget.NewFormItem("Keep data (days, 0 = forever)", retention),
		widget.NewFormItem("", autostart), widget.NewFormItem("", autotrack),
	)
	save := widget.NewButton("Save settings", func() {
		c := be.Config()
		var err error
		if tariff.Text != "" {
			if c.TariffPence, err = strconv.ParseFloat(tariff.Text, 64); err != nil || (pricing.Tariff{PencePerKWh: c.TariffPence}).Validate() != nil {
				msg.SetText("Price must be a plausible p/kWh figure (for example 26.32), not pounds.")
				return
			}
		} else {
			c.TariffPence = 0
		}
		c.StandingPence, _ = strconv.ParseFloat(standing.Text, 64)
		c.TariffEffective, c.Currency = eff.Text, cur.Text
		if n, err := strconv.Atoi(interval.Text); err == nil && n >= 1 && n <= 60 {
			c.SampleSeconds = n
		} else {
			msg.SetText("Sampling interval must be 1 to 60 seconds.")
			return
		}
		c.RetentionDays, _ = strconv.Atoi(retention.Text)
		c.AutoStart, c.AutoTrack = autostart.Checked, autotrack.Checked
		if err := be.SaveConfig(c); err != nil {
			dialog.ShowError(err, w)
			return
		}
		msg.SetText("Saved. Restart the background service to apply sampling interval and tariff changes to a running session.")
	})
	save.Importance = widget.HighImportance
	resetNote := widget.NewLabel("Totals counter covers everything since the first-ever session.")
	if cfg.TotalsSince != "" {
		resetNote.SetText("Totals counter currently starts at " + cfg.TotalsSince + " (reset).")
	}
	resetNote.Wrapping = fyne.TextWrapWord
	resetBtn := widget.NewButton("Reset 'total cost since' counter to today", func() {
		c := be.Config()
		c.TotalsSince = be.Now().Format("2006-01-02")
		if err := be.SaveConfig(c); err != nil {
			dialog.ShowError(err, w)
			return
		}
		resetNote.SetText("Totals counter now starts at " + c.TotalsSince + ".")
	})
	clearResetBtn := widget.NewButton("Use first-ever session", func() {
		c := be.Config()
		c.TotalsSince = ""
		if err := be.SaveConfig(c); err != nil {
			dialog.ShowError(err, w)
			return
		}
		resetNote.SetText("Totals counter covers everything since the first-ever session.")
	})
	totalsBox := container.NewVBox(
		widget.NewLabelWithStyle("Dashboard totals counter", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		resetNote, container.NewHBox(resetBtn, clearResetBtn))
	hw := widget.NewLabel("Hardware: CPU via RAPL package zones (Intel and AMD), NVIDIA GPU via nvidia-smi power draw. AMD/Intel GPUs are not supported yet. Sensor status is on the Dashboard.")
	hw.Wrapping = fyne.TextWrapWord
	exp := widget.NewLabel("Export: the history lives in ~/.local/share/energy-tracker/energy.db (SQLite). Use `energy-tracker export` for CSV.")
	exp.Wrapping = fyne.TextWrapWord
	return &settingsTab{be: be, content: container.NewVScroll(container.NewVBox(form, save, msg, widget.NewSeparator(), totalsBox, widget.NewSeparator(), hw, exp))}
}
