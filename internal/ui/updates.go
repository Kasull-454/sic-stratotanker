package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
)

// updatesState is the check boxes of the Aggiornamenti page: by package key,
// true (selected) unless unchecked.
type updatesState struct {
	selected map[string]bool // false: unchecked
	image    bool            // the system image unchecked
}

// allUpdatesKey is the job of the updates started together for real.
const allUpdatesKey = "flatpak:updates"

func (s *updatesState) box(key string) *bool {
	v, ok := s.selected[key]
	if !ok {
		v = true
	}
	b := new(bool)
	*b = v
	return b
}

// selectedUpdates is the plans of the updates checked.
func (u *UI) selectedUpdates() []provider.Plan {
	var plans []provider.Plan
	if u.Svc.ImageUpdate() != "" && u.Svc.Settings().Enabled(model.Image) && !u.updates.image {
		plans = append(plans, u.Svc.ImagePlan())
	}
	for _, p := range u.Svc.Updates() {
		if v, ok := u.updates.selected[p.Key()]; ok && !v {
			continue
		}
		if plan, err := u.Svc.Plan(p, "", provider.Update); err == nil {
			plans = append(plans, plan)
		}
	}
	return plans
}

// updateSelected starts the updates checked: the ones that only pretend at
// once, the others (for real) one after the other, after a yes for all.
func (u *UI) updateSelected() {
	var real []provider.Plan
	for _, plan := range u.selectedUpdates() {
		if plan.Real {
			real = append(real, plan)
		} else {
			u.start(plan)
		}
	}
	if len(real) == 0 {
		return
	}
	all := provider.Plan{Package: model.Package{Kind: model.Flatpak, ID: "updates", Name: "i pacchetti selezionati"},
		Operation: provider.Update, Real: true, Title: "Aggiorna i pacchetti selezionati"}
	for _, p := range real {
		all.Steps = append(all.Steps, p.Steps...)
	}
	u.confirm, u.confirmOn = &all, true
}

func (u *UI) updatesPage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "updates",
		Actions: []kirigo.Action{{Text: "Controlla di nuovo", Icon: "view-refresh", Do: u.Svc.Refresh}},
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			p := pc.Palette
			// the system image (ujust update) is always the first entry
			image := ""
			staged := false
			if u.Svc.Settings().Enabled(model.Image) {
				image = u.Svc.ImageUpdate()
				sys := u.Svc.System()
				staged = image == "" && sys.Staged != "" && sys.Staged != sys.Booted
				switch {
				case image != "":
					group(c, pc, "Immagine di sistema")
					u.imageRow(c, pc, image)
				case u.Svc.CheckingImage() || u.Svc.Scanning():
					group(c, pc, "Immagine di sistema")
					u.imageNote(c, pc, true, "Controllo di ujust update…")
				case staged:
					group(c, pc, "Immagine di sistema")
					u.imageNote(c, pc, false, "Pronta per il prossimo riavvio: "+sys.Booted+" → "+sys.Staged)
				}
			}
			if u.Svc.Checking() || u.Svc.Scanning() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c)
					ui.Text(c, "Controllo degli aggiornamenti…").TextColor(p.MutedText)
				})
			}
			list := u.Svc.Updates()
			u.jobView(c, pc, allUpdatesKey) // "Aggiorna i selezionati", what runs for real
			for _, kind := range []model.Kind{model.KDE, model.Cargo, model.ScramJet, model.Flatpak, model.Brew, model.OSTree, model.AppImage} {
				var of []model.Package
				for _, pkg := range list {
					if pkg.Kind == kind {
						of = append(of, pkg)
					}
				}
				if len(of) == 0 {
					continue
				}
				group(c.Key(kind), pc, kind.Label())
				for _, pkg := range of {
					key := pkg.Key()
					box := u.updates.box(key)
					latest := pkg.Latest
					if latest == "" {
						latest = "nuova versione"
					}
					u.row(c, pc, page, pkg, rowOptions{action: "none", check: box, version: pkg.Version + " → " + latest})
					u.updates.selected[key] = *box
					if plan, err := u.Svc.Plan(pkg, "", provider.Update); err == nil {
						u.jobView(c, pc, service.JobKey(plan))
					}
				}
			}
			if image == "" && !staged && len(list) == 0 && !u.Svc.Checking() && !u.Svc.Scanning() {
				kirigo.PlaceholderMessage(c, pc, "checkmark", "Tutto aggiornato", "")
			}
		}}
	return page
}

// group is the title of a group of rows.
func group(c *ui.Context, pc *kirigo.PageContext, title string) {
	ui.Text(c, title).FontSize(12).Bold().TextColor(pc.Palette.MutedText).Padding(6, 0, 0, 2)
}

// imageRow is the system image's update: ujust update.
func (u *UI) imageRow(c *ui.Context, pc *kirigo.PageContext, version string) {
	p := pc.Palette
	sys := u.Svc.System()
	box := !u.updates.image
	ui.Row(c.Key("image")).Gap(12).Padding(8, 12).Radius(8).AlignItems(ui.Center).
		Background(p.Window.Mix(p.View, 0.5)).Border(1, p.Separator).Children(func() {
		ui.Checkbox(c, &box, "").Label("Seleziona l'immagine di sistema")
		if svg := kirigo.Icon("system-software-update", 32); svg != nil {
			ui.Icon(c, svg).Size(32, 32).TextColor(p.Accent)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
			ui.Text(c, sys.Name).Bold().TextColor(p.ViewText)
			ui.Text(c, "ujust update: anche Flatpak e Homebrew; vale dal prossimo riavvio").FontSize(12).TextColor(p.MutedText)
		})
		from := sys.Booted
		if sys.Staged != "" {
			from = sys.Staged // what the next boot would run without it
		}
		ui.Text(c, from+" → "+version).FontSize(12).Bold().TextColor(p.ViewText)
		kindIcon(c, p, model.Image)
	})
	u.updates.image = !box
	u.jobView(c, pc, service.JobKey(u.Svc.ImagePlan()))
}

// imageNote is the system image's row with nothing to select: being
// checked, or a new image already downloaded that waits for a reboot.
func (u *UI) imageNote(c *ui.Context, pc *kirigo.PageContext, checking bool, text string) {
	p := pc.Palette
	ui.Row(c.Key("image")).Gap(12).Padding(8, 12).Radius(8).AlignItems(ui.Center).
		Background(p.Window.Mix(p.View, 0.5)).Border(1, p.Separator).Children(func() {
		if checking {
			ui.Spinner(c)
		} else if svg := kirigo.Icon("system-reboot", 32); svg != nil {
			ui.Icon(c, svg).Size(32, 32).TextColor(p.Accent)
		}
		ui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
			ui.Text(c, u.Svc.System().Name).Bold().TextColor(p.ViewText)
			ui.Text(c, text).FontSize(12).TextColor(p.MutedText)
		})
		kindIcon(c, p, model.Image)
	})
}
