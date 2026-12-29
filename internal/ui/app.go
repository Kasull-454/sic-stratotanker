// Package ui is StratoTanker's window, in kiriGO (libchiyuki/kirigo): a
// sidebar with the sections, which collapses to its icons; its header with
// the distribution and the counts; the search field always centered over
// the headers; and a row of pages where a package's details open beside the
// list it was chosen from. The pages follow StratoTanker v1's.
package ui

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/controls"
	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
)

// searchW is the search field's width: twice the "Aggiorna tutto" button's
// (updateW), which takes its place in the Aggiornamenti page.
const (
	// listColumn is the width of a list beside its details, at least, in
	// grid units: kiriGO gives the details the rest, down to their MinWidth.
	listColumn = 26
	updateW    = 190
	searchW    = 2 * updateW
)

// UI is the window's state.
type UI struct {
	App    kirigo.App
	Svc    *service.Service
	Images *catalog.Images

	section string
	query   string
	search  ui.Handle // the search field, for the focus
	// focusSearch gives the field the focus in the next frame.
	focusSearch bool

	home      homeState
	installed filterState
	results   filterState
	updates   updatesState
	local     localState
	settings  settingsState
	confirm   *provider.Plan // the operation waiting for a yes
	confirmOn bool
	// the output window: the job it shows
	output       string
	outputOn     bool
	copied       bool
	outputScroll ui.ScrollState
	failedShown  map[string]bool
}

// AppID names the app: its group in chiyukiappsrc, [App][stratotanker].
const AppID = "stratotanker"

// New makes the window's state over a service, on the Home, and starts
// reading the computer.
func New(svc *service.Service, images *catalog.Images) *UI {
	u := &UI{Svc: svc, Images: images, section: "home"}
	u.App.Title = "StratoTanker"
	u.App.AppID = AppID
	svc.Changed = u.invalidate
	images.Changed = u.invalidate
	u.App.Sidebar = kirigo.Sidebar{Collapsible: true, NoToggle: true, Collapsed: svc.Settings().SidebarCollapsed,
		Header: u.sidebarHeader, Footer: u.sidebarFooter}
	u.App.HeaderCenter = u.headerCenter
	u.App.HeaderCenterWidth = searchW
	u.App.MenuAtStart = true // the app's menu at the top left, beside the sidebar
	// listColumn is the narrowest the list beside the details gets: its
	// rows keep their button inside it
	u.App.ColumnWidth = listColumn
	u.updates.selected = map[string]bool{}
	u.failedShown = map[string]bool{}
	u.App.Pages.Push(u.homePage())
	u.drawer()
	svc.Refresh()
	return u
}

func (u *UI) invalidate() {
	if u.App.Window != nil {
		u.App.Window.Invalidate()
	}
}

// NewWindow opens the window, with the app's menu.
func (u *UI) NewWindow() *mygo.Window {
	u.App.Menu = u.menu()
	return u.App.NewWindow(mygo.WindowOptions{Width: 1180, Height: 760, Content: ui.View(u.View)})
}

// View is the window's view: kiriGO's, with the drawer's counts kept up to
// date, the typing that opens the search, and the confirmation dialog.
func (u *UI) View(c *ui.Context) {
	u.drawer()
	u.typeToSearch(c)
	u.App.View(c)
	u.confirmDialog(c)
	u.repoDialog(c)
	u.outputDialog(c)
}

type section struct {
	key, text, icon string
	page            func() *kirigo.Page
}

func (u *UI) sections() []section {
	updates := "Aggiornamenti"
	if n := u.updateCount(); n > 0 {
		updates = fmt.Sprintf("Aggiornamenti · %d", n)
	}
	return []section{
		{"home", "Home", "go-home", u.homePage},
		{"categories", "Categorie", "view-list-icons", u.categoriesPage},
		{"bundles", "Bundle", "package-x-generic", u.bundlesPage},
		{"installed", "Installati", "drive-harddisk", u.installedPage},
		{"updates", updates, "update-none", u.updatesPage},
		{"local", "Pacchetti locali", "document-import", u.localPage},
		{"settings", "Impostazioni", "configure", u.settingsPage},
		{"about", "Informazioni", "help-about", u.aboutPage},
	}
}

func (u *UI) updateCount() int {
	n := len(u.Svc.Updates())
	if u.Svc.ImageUpdate() != "" && u.Svc.Settings().Enabled(model.Image) {
		n++
	}
	return n
}

// drawer is the sidebar's entries: one for each section.
func (u *UI) drawer() {
	u.App.Drawer = u.App.Drawer[:0]
	for _, s := range u.sections() {
		u.App.Drawer = append(u.App.Drawer, kirigo.Action{Text: s.text, Icon: s.icon, Checked: u.section == s.key,
			Do: func() { u.open(s.key) }})
	}
}

// open shows a section.
func (u *UI) open(key string) {
	if key == "search" {
		u.section = key
		u.App.Pages.ReplaceAll(u.searchPage())
		u.invalidate()
		return
	}
	for _, s := range u.sections() {
		if s.key == key {
			u.section = key
			u.App.Pages.ReplaceAll(s.page())
			u.invalidate()
			return
		}
	}
}

// sidebarHeader is the distribution, with the counts: v1's header. Its
// logo collapses and expands the sidebar.
func (u *UI) sidebarHeader(c *ui.Context, collapsed bool) {
	p := u.App.Palette()
	sys := u.Svc.System()
	logo := ui.ButtonBase(c.Key("distro-logo")).Size(32, 32).Center().Shrink(0).Cursor(ui.CursorPointer).
		Label("Riduci o estendi la barra laterale").Tooltip("Riduci o estendi la barra laterale")
	logo.Children(func() {
		if img := u.Images.Get(sys.Logo); img != nil {
			ui.Image(c, img).Size(28, 28).Fit(ui.Contain)
		} else if svg := controls.ThemeIcon(28, "distributor-logo", "start-here-kde"); svg != nil {
			ui.Image(c, svg).Size(28, 28)
		}
	})
	if logo.Clicked() {
		u.App.Sidebar.Toggle()
		u.saveCollapsed()
	}
	if collapsed {
		return
	}
	name := sys.Name
	if name == "" {
		name = "StratoTanker"
	}
	updates := u.updateCount()
	ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(14).Bold().TextColor(p.HeaderText).Ellipsis("…").Shrink(1)
		switch {
		case u.Svc.Scanning() || u.Svc.Checking():
			ui.Spinner(c).Size(14, 14).Tooltip("Controllo degli aggiornamenti…")
		case updates > 0:
			ui.Badge(c, fmt.Sprintf("%d nuovi", updates))
		}
	})
}

func (u *UI) saveCollapsed() {
	s := u.Svc.Settings()
	s.SidebarCollapsed = u.App.Sidebar.Collapsed
	u.Svc.SetSettings(s)
}

// sidebarFooter is v1's "add a package" button, as an entry of the
// sidebar. The app's menu is the header's application menu button (kiriGO's,
// where KWin's layout puts it).
func (u *UI) sidebarFooter(c *ui.Context, collapsed bool) {
	p := u.App.Palette()
	if u.footerEntry(c, p, "package-x-generic", "Aggiungi un pacchetto", collapsed).Clicked() {
		u.open("local")
	}
}

// footerEntry is an entry at the bottom of the sidebar: its icon and text,
// the icon alone where the sidebar is collapsed.
func (u *UI) footerEntry(c *ui.Context, p kirigo.Palette, icon, label string, collapsed bool) ui.Element {
	e := ui.ButtonBase(c.Key(icon)).Height(34).Radius(6).Padding(0, 8).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	if e.Hovered() {
		e.Background(p.Hover.Alpha(0.3))
	}
	e.Children(func() {
		row := ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1)
		if collapsed {
			row.Justify(ui.Center)
		}
		row.Children(func() {
			if svg := kirigo.Icon(icon, 16); svg != nil {
				ui.Icon(c, svg).Size(16, 16).TextColor(p.Text)
			}
			if !collapsed {
				ui.Text(c, label).TextColor(p.Text).Grow(1).Ellipsis("…")
			}
		})
	})
	return e
}

func (u *UI) footerButton(c *ui.Context, p kirigo.Palette, icon, label string) ui.Element {
	e := ui.ButtonBase(c.Key(icon)).Size(24, 24).Radius(12).Center().Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	if e.Hovered() {
		e.Background(p.Hover.Alpha(0.3))
	}
	e.Children(func() {
		if svg := kirigo.Icon(icon, 14); svg != nil {
			ui.Icon(c, svg).Size(14, 14).TextColor(p.MutedText)
		}
	})
	return e
}

// headerCenter is the search field, always centered over the headers; in
// the Aggiornamenti page the button that updates the selected packages, half
// as wide.
func (u *UI) headerCenter(c *ui.Context) {
	if u.section == "updates" {
		n := len(u.selectedUpdates())
		label := fmt.Sprintf("Aggiorna i selezionati (%d)", n)
		if ui.PrimaryButton(c, label).Width(updateW).Disabled(n == 0).Clicked() {
			u.updateSelected()
		}
		return
	}
	p := u.App.Palette()
	box := ui.Row(c.Key("search-box")).Width(searchW).Height(30).Gap(6).Padding(0, 6, 0, 10).Radius(15).
		AlignItems(ui.Center).Background(p.View).Border(1, p.Separator).Label("Campo di ricerca")
	box.Children(func() {
		if svg := kirigo.Icon("search", 16); svg != nil {
			ui.Icon(c, svg).Size(16, 16).TextColor(p.MutedText)
		}
		f := ui.TextInput(c, &u.query).Placeholder("Cerca tra Flatpak, AppImage, Homebrew, Cargo, KDE Store, RPM…").
			Label("Cerca").Grow(1).Shrink(1).MinWidth(0).Background(ui.Transparent).Border(0, ui.Transparent).Bind(&u.search)
		if u.focusSearch {
			n := len([]rune(u.query))
			f.Focus().SetTextSelection(n, n) // the caret after what was typed
			u.focusSearch = false
		}
		if (f.Changed() || f.Clicked()) && u.section != "search" {
			u.open("search") // a click, or a letter, opens the results
			u.focusSearch = true
		}
		if u.query != "" {
			if e := u.footerButton(c, p, "edit-clear", "Svuota la ricerca"); e.Clicked() {
				u.query = ""
				u.focusSearch = true
			}
		}
	})
	if box.Hovered() || u.search.Focused(c) {
		box.Border(1, p.Accent.Alpha(0.7))
	}
}

// typeToSearch: a letter typed in any page, out of a text field, goes to the
// search field and opens the results (v1's search at the first letter).
func (u *UI) typeToSearch(c *ui.Context) {
	if u.search.Focused(c) || u.confirmOn || u.local.addingRepo || u.outputOn {
		return
	}
	for k := ui.KeyA; k <= ui.KeyZ; k++ {
		letter := string(rune('a' + int(k-ui.KeyA)))
		c.OnShortcut(0, k, func() { u.typed(letter) })
		c.OnShortcut(ui.Shift, k, func() { u.typed(string(rune('A' + int(k-ui.KeyA)))) })
	}
	for k := ui.Key0; k <= ui.Key9; k++ {
		digit := string(rune('0' + int(k-ui.Key0)))
		c.OnShortcut(0, k, func() { u.typed(digit) })
	}
}

func (u *UI) typed(s string) {
	if u.section == "settings" && u.settings.editing {
		return
	}
	u.query += s
	u.open("search")
	u.focusSearch = true
}

func (u *UI) menu() *mygo.Menu {
	open := func(key string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { u.open(key) }
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "File", Submenu: []*mygo.MenuItem{
			{Label: "Cerca", Accelerator: "CmdOrCtrl+F", Click: func(*mygo.MenuItem, *mygo.Window) { u.open("search"); u.focusSearch = true }},
			{Label: "Installa da file locale…", Accelerator: "CmdOrCtrl+O", Click: open("local")},
			{Label: "Esporta l'elenco delle app…", Click: func(*mygo.MenuItem, *mygo.Window) { u.openSettingsTab("Avanzato"); u.exportList() }},
			{Label: "Importa un elenco di app…", Click: func(*mygo.MenuItem, *mygo.Window) { u.openSettingsTab("Avanzato"); u.importList() }},
			{Label: "Aggiorna gli elenchi", Accelerator: "F5", Click: func(*mygo.MenuItem, *mygo.Window) { u.Svc.Refresh() }},
			{Label: "Impostazioni…", Accelerator: "CmdOrCtrl+,", Click: open("settings")},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "Visualizza", Submenu: []*mygo.MenuItem{
			{Label: "Home", Accelerator: "CmdOrCtrl+1", Click: open("home")},
			{Label: "Categorie", Accelerator: "CmdOrCtrl+2", Click: open("categories")},
			{Label: "Bundle", Accelerator: "CmdOrCtrl+3", Click: open("bundles")},
			{Label: "Installati", Accelerator: "CmdOrCtrl+4", Click: open("installed")},
			{Label: "Aggiornamenti", Accelerator: "CmdOrCtrl+5", Click: open("updates")},
			mygo.Separator(),
			{Label: "Riduci o estendi la barra laterale", Accelerator: "CmdOrCtrl+B",
				Click: func(*mygo.MenuItem, *mygo.Window) { u.App.Sidebar.Toggle(); u.saveCollapsed(); u.invalidate() }},
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Label: "Aiuto", Submenu: []*mygo.MenuItem{{Label: "Informazioni", Click: open("about")}}},
	})
}

// openSettingsTab shows a tab of the settings.
func (u *UI) openSettingsTab(name string) {
	u.open("settings")
	for i, t := range settingsTabs {
		if t == name {
			u.settings.tab = i
		}
	}
}
