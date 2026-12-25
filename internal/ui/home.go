package ui

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// homeState is the Home's: the banner's app and the list shown.
type homeState struct {
	featured int
	list     int
	turned   time.Time
}

// featuredCount is how many apps the banner turns through.
const featuredCount = 5

func (u *UI) homePage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "home",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			trending := u.Svc.List("home:trending")
			if n := min(featuredCount, len(trending.Packages)); n > 0 {
				u.banner(c, pc, page, trending.Packages, n)
			}
			labels := make([]string, len(catalog.HomeLists))
			for i, l := range catalog.HomeLists {
				labels[i] = l.Label
			}
			ui.Segmented(c, &u.home.list, labels...).Label("Elenco").FillWidth()
			l := u.Svc.List("home:" + catalog.HomeLists[u.home.list].Key)
			if placeholderList(c, pc, l, "Nessuna app") {
				return
			}
			for _, pkg := range l.Packages {
				u.row(c, pc, page, pkg, rowOptions{})
			}
		}}
	return page
}

// banner is the Home's featured app, which turns every few seconds, with
// its dots: v1's banner.
func (u *UI) banner(c *ui.Context, pc *kirigo.PageContext, from *kirigo.Page, apps []model.Package, n int) {
	p := pc.Palette
	now := c.Now()
	if u.home.turned.IsZero() {
		u.home.turned = now
	}
	if now.Sub(u.home.turned) >= 8*time.Second {
		u.home.featured, u.home.turned = (u.home.featured+1)%n, now
	}
	c.After(8*time.Second - now.Sub(u.home.turned))
	a := apps[u.home.featured%n]
	b := ui.Row(c.Key("banner")).Gap(20).Padding(20, 24).Radius(12).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Gradient(p.Accent.Alpha(0.30), p.Window.Mix(p.View, 0.5), 0).Border(1, p.Accent.Alpha(0.35)).MinHeight(130)
	b.Children(func() {
		u.icon(c, a, 88)
		ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
			ui.Text(c, "In evidenza").FontSize(11).TextColor(p.MutedText)
			kirigo.Heading(c, pc, a.Name, 1)
			ui.Text(c, a.Summary).TextColor(p.ViewText).MaxLines(2)
		})
		ui.Row(c).Gap(5).AlignSelf(ui.End).Children(func() {
			for i := range n {
				dot := ui.ButtonBase(c.Key(i)).Size(8, 8).Radius(4).Label("App in evidenza").Cursor(ui.CursorPointer)
				if i == u.home.featured%n {
					dot.Background(p.Accent)
				} else {
					dot.Background(p.Text.Alpha(0.25))
				}
				if dot.Clicked() {
					u.home.featured, u.home.turned = i, now
				}
			}
		})
	})
	if b.Clicked() {
		u.App.Pages.PushAfter(from, u.detailsPage(a))
	}
}

func (u *UI) categoriesPage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "categories",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			p := pc.Palette
			for _, cat := range catalog.Categories {
				r := ui.Row(c.Key(cat.Key)).Gap(12).Padding(10, 12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(p.Window.Mix(p.View, 0.5)).Border(1, p.Separator)
				r.Children(func() {
					if svg := kirigo.Icon(cat.Icon, 32); svg != nil {
						ui.Icon(c, svg).Size(32, 32).TextColor(p.Accent)
					}
					ui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
						ui.Text(c, cat.Label).Bold().TextColor(p.ViewText)
						ui.Text(c, cat.Desc).FontSize(12).TextColor(p.MutedText)
					})
					if svg := kirigo.Icon("go-next", 16); svg != nil {
						ui.Icon(c, svg).Size(16, 16).TextColor(p.MutedText)
					}
				})
				if r.Hovered() {
					r.Border(1, p.Accent.Alpha(0.6))
				}
				if r.Clicked() {
					u.App.Pages.PushAfter(page, u.categoryPage(cat))
				}
			}
		}}
	return page
}

// categoryPage is a category's apps, beside the categories.
func (u *UI) categoryPage(cat catalog.Category) *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Title: cat.Label, Key: "category-" + cat.Key,
		Actions: []kirigo.Action{{Text: "Chiudi", Icon: "window-close", Do: func() { u.App.Pages.PopTo(0) }}},
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			l := u.Svc.List("category:" + cat.Key)
			if placeholderList(c, pc, l, "Nessuna app in questa categoria") {
				return
			}
			for _, pkg := range l.Packages {
				u.row(c, pc, page, pkg, rowOptions{})
			}
		}}
	return page
}

func (u *UI) searchPage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "search",
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			u.chips(c, &u.results)
			q := u.query
			if len(q) < 2 {
				kirigo.PlaceholderMessage(c, pc, "search", "Cerca un'applicazione",
					"Inizia a digitare da qualunque pagina: la ricerca parte subito.")
				return
			}
			// the installed ones first, then the catalogs' (Flathub, Homebrew, Cargo)
			var found []model.Package
			seen := map[string]bool{}
			for _, p := range u.Svc.Installed() {
				if p.Matches(q) {
					found, seen[p.Key()] = append(found, p), true
				}
			}
			l := u.Svc.List("search:" + q)
			for _, p := range l.Packages {
				if !seen[p.Key()] && !(p.Installed && seen[installedKey(p)]) {
					found = append(found, p)
				}
			}
			found = u.results.filtered(found, false)
			if len(found) == 0 {
				placeholderList(c, pc, l, "Nessun risultato per «"+q+"»")
				return
			}
			for _, p := range found {
				u.row(c, pc, page, p, rowOptions{})
			}
			if l.Loading {
				placeholderList(c, pc, l, "")
			}
		}}
	return page
}

// installedKey is the key of the installed package of p.
func installedKey(p model.Package) string {
	return model.Package{Kind: p.Kind, ID: p.ID, Scope: p.Scope}.Key()
}

func (u *UI) installedPage() *kirigo.Page {
	var page *kirigo.Page
	page = &kirigo.Page{Key: "installed",
		Actions: []kirigo.Action{{Text: "Leggi di nuovo", Icon: "view-refresh", Do: u.Svc.Refresh}},
		Content: func(c *ui.Context, pc *kirigo.PageContext) {
			ui.TextInput(c, &u.installed.text).Placeholder("Filtra gli installati…").Label("Filtra gli installati")
			u.chips(c, &u.installed)
			if u.Svc.Scanning() && len(u.Svc.Installed()) == 0 {
				placeholderList(c, pc, serviceLoading(), "")
				return
			}
			for kind, err := range u.Svc.Errors() {
				kirigo.InlineMessage(c.Key(kind), pc, kirigo.Warning, kind.Label()+": "+err.Error())
			}
			list := u.installed.filtered(u.Svc.Installed(), true)
			if len(list) == 0 {
				kirigo.PlaceholderMessage(c, pc, "drive-harddisk", "Nessun pacchetto", "")
			}
			for _, p := range list {
				u.row(c, pc, page, p, rowOptions{})
			}
		}}
	return page
}
