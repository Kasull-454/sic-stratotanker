package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
	"github.com/Kasull-454/stratotanker-v2/internal/settings"
)

// localState is the Pacchetti locali page's fields.
type localState struct {
	path       string
	recipe     string
	bundleName string
	bundleIDs  string
	// the "Aggiungi repo custom" dialog
	addingRepo bool
	repoFor    model.Package
	repoName   string
	repoURL    string
}

// localPage is v1's "Installa da file locale", with the ScramJet recipes
// and custom bundles added there, and what was installed from a file,
// grouped as the Categorie page groups its apps.
func (u *UI) localPage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "local",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			p := pc.Palette
			kirigo.Card(c, pc, func() {
				kirigo.Heading(c, pc, "Installa da file locale", 3)
				ui.Text(c, "Scegli il file da installare (.flatpak, .flatpakref, .flatpakrepo, .AppImage o .rpm):").
					FontSize(12).TextColor(p.MutedText)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &u.local.path).Placeholder("Percorso del file").Label("File").Grow(1)
					if ui.Button(c, "Scegli…").Clicked() {
						u.chooseFile()
					}
				})
				if strings.TrimSpace(u.local.path) != "" {
					plan, err := provider.LocalPlan(strings.TrimSpace(u.local.path), u.Svc.Settings().FlatpakScope)
					if err != nil {
						kirigo.InlineMessage(c, pc, kirigo.Error, err.Error())
					} else {
						u.planView(c, pc, plan)
						u.jobView(c, pc, service.JobKey(plan))
					}
				}

				ui.Column(c).Height(1).Background(p.Separator).Margin(4, 0)
				kirigo.Heading(c, pc, "Ricette ScramJet", 4)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &u.local.recipe).Placeholder("Ricetta .scram o .sjpkg").Label("Ricetta ScramJet").Grow(1)
					if ui.Button(c, "Aggiungi").Disabled(strings.TrimSpace(u.local.recipe) == "").Clicked() {
						u.changeSettings(func(s *settings.Settings) { s.Recipes = append(s.Recipes, strings.TrimSpace(u.local.recipe)) })
						u.local.recipe = ""
					}
				})
				for i, r := range u.Svc.Settings().Recipes {
					plan := provider.RecipePlan(r)
					u.listedItem(c.Key("recipe-"+r), p, "run-build", r, "", func() { u.ask(plan) }, func() {
						u.changeSettings(func(s *settings.Settings) { s.Recipes = slices.Delete(s.Recipes, i, i+1) })
					})
				}

				kirigo.Heading(c, pc, "Bundle personali", 4)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &u.local.bundleName).Placeholder("Nome").Label("Nome del bundle").Width(160)
					ui.TextInput(c, &u.local.bundleIDs).Placeholder("ID Flatpak, separati da virgole").Label("App del bundle").Grow(1)
					ok := strings.TrimSpace(u.local.bundleName) != "" && len(splitIDs(u.local.bundleIDs)) > 0
					if ui.Button(c, "Aggiungi").Disabled(!ok).Clicked() {
						b := settings.Bundle{Name: strings.TrimSpace(u.local.bundleName), IDs: splitIDs(u.local.bundleIDs)}
						u.changeSettings(func(s *settings.Settings) { s.Bundles = append(s.Bundles, b) })
						u.local.bundleName, u.local.bundleIDs = "", ""
					}
				})
				for i, b := range u.Svc.Settings().Bundles {
					u.listedItem(c.Key("bundle-"+b.Name), p, "folder-favorites", b.Name, strings.Join(b.IDs, ", "), nil, func() {
						u.changeSettings(func(s *settings.Settings) { s.Bundles = slices.Delete(s.Bundles, i, i+1) })
					})
				}
			})

			local := u.Svc.Local()
			if len(local) == 0 {
				kirigo.PlaceholderMessage(c, pc, "document-import", "Nessun pacchetto installato da file", "")
			}
			for _, kind := range []model.Kind{model.Flatpak, model.AppImage, model.OSTree, model.ScramJet} {
				var of []model.Package
				for _, pkg := range local {
					if pkg.Kind == kind {
						of = append(of, pkg)
					}
				}
				if len(of) == 0 {
					continue
				}
				kirigo.Heading(c.Key(kind), pc, kind.Label(), 2)
				for _, pkg := range of {
					var extra func()
					if kind == model.Flatpak {
						extra = func() { u.searchRemotesButton(c, pkg) }
					}
					u.row(c, pc, page, pkg, rowOptions{extra: extra})
					u.jobView(c, pc, service.JobKey(provider.ReinstallFromPlan(pkg, "")))
				}
			}
		}}
	return page
}

func splitIDs(s string) []string {
	var out []string
	for _, id := range strings.Split(s, ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// listedItem is a recipe or a bundle under its field, with a button that
// removes it (and one that installs it, when install is given).
func (u *UI) listedItem(c *ui.Context, p kirigo.Palette, icon, name, note string, install, remove func()) {
	ui.Row(c).Gap(10).Padding(4, 8).Radius(6).AlignItems(ui.Center).Background(p.View).Children(func() {
		if svg := kirigo.Icon(icon, 16); svg != nil {
			ui.Icon(c, svg).Size(16, 16).TextColor(p.MutedText)
		}
		ui.Text(c, name).TextColor(p.ViewText).Shrink(1).Ellipsis("…")
		ui.Text(c, note).FontSize(12).TextColor(p.MutedText).Grow(1).Shrink(1).Ellipsis("…")
		if install != nil && ui.Button(c, "Installa").Clicked() {
			install()
		}
		if ui.Button(c, "Elimina").Clicked() {
			remove()
		}
	})
}

func (u *UI) changeSettings(change func(*settings.Settings)) {
	s := u.Svc.Settings()
	change(&s)
	u.Svc.SetSettings(s)
}

// chooseFile opens the system's file dialog, off the main thread.
func (u *UI) chooseFile() {
	w := u.App.Window
	if w == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w, Title: "Installa da file locale",
			Filters: []mygo.FileFilter{{Name: "Pacchetti", Extensions: []string{"flatpak", "flatpakref", "flatpakrepo", "AppImage", "appimage", "rpm"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		w.Update(func() { u.local.path = paths[0] })
	}()
}

// searchRemotesButton is "Cerca nei repo" of a local Flatpak: a remote that
// has the app reinstalls it from there (so it updates); none opens "Aggiungi
// repo custom".
func (u *UI) searchRemotesButton(c *ui.Context, pkg model.Package) {
	f := u.Svc.Found(pkg)
	switch {
	case f != nil && f.Searching:
		ui.Spinner(c)
	case f != nil && f.Remote != "":
		if ui.Button(c, "Reinstalla da "+f.Remote).Clicked() {
			u.ask(provider.ReinstallFromPlan(pkg, f.Remote))
		}
	case f != nil:
		if ui.Button(c, "Aggiungi repo custom").Clicked() {
			u.openRepoDialog(pkg)
		}
	default:
		if ui.Button(c, "Cerca nei repo").Clicked() {
			u.Svc.SearchRemotes(pkg)
		}
	}
	if f != nil && !f.Searching && f.Remote == "" && u.local.repoFor.Key() != pkg.Key() && !u.local.addingRepo {
		u.openRepoDialog(pkg) // not found: the pop-up opens by itself, once
	}
}

func (u *UI) openRepoDialog(pkg model.Package) {
	u.local.repoFor, u.local.addingRepo = pkg, true
	u.local.repoName, u.local.repoURL = "", ""
}

// repoDialog is "Aggiungi repo custom": a Flatpak repository by its name
// and address (a .flatpakrepo, or the repository's URL), added for real.
func (u *UI) repoDialog(c *ui.Context) {
	if !u.local.addingRepo {
		return
	}
	p := u.App.Palette()
	pkg := u.local.repoFor
	ui.Modal(c, &u.local.addingRepo, func() {
		ui.Column(c).Gap(10).Width(520).Children(func() {
			ui.Text(c, "Aggiungi repo custom").FontSize(16).Bold()
			ui.Text(c, "Nessun repo configurato ha "+pkg.ID+". Aggiungi quello da cui arriva, per riceverne gli aggiornamenti.").
				TextColor(p.MutedText)
			ui.TextInput(c, &u.local.repoName).Placeholder("Nome (es. inkycap)").Label("Nome del repo").AutoFocus()
			ui.TextInput(c, &u.local.repoURL).Placeholder("Indirizzo: https://…/app.flatpakrepo").Label("Indirizzo del repo")
			name, address := strings.TrimSpace(u.local.repoName), strings.TrimSpace(u.local.repoURL)
			scope := pkg.Scope
			if scope == "" {
				scope = model.User
			}
			plan := provider.RemoteAddPlan(name, address, scope)
			if name != "" && address != "" {
				ui.Text(c, "$ "+plan.Steps[0].Command()).Font(mono).FontSize(12).Padding(6, 10).Radius(6).Background(p.View)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "Annulla").Clicked() {
					u.local.addingRepo = false
				}
				if ui.PrimaryButton(c, "Aggiungi").Disabled(name == "" || address == "").Clicked() {
					u.local.addingRepo = false
					u.start(plan) // the dialog was the confirmation
				}
			})
		})
	})
}
