package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
	"github.com/Kasull-454/stratotanker-v2/internal/settings"
	"github.com/Kasull-454/stratotanker-v2/internal/sources"
)

// settingsState is the settings page's: the tab, and the settings being
// changed (saved with Cambia, as v1's window).
type settingsState struct {
	tab     int
	draft   settings.Settings
	editing bool // draft holds the page's changes
	saved   bool
	// the ScramJet tab: its config, read as the page opens, and the
	// repository to add
	scramjet map[string]string
	recipes  int
	repo     string
	// the Avanzato tab: the list exported, or read to import
	exported  string // what the last export said
	importErr string
	importing []model.Package
	importOff map[string]bool // the packages unchecked
}

var settingsTabs = []string{"Tipi", "Generale", "Interfaccia", "Tray", "Avanzato", "AppImage", "Flatpak", "ScramJet"}

// kindsOfSettings are the kinds of the Tipi tab, v1's.
var kindsOfSettings = []model.Kind{model.AppImage, model.Brew, model.Cargo, model.Flatpak, model.KDE, model.OSTree,
	model.ScramJet, model.Image}

func (u *UI) settingsPage() *kirigo.Page {
	u.settings.draft, u.settings.editing, u.settings.saved = u.Svc.Settings(), true, false
	u.settings.scramjet, u.settings.recipes = sources.ScramJetConfig(), len(sources.ScramJetRecipes())
	return &kirigo.Page{Key: "settings",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			p := pc.Palette
			d := &u.settings.draft
			ui.Tabs(c, &u.settings.tab, settingsTabs...).Label("Schede delle impostazioni")
			switch settingsTabs[u.settings.tab] {
			case "Tipi":
				ui.Text(c, "Controlla i tipi di applicazioni che desideri gestire").TextColor(p.MutedText)
				ui.Column(c).Gap(6).Padding(4, 8).Children(func() {
					for _, k := range kindsOfSettings {
						on := d.Enabled(k)
						if ui.Checkbox(c.Key(k), &on, k.Label()).Changed() {
							if d.Disabled == nil {
								d.Disabled = map[model.Kind]bool{}
							}
							if on {
								delete(d.Disabled, k)
							} else {
								d.Disabled[k] = true
							}
						}
					}
				})
			case "Generale":
				kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
					f.Row("Aggiornamenti", func() {
						ui.Checkbox(c, &d.CheckUpdates, "Controlla gli aggiornamenti all'avvio")
					})
				})
			case "Interfaccia":
				kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
					f.Row("Barra laterale", func() { ui.Checkbox(c, &d.SidebarCollapsed, "Ridotta alle icone") })
				})
				kirigo.InlineMessage(c, pc, kirigo.Information,
					"Colori, icone e stile vengono da Plasma e dalle preferenze Chiyuki (chiyukiappsrc).")
			case "Tray":
				kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
					f.Row("Avvio", func() { ui.Checkbox(c, &d.TrayAutostart, "Avvia con la sessione") })
					f.Row("Controllo", func() {
						ui.Select(c, &d.Interval, []string{"Ogni 30 minuti", "Ogni ora", "Ogni 6 ore", "Mai"}).Label("Intervallo")
					})
					f.Row("Notifiche", func() { ui.Checkbox(c, &d.Notify, "Notifica gli aggiornamenti") })
				})
				kirigo.InlineMessage(c, pc, kirigo.Warning, "La tray di v2 non c'è ancora: queste impostazioni vengono solo salvate.")
			case "Avanzato":
				u.portableTab(c, pc)
				ui.Text(c, "Impostazioni: "+settingsPath()).Font(mono).FontSize(12).TextColor(p.MutedText).Selectable()
			case "AppImage":
				kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
					f.Row("Cartella", func() { ui.TextInput(c, &d.AppImageDir).Label("Cartella delle AppImage").Grow(1) })
				})
				kirigo.InlineMessage(c, pc, kirigo.Information, "I repo GIT delle AppImage (GitHub, Codeberg, Forgejo) arriveranno da v1.")
			case "Flatpak":
				scope := 0
				if d.FlatpakScope == model.System {
					scope = 1
				}
				kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
					f.Row("Installazione", func() {
						if ui.Segmented(c, &scope, "Utente", "Sistema").Label("Installazione").Changed() {
							d.FlatpakScope = scopeOf(scope)
						}
					})
				})
				ui.Text(c, "Dove vanno le app nuove: quelle installate restano nella loro installazione.").FontSize(12).TextColor(p.MutedText)
			case "ScramJet":
				u.scramjetTab(c, pc)
				return // its actions run at once: no Cambia
			}
			ui.Row(c).Gap(8).Padding(12, 0, 0, 0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if u.settings.saved {
					ui.Text(c, "Salvate").TextColor(p.Positive).Grow(1)
				}
				if ui.Button(c, "Annulla le modifiche").Clicked() {
					u.settings.draft, u.settings.saved = u.Svc.Settings(), false
				}
				if ui.PrimaryButton(c, "Cambia").Clicked() {
					if u.Svc.SetSettings(*d) == nil {
						u.settings.saved = true
						u.App.Sidebar.Collapsed = d.SidebarCollapsed
					}
				}
			})
		}}
}

func settingsPath() string {
	return (&settings.Store{}).File()
}

func (u *UI) aboutPage() *kirigo.Page {
	return &kirigo.Page{Key: "about",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			kirigo.PlaceholderMessage(c, pc, "help-about", "StratoTanker v2",
				"Gestore di applicazioni per sistemi immutabili, in Go con kiriGO: Flatpak, AppImage, Homebrew, Cargo, KDE Store, ScramJet, rpm-ostree.")
			kirigo.Card(c, pc, func() {
				kirigo.Heading(c, pc, "Da dove viene", 3)
				for i, s := range []string{
					"Impostazione (un pacchetto, un piano di comandi da mostrare prima di eseguirli): ryomarket di Ryoku, GPL-3.0.",
					"Flatpak, Homebrew e Cargo: il codice di glazepkg di neur0map (GPL-3.0), copiato in internal/glaze e corretto.",
					"Flathub, rpm-ostree, KDE Store, bundle e immagine di sistema: StratoTanker v1, fork di bauh di Vinícius Moreira.",
					"Finestra, colori e menu di Plasma: libchiyuki (kiriGO).",
				} {
					ui.Text(c.Key(i), "• "+s).TextColor(pc.Palette.ViewText)
				}
			})
			kirigo.InlineMessage(c, pc, kirigo.Information,
				"Le operazioni chiedono conferma e poi si eseguono davvero. Fingono ancora (mostrano i comandi senza eseguirli): "+
					"ujust update, le AppImage, installazione e rimozione dal KDE Store.")
		}}
}

// scramjetTab is ScramJet's own actions: its recipes, its build container
// (a distrobox), the rebuild of what is out of date.
func (u *UI) scramjetTab(c *ui.Context, pc *kirigo.PageContext) {
	p := pc.Palette
	if !(provider.ScramJet{}).Available() {
		kirigo.PlaceholderMessage(c, pc, "run-build", "ScramJet non è installato",
			"Il comando scramjet non c'è né nel PATH né in ~/.local/bin.")
		return
	}
	cfg := u.settings.scramjet
	installed := 0
	for _, pkg := range u.Svc.Installed() {
		if pkg.Kind == model.ScramJet {
			installed++
		}
	}
	kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
		f.Section("Container")
		f.Row("Nome", func() { ui.Text(c, firstOf(cfg["BOX_NAME"], "predefinito di ScramJet")).TextColor(p.ViewText) })
		if cfg["BOX_IMAGE"] != "" {
			f.Row("Immagine", func() { ui.Text(c, cfg["BOX_IMAGE"]).Font(mono).TextColor(p.ViewText).Selectable() })
		}
		f.Row("Livello ABI", func() { ui.Text(c, firstOf(cfg["ABI_LEVEL"], "predefinito")).TextColor(p.ViewText) })
		f.Row("Pacchetti", func() {
			ui.Textf(c, "%d installati · %d ricette nei repository", installed, u.settings.recipes).TextColor(p.ViewText)
		})
	})
	for _, a := range []struct{ action, label, desc string }{
		{"update", "Aggiorna le ricette", "Scarica le ricette nuove dei repository (scramjet update)."},
		{"check", "Verifica il container", "Confronta le librerie dell'host con quelle del container (scramjet check)."},
		{"box-upgrade", "Aggiorna il container", "Aggiorna i pacchetti del distrobox in cui ScramJet compila (scramjet box upgrade)."},
		{"upgrade", "Ricompila gli obsoleti", "Ricompila i pacchetti con l'ABI cambiata o nuovi commit (scramjet upgrade)."},
	} {
		plan := provider.ScramJetAction(a.action, "")
		ui.Row(c.Key(a.action)).Gap(12).Padding(8, 12).Radius(8).AlignItems(ui.Center).
			Background(p.Window.Mix(p.View, 0.5)).Border(1, p.Separator).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
				ui.Text(c, a.label).Bold().TextColor(p.ViewText)
				ui.Text(c, a.desc).FontSize(12).TextColor(p.MutedText)
			})
			job := u.Svc.Job(service.JobKey(plan))
			if ui.Button(c, a.label).Disabled(job != nil && job.Running).Clicked() {
				u.ask(plan)
			}
		})
		u.jobView(c, pc, service.JobKey(plan))
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 0, 0, 0).Children(func() {
		ui.TextInput(c, &u.settings.repo).Placeholder("https://… (repository GIT di ricette)").Label("Repository di ricette").Grow(1)
		if ui.Button(c, "Aggiungi il repository").Disabled(strings.TrimSpace(u.settings.repo) == "").Clicked() {
			u.ask(provider.ScramJetAction("repo-add", strings.TrimSpace(u.settings.repo)))
			u.settings.repo = ""
		}
	})
	u.jobView(c, pc, service.JobKey(provider.ScramJetAction("repo-add", "")))
}

// portableTab is v1's export and import of the list of the apps (the same
// file, bauh-apps): what is installed, to install it again on another
// computer.
func (u *UI) portableTab(c *ui.Context, pc *kirigo.PageContext) {
	p := pc.Palette
	st := &u.settings
	kirigo.Heading(c, pc, "Elenco delle app", 3)
	ui.Text(c, "Esporta in un file ciò che è installato dai repository (Flatpak, Homebrew, Cargo, rpm-ostree, "+
		"ScramJet), per installarlo di nuovo su un altro computer. Il file è lo stesso di StratoTanker v1.").
		FontSize(12).TextColor(p.MutedText)
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "Esporta l'elenco…").Clicked() {
			u.exportList()
		}
		if ui.Button(c, "Importa un elenco…").Clicked() {
			u.importList()
		}
	})
	if st.exported != "" {
		kirigo.InlineMessage(c, pc, kirigo.Positive, st.exported)
	}
	if st.importErr != "" {
		kirigo.InlineMessage(c, pc, kirigo.Error, st.importErr)
	}
	if st.importing == nil {
		return
	}
	if len(st.importing) == 0 {
		kirigo.InlineMessage(c, pc, kirigo.Positive, "Tutto ciò che è nell'elenco è già installato.")
		return
	}
	var chosen []model.Package
	for _, pkg := range st.importing {
		if !st.importOff[pkg.Key()] {
			chosen = append(chosen, pkg)
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "Da installare: %d su %d", len(chosen), len(st.importing)).Bold().TextColor(p.ViewText).Grow(1)
		if ui.PrimaryButton(c, fmt.Sprintf("Installa i selezionati (%d)", len(chosen))).Disabled(len(chosen) == 0).Clicked() {
			u.ask(u.Svc.ImportPlan(chosen))
		}
	})
	u.jobView(c, pc, service.JobKey(u.Svc.ImportPlan(nil)))
	for _, pkg := range st.importing {
		on := !st.importOff[pkg.Key()]
		ui.Row(c.Key(pkg.Key())).Gap(10).Padding(4, 8).Radius(6).AlignItems(ui.Center).Background(p.View).Children(func() {
			ui.Checkbox(c, &on, "").Label("Importa " + pkg.Name)
			u.icon(c, pkg, 24)
			ui.Text(c, pkg.Name).TextColor(p.ViewText).Grow(1).Shrink(1).Ellipsis("…")
			where := pkg.Remote
			if pkg.Scope != "" {
				where += " · " + pkg.Scope.Label()
			}
			ui.Text(c, where).FontSize(12).TextColor(p.MutedText)
			kindIcon(c, p, pkg.Kind)
		})
		if on == st.importOff[pkg.Key()] { // changed
			st.importOff[pkg.Key()] = !on
		}
	}
}

// exportList asks where to save the list, off the main thread, and writes it.
func (u *UI) exportList() {
	w := u.App.Window
	if w == nil {
		return
	}
	go func() {
		home, _ := os.UserHomeDir()
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w, Title: "Esporta l'elenco delle app",
			DefaultPath: filepath.Join(home, fmt.Sprintf("stratotanker-apps-%s.json", time.Now().Format("2006-01-02")))})
		if err != nil || path == "" {
			return
		}
		e, err := u.Svc.WriteExport(path)
		w.Update(func() {
			if err != nil {
				u.settings.exported, u.settings.importErr = "", "Non è stato possibile scrivere il file: "+err.Error()
				return
			}
			n := len(e.Flatpak) + len(e.Brew) + len(e.Cargo) + len(e.OSTree) + len(e.ScramJet)
			u.settings.exported = fmt.Sprintf("Esportate %d app in %s (Flatpak %d, Homebrew %d, Cargo %d, rpm-ostree %d, ScramJet %d).",
				n, path, len(e.Flatpak), len(e.Brew), len(e.Cargo), len(e.OSTree), len(e.ScramJet))
			u.settings.importErr = ""
		})
	}()
}

// importList asks for a list, off the main thread, and shows what of it is
// missing here.
func (u *UI) importList() {
	w := u.App.Window
	if w == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w, Title: "Importa un elenco di app",
			Filters: []mygo.FileFilter{{Name: "Elenco di app", Extensions: []string{"json"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		w.Update(func() { u.loadImport(data, err) })
	}()
}

// loadImport shows what of a list is missing here.
func (u *UI) loadImport(data []byte, err error) {
	st := &u.settings
	st.exported, st.importErr, st.importing = "", "", nil
	if err != nil {
		st.importErr = "Non è stato possibile leggere il file: " + err.Error()
		return
	}
	e, err := service.ReadExport(data)
	if err != nil {
		st.importErr = err.Error()
		return
	}
	st.importing, st.importOff = u.Svc.Missing(e), map[string]bool{}
	if st.importing == nil {
		st.importing = []model.Package{}
	}
}
