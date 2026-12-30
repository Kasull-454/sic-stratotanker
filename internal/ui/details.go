package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
)

// detailsPage is a package's page, beside the list it was chosen from: what
// it is, its screenshots (Flathub's), the commands of its operations and
// their output.
func (u *UI) detailsPage(pkg model.Package) *kirigo.Page {
	return &kirigo.Page{Key: "details-" + pkg.Key(), Closable: true,
		Width: u.detailsWidth(), MinWidth: 24, Resizable: true, OnResize: u.saveDetailsWidth,
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			p := pc.Palette
			cur := pkg
			if q, ok := u.Svc.Lookup(pkg); ok {
				cur = q
				cur.IconURL, cur.Summary = firstOf(pkg.IconURL, q.IconURL), firstOf(pkg.Summary, q.Summary)
				cur.Developer, cur.License = pkg.Developer, pkg.License
			} else {
				cur.Installed, cur.Update = false, false
			}
			ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
				u.icon(c, cur, 72)
				ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
					kirigo.Heading(c, pc, cur.Name, 1)
					if cur.Developer != "" {
						ui.Text(c, cur.Developer).TextColor(p.MutedText)
					}
					ui.Text(c, cur.Summary).TextColor(p.ViewText)
				})
			})

			var details catalog.Details
			loading := false
			if cur.Kind == model.Flatpak && !cur.Local {
				details, loading = u.Svc.Details(cur.ID)
			}

			kirigo.Card(c, pc, func() {
				kirigo.Heading(c, pc, "Installazione", 3)
				facts := []string{cur.Kind.Label()}
				if cur.Remote != "" {
					facts = append(facts, cur.Remote)
				}
				if cur.Installed {
					v := "installato"
					if cur.Scope != "" {
						v += " (" + cur.Scope.Label() + ")"
					}
					if cur.Version != "" {
						v += " · " + cur.Version
					}
					facts = append(facts, v)
				} else if cur.Version != "" {
					facts = append(facts, "versione "+cur.Version)
				}
				ui.Text(c, strings.Join(facts, " · ")).TextColor(p.MutedText)
				if cur.Update {
					latest := cur.Latest
					if latest == "" {
						latest = "una nuova versione"
					}
					kirigo.InlineMessage(c, pc, kirigo.Information, "Aggiornamento disponibile: "+latest)
				}
				ops := []provider.Operation{provider.Install}
				if cur.Installed {
					ops = []provider.Operation{provider.Remove}
					if cur.Update {
						ops = append([]provider.Operation{provider.Update}, ops...)
					}
				}
				for _, op := range ops {
					plan, err := u.Svc.Plan(cur, "", op)
					if err != nil {
						kirigo.InlineMessage(c.Key(op), pc, kirigo.Error, err.Error())
						continue
					}
					u.planView(c.Key(op), pc, plan)
				}
				if plan, err := u.Svc.Plan(cur, "", ops[0]); err == nil {
					u.jobView(c, pc, service.JobKey(plan))
				}
			})

			// under the installation: the screenshots, which open in a viewer, then the description
			if len(details.Screenshots) > 0 {
				u.screenshots(c, pc, details.Screenshots)
			}
			desc := firstOf(details.Description, cur.Description)
			if desc != "" || loading {
				kirigo.Heading(c, pc, "Descrizione", 3)
				if loading && desc == "" {
					ui.Spinner(c)
				}
				ui.Text(c, desc).TextColor(p.ViewText).Selectable()
			}
			kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
				if cur.License != "" {
					f.Row("Licenza", func() { ui.Text(c, cur.License).TextColor(p.ViewText) })
				}
				if details.Homepage != "" {
					f.Row("Sito", func() { ui.Text(c, details.Homepage).TextColor(p.Link).Selectable() })
				}
				f.Row("ID", func() { ui.Text(c, cur.ID).Font(mono).TextColor(p.MutedText).Selectable() })
			})
		}}
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func scopeOf(i int) model.Scope {
	if i == 1 {
		return model.System
	}
	return model.User
}

// planView is an operation's button, with the commands it runs and what to
// know first: the interface shows the plan, never builds it.
func (u *UI) planView(c *ui.Context, pc *kirigo.PageContext, plan provider.Plan) {
	p := pc.Palette
	running := false
	if j := u.Svc.Job(service.JobKey(plan)); j != nil && j.Running {
		running = true
	}
	ui.Column(c).Gap(6).Padding(6, 0, 0, 0).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			label := plan.Operation.Label()
			if plan.Operation == provider.Remove {
				label = "Disinstalla"
			}
			if ui.Button(c, label).Disabled(running).Clicked() {
				u.ask(plan)
			}
			note := plan.Summary()
			if !plan.Real {
				note += " · prova: mostra i comandi senza eseguirli"
			}
			ui.Text(c, note).FontSize(12).TextColor(p.MutedText).Shrink(1)
		})
		for i, s := range plan.Steps {
			ui.Text(c.Key(i), "$ "+s.Command()).Font(mono).FontSize(12).TextColor(p.ViewText).Selectable().
				Padding(6, 10).Radius(6).Background(p.View)
		}
		for i, n := range plan.Notes {
			ui.Text(c.Key(100+i), "ⓘ "+n).FontSize(12).TextColor(p.MutedText)
		}
	})
}

func (u *UI) bundlesPage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "bundles",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			p := pc.Palette
			for _, b := range u.allBundles() {
				r := ui.Row(c.Key(b.Key)).Gap(12).Padding(10, 12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(p.Window.Mix(p.View, 0.5)).Border(1, p.Separator)
				r.Children(func() {
					if svg := kirigo.Icon(b.Icon, 32); svg != nil {
						ui.Icon(c, svg).Size(32, 32).TextColor(p.Accent)
					}
					ui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, b.Name).Bold().TextColor(p.ViewText)
							if b.Custom {
								ui.Badge(c, "personale")
							}
						})
						ui.Text(c, b.Description).FontSize(12).TextColor(p.MutedText).MaxLines(1).Ellipsis("…")
					})
					ui.Text(c, bundleKind(b.Kind)).FontSize(12).TextColor(p.MutedText)
				})
				if r.Hovered() {
					r.Border(1, p.Accent.Alpha(0.6))
				}
				if r.Clicked() {
					u.App.Pages.PushAfter(page, u.bundlePage(b))
				}
			}
		}}
	return page
}

func bundleKind(k string) string {
	switch k {
	case "workaround":
		return "con le correzioni"
	case "scramjet":
		return "ScramJet"
	}
	return "insieme"
}

// allBundles is v1's bundles and the user's own.
func (u *UI) allBundles() []catalog.Bundle {
	out := catalog.Bundles()
	for _, b := range u.Svc.Settings().Bundles {
		cb := catalog.Bundle{Key: "custom-" + b.Name, Name: b.Name, Description: strings.Join(b.IDs, ", "),
			Kind: "set", Icon: "folder-favorites", Custom: true}
		for _, id := range b.IDs {
			cb.Items = append(cb.Items, catalog.BundleItem{ID: id, Name: id})
		}
		out = append(out, cb)
	}
	return out
}

// bundlePage is a bundle's programs, with a button that installs those
// missing.
func (u *UI) bundlePage(b catalog.Bundle) *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Title: b.Name, Key: "bundle-" + b.Key,
		Closable: true,
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			ui.Text(c, b.Description).TextColor(pc.Palette.ViewText)
			var pkgs []model.Package
			for _, it := range b.Items {
				pkgs = append(pkgs, it.Package())
			}
			pkgs = u.Svc.Decorate(pkgs)
			var missing provider.Plan
			missing.Package = model.Package{Kind: model.Flatpak, ID: "bundle-" + b.Key, Name: b.Name}
			missing.Operation, missing.Real = provider.Install, true
			for _, p := range pkgs {
				if p.Kind == model.Flatpak && !p.Installed {
					if plan, err := u.Svc.Plan(p, "", provider.Install); err == nil {
						missing.Steps = append(missing.Steps, plan.Steps...)
						missing.Scope = plan.Scope
					}
				}
			}
			if len(missing.Steps) > 0 {
				if ui.PrimaryButton(c, "Installa quelli che mancano").Clicked() {
					u.ask(missing)
				}
			} else {
				kirigo.InlineMessage(c, pc, kirigo.Positive, "Tutti i programmi del bundle sono installati.")
			}
			if b.Kind == "workaround" {
				kirigo.InlineMessage(c, pc, kirigo.Information,
					"Le correzioni di v1 (MangoHud, gamescope, permessi) non sono ancora in v2: qui si installano solo i programmi.")
			}
			u.jobView(c, pc, service.JobKey(missing))
			for _, p := range pkgs {
				u.row(c, pc, page, p, rowOptions{})
			}
		}}
	return page
}

// detailsDefaultWidth is the details' width beside a list, in grid units,
// until the user drags it.
const detailsDefaultWidth = 30

func (u *UI) detailsWidth() float32 {
	if w := u.Svc.Settings().DetailsWidth; w > 0 {
		return w
	}
	return detailsDefaultWidth
}

// saveDetailsWidth keeps the width the user dragged the details to.
func (u *UI) saveDetailsWidth(w float32) {
	s := u.Svc.Settings()
	s.DetailsWidth = w
	u.Svc.SetSettings(s)
}

// screenshots is the package's screenshots in a row that scrolls: a click
// opens the viewer at that one.
func (u *UI) screenshots(c *ui.Context, pc *kirigo.PageContext, shots []string) {
	p := pc.Palette
	kirigo.Heading(c, pc, "Schermate", 3)
	ui.ScrollHorizontal(c).Gap(8).Height(186).Children(func() {
		for i, src := range shots {
			b := ui.ButtonBase(c.Key(i)).Size(320, 180).Radius(6).Background(p.View).Center().Cursor(ui.CursorPointer).
				Label(fmt.Sprintf("Schermata %d di %d", i+1, len(shots))).Shrink(0)
			b.Children(func() {
				if img := u.Images.Get(src); img != nil {
					ui.Image(c, img).Size(320, 180).Fit(ui.Contain).Radius(6)
				} else {
					ui.Spinner(c)
				}
			})
			if b.Hovered() {
				b.Border(1, p.Accent.Alpha(0.6))
			}
			if b.Clicked() {
				u.gallery = galleryState{shots: shots, at: i, on: true}
			}
		}
	})
}

// galleryState is the screenshots' viewer: which ones, which one shown.
type galleryState struct {
	shots []string
	at    int
	on    bool
}

// galleryDialog is the viewer: a screenshot as large as the window lets
// it, with the previous and the next (also with the arrow keys).
func (u *UI) galleryDialog(c *ui.Context) {
	g := &u.gallery
	if !g.on || len(g.shots) == 0 {
		g.on = false
		return
	}
	p := u.App.Palette()
	ww, wh := c.Size()
	w, h := max(320, min(ww-160, 1200)), max(200, min(wh-180, 760))
	n := len(g.shots)
	move := func(d int) { g.at = (g.at + d + n) % n; u.invalidate() }
	panel := ui.Modal(c, &g.on, func() {
		ui.Column(c).Gap(10).Width(w).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "Schermata %d di %d", g.at+1, n).FontSize(15).Bold().Grow(1)
				if ui.Button(c, "Chiudi").Clicked() {
					g.on = false
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				arrow := func(icon, label string, d int) {
					b := ui.ButtonBase(c.Key(icon)).Size(40, 40).Radius(20).Center().Shrink(0).Cursor(ui.CursorPointer).
						Label(label).Tooltip(label).Background(p.Button).Border(1, p.Separator)
					if b.Hovered() {
						b.Border(1, p.Accent.Alpha(0.6))
					}
					b.Children(func() {
						if svg := kirigo.Icon(icon, 22); svg != nil {
							ui.Icon(c, svg).Size(22, 22).TextColor(p.Text)
						}
					})
					if b.Clicked() && n > 1 {
						move(d)
					}
				}
				arrow("go-previous", "Schermata precedente", -1)
				ui.Column(c).Grow(1).Height(h).Radius(6).Background(p.View).Center().Children(func() {
					if img := u.Images.Get(g.shots[g.at]); img != nil {
						ui.Image(c, img).Size(w-100, h).Fit(ui.Contain).Radius(6)
					} else {
						ui.Spinner(c)
					}
				})
				arrow("go-next", "Schermata successiva", 1)
			})
		})
	})
	if g.on && n > 1 {
		if panel.OverlayShortcut(0, ui.KeyLeft) {
			move(-1)
		}
		if panel.OverlayShortcut(0, ui.KeyRight) {
			move(1)
		}
	}
}
