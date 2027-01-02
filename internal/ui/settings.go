package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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

// settingsState is what the settings' sections keep between frames: the
// settings themselves are saved at each change, as in every kiriGO app.
type settingsState struct {
	// the ScramJet section: its config, read as the window opens, and the
	// repository to add
	scramjet map[string]string
	recipes  int
	read     bool
	repo     string
	// the Avanzato section: the list exported, or read to import
	exported  string // what the last export said
	importErr string
	importing []model.Package
	importOff map[string]bool // the packages unchecked
}

// The settings' sections, as kiriGO's settings window shows them:
// Generale, then kiriGO's own Aspetto (secLook), then StratoTanker's (v1's
// tabs).
const (
	secGeneral  = "Generale"
	secLook     = "Aspetto"
	secKinds    = "Tipi"
	secFlatpak  = "Flatpak"
	secAppImage = "AppImage"
	secScramJet = "ScramJet"
	secTray     = "Tray"
	secAdvanced = "Avanzato"
)

// kindsOfSettings are the kinds of the Tipi section, v1's.
var kindsOfSettings = []model.Kind{model.AppImage, model.Brew, model.Cargo, model.Flatpak, model.KDE, model.OSTree,
	model.ScramJet, model.Image}

// settingsWindow is StratoTanker's settings in kiriGO's own window:
// "Impostazioni & info" at the bottom of the sidebar opens it, with the
// sections in its sidebar and Informazioni at its bottom.
func (u *UI) settingsWindow() *kirigo.Settings {
	return &kirigo.Settings{
		// kiriGO's Aspetto (style, colors, transparency, window buttons,
		// as chiyukiappsrc has them), with StratoTanker's sidebar after
		Appearance: u.lookRows,
		Sections: []kirigo.SettingsSection{
			{Title: secGeneral, Icon: "preferences-system", Content: u.prefs(u.generalSection)},
			{Title: secKinds, Icon: "view-list-icons", Content: u.prefs(u.kindsSection)},
			{Title: secFlatpak, Icon: model.Flatpak.Icon(), Content: u.prefs(u.flatpakSection)},
			{Title: secAppImage, Icon: model.AppImage.Icon(), Content: u.prefs(u.appImageSection)},
			{Title: secScramJet, Icon: model.ScramJet.Icon(), Content: func(c *ui.Context, pc *kirigo.PageContext) {
				u.scramjetTab(c, pc)
			}},
			{Title: secTray, Icon: "preferences-desktop-notification", Content: u.prefs(u.traySection)},
			{Title: secAdvanced, Icon: "configure", Content: func(c *ui.Context, pc *kirigo.PageContext) {
				u.portableTab(c, pc)
				kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
					f.Section("File")
					f.Row("Impostazioni", func() {
						ui.Text(c, settingsPath()).Font(mono).FontSize(12).TextColor(pc.Palette.MutedText).Selectable()
					})
				})
			}},
		},
		About: kirigo.About{
			Icon:    "stratotanker",
			Tagline: "Gestore di applicazioni per sistemi immutabili",
			License: "GPL-3.0",
			Website: "https://github.com/Kasull-454/sic-stratotanker",
			Credits: []kirigo.Credit{
				{Name: "ryomarket", What: "di Ryoku, GPL-3.0: un pacchetto, un piano di comandi da mostrare prima di eseguirli",
					URL: "https://github.com/Ryoku-dev/ryomarket"},
				{Name: "glazepkg", What: "di neur0map, GPL-3.0: Flatpak, Homebrew e Cargo, in internal/glaze",
					URL: "https://github.com/neur0map/glazepkg"},
				{Name: "StratoTanker v1", What: "fork di bauh di Vinícius Moreira: Flathub, rpm-ostree, KDE Store, bundle, immagine di sistema",
					URL: "https://github.com/Kasull-454/sic-stratotanker/tree/v1"},
			},
			Content: func(c *ui.Context, pc *kirigo.PageContext) {
				kirigo.InlineMessage(c, pc, kirigo.Information,
					"Le operazioni chiedono conferma e poi si eseguono davvero. Fingono ancora (mostrano i comandi senza eseguirli): "+
						"ujust update, le AppImage, installazione e rimozione dal KDE Store.")
			},
		},
		OnClose: func() { u.settings.read = false }, // ScramJet's config, read again at the next opening
	}
}

// prefs is a section that changes the settings: it gets them, and what it
// changed is saved at once.
func (u *UI) prefs(body func(c *ui.Context, pc *kirigo.PageContext, d *settings.Settings)) func(*ui.Context, *kirigo.PageContext) {
	return func(c *ui.Context, pc *kirigo.PageContext) {
		before := u.Svc.Settings()
		d := before.Clone()
		body(c, pc, &d)
		if !reflect.DeepEqual(before, d) {
			u.saveSettings(d)
		}
	}
}

func (u *UI) saveSettings(d settings.Settings) {
	if u.Svc.SetSettings(d) == nil {
		u.App.Sidebar.Collapsed = d.SidebarCollapsed
		u.invalidate()
	}
}

func (u *UI) generalSection(c *ui.Context, pc *kirigo.PageContext, d *settings.Settings) {
	kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
		f.Section("Aggiornamenti")
		f.Row("Controlla all'avvio", func() { ui.Switch(c, &d.CheckUpdates).Label("Controlla gli aggiornamenti all'avvio") })
	})
}

// lookRows are StratoTanker's rows in kiriGO's Aspetto, after its own.
func (u *UI) lookRows(c *ui.Context, pc *kirigo.PageContext, f *kirigo.Form) {
	before := u.Svc.Settings()
	d := before.Clone()
	f.Section("Barra laterale")
	f.Row("Ridotta alle icone", func() { ui.Switch(c, &d.SidebarCollapsed).Label("Barra laterale ridotta alle icone") })
	if !reflect.DeepEqual(before, d) {
		u.saveSettings(d)
	}
}

func (u *UI) kindsSection(c *ui.Context, pc *kirigo.PageContext, d *settings.Settings) {
	kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
		f.Section("Tipi di applicazioni da gestire")
		for _, k := range kindsOfSettings {
			f.Row(k.Label(), func() {
				on := d.Enabled(k)
				if ui.Switch(c.Key(k), &on).Label("Gestisci " + k.Label()).Changed() {
					if d.Disabled == nil {
						d.Disabled = map[model.Kind]bool{}
					}
					if on {
						delete(d.Disabled, k)
					} else {
						d.Disabled[k] = true
					}
				}
			})
		}
	})
}

func (u *UI) flatpakSection(c *ui.Context, pc *kirigo.PageContext, d *settings.Settings) {
	scope := 0
	if d.FlatpakScope == model.System {
		scope = 1
	}
	kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
		f.Section("Installazione")
		f.Row("App nuove", func() {
			if ui.Segmented(c, &scope, "Utente", "Sistema").Label("Installazione delle app nuove").Changed() {
				d.FlatpakScope = scopeOf(scope)
			}
		})
	})
	ui.Text(c, "Dove vanno le app nuove: quelle installate restano nella loro installazione.").FontSize(12).
		TextColor(pc.Palette.MutedText)
}

func (u *UI) appImageSection(c *ui.Context, pc *kirigo.PageContext, d *settings.Settings) {
	kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
		f.Section("AppImage")
		f.Row("Cartella", func() { ui.TextInput(c, &d.AppImageDir).Label("Cartella delle AppImage").Grow(1) })
	})
	kirigo.InlineMessage(c, pc, kirigo.Information, "I repo GIT delle AppImage (GitHub, Codeberg, Forgejo) arriveranno da v1.")
}

func (u *UI) traySection(c *ui.Context, pc *kirigo.PageContext, d *settings.Settings) {
	kirigo.FormLayout(c, pc, func(f *kirigo.Form) {
		f.Section("Tray")
		f.Row("Avvia con la sessione", func() { ui.Switch(c, &d.TrayAutostart).Label("Avvia con la sessione") })
		f.Row("Controllo", func() {
			ui.Select(c, &d.Interval, []string{"Ogni 30 minuti", "Ogni ora", "Ogni 6 ore", "Mai"}).Label("Intervallo")
		})
		f.Row("Notifiche", func() { ui.Switch(c, &d.Notify).Label("Notifica gli aggiornamenti") })
	})
	kirigo.InlineMessage(c, pc, kirigo.Warning, "La tray di v2 non c'è ancora: queste impostazioni vengono solo salvate.")
}

func settingsPath() string {
	return (&settings.Store{}).File()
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
	if !u.settings.read {
		u.settings.scramjet, u.settings.recipes, u.settings.read = sources.ScramJetConfig(), len(sources.ScramJetRecipes()), true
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
