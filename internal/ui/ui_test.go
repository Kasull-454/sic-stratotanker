package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/kirigo"

	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
	"github.com/Kasull-454/stratotanker-v2/internal/settings"
	"github.com/Kasull-454/stratotanker-v2/internal/sources"
)

// recorder runs nothing and records the commands that would run for real.
type recorder struct{ ran []string }

func (r *recorder) Run(_ context.Context, s provider.Step, line func(string)) error {
	r.ran = append(r.ran, s.Command())
	return nil
}

func testUI(t *testing.T) (*UI, *recorder) {
	t.Helper()
	return testUIWith(t, service.Fake())
}

// testUIWith is testUI over a reader of the test's.
func testUIWith(t *testing.T, read service.Reader) (*UI, *recorder) {
	t.Helper()
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME") // the window's buttons in Chiyuki's layout, whatever this desktop has
	svc := service.New(read, &settings.Store{Path: filepath.Join(t.TempDir(), "settings.json")})
	real := &recorder{}
	svc.Runner, svc.Dry = real, provider.DryRunner{Delay: time.Millisecond}
	u := New(svc, &catalog.Images{Dir: t.TempDir()})
	for range 400 { // the fake reads at once, on goroutines
		if !svc.Scanning() && !svc.Checking() && len(svc.Installed()) > 0 && !svc.List("home:trending").Loading {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	return u, real
}

func frames(tt *ui.Tester, n int) {
	for range n {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
}

func TestShell(t *testing.T) {
	u, _ := testUI(t)
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 3)
	if tt.HasText("Riduci la barra laterale") {
		t.Error("the collapse button is back at the bottom: the logo does it")
	}
	for _, want := range []string{"Aurora DX", "4 nuovi", "Aggiungi un pacchetto", "Home", "Bundle", "Pacchetti locali", "In evidenza", "Novità"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("Cerca") && func() bool { r, _ := tt.Find("Cerca"); return r.X < 250 }() {
		t.Error("Cerca is still in the sidebar")
	}
	r, ok := tt.Find("Campo di ricerca")
	if !ok || r.X+r.W/2 < 645 || r.X+r.W/2 > 655 || r.W < searchW-2 {
		t.Errorf("search field %+v: want it centered (650) and %d wide", r, searchW)
	}
	// the distro's logo collapses the sidebar; the field stays centered
	if err := tt.Click("Riduci o estendi la barra laterale"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if !u.App.Sidebar.Collapsed || !u.Svc.Settings().SidebarCollapsed {
		t.Error("the logo did not collapse the sidebar (or it was not saved)")
	}
	if r, _ := tt.Find("Campo di ricerca"); r.X+r.W/2 < 645 || r.X+r.W/2 > 655 {
		t.Errorf("collapsed: search at %.0f", r.X+r.W/2)
	}
}

func TestTypingOpensTheSearch(t *testing.T) {
	u, _ := testUI(t)
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	tt.Key(0, ui.KeyK)
	frames(tt, 2)
	if u.section != "search" || u.query != "k" {
		t.Fatalf("section %q, query %q", u.section, u.query)
	}
	if !tt.Focused("Cerca") {
		t.Error("the search field has not the focus")
	}
	tt.Type("rita")
	frames(tt, 6)
	if u.query != "krita" || !tt.HasText("Krita") {
		t.Errorf("query %q, texts %v", u.query, tt.Texts())
	}
}

func TestUpdatesHeaderButton(t *testing.T) {
	u, real := testUI(t)
	u.open("updates")
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	for _, want := range []string{"Aggiorna i selezionati (4)", "Immagine di sistema", "KDE Store", "Cargo", "Flatpak", "145.0.2 → 146.0.1"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("Cerca") {
		t.Error("the search field is still there")
	}
	if err := tt.Click("Seleziona Firefox"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if !tt.HasText("Aggiorna i selezionati (3)") {
		t.Fatalf("unchecking: %v", tt.Texts())
	}
	tt.Click("Seleziona Firefox")
	frames(tt, 2)
	if err := tt.Click("Aggiorna i selezionati (4)"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if len(real.ran) != 0 || !tt.HasText("Aggiorna i pacchetti selezionati?") {
		t.Fatalf("a Flatpak update ran without a yes: %q, %v", real.ran, tt.Texts())
	}
	if err := tt.Click("Aggiorna"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 20)
	if len(real.ran) != 3 || real.ran[1] != "flatpak update --user --noninteractive -y org.mozilla.firefox" {
		t.Errorf("ran %q", real.ran)
	}
	// the output of what ran for real is in its window, with a copy button
	if !u.outputOn || !tt.HasText("Copia") || !tt.HasText("$ flatpak update --user --noninteractive -y org.mozilla.firefox") {
		t.Errorf("no output window: %v", tt.Texts())
	}
	tt.Click("Chiudi")
	frames(tt, 2)
	if u.outputOn {
		t.Error("Chiudi did not close the output")
	}
}

func TestDetailsBesideAndUninstallAsks(t *testing.T) {
	u, real := testUI(t)
	u.open("installed")
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	if err := tt.Click("Kdenlive"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 3)
	if u.App.Pages.Depth() != 2 || !tt.HasText("$ flatpak uninstall --system --noninteractive -y org.kde.kdenlive") {
		t.Fatalf("details: depth %d, %v", u.App.Pages.Depth(), tt.Texts())
	}
	// beside the list: kiriGO's close, which leaves the list
	tt.Advance(time.Second) // past the details sliding in
	tt.Frame()
	if err := tt.Click("Chiudi vista laterale"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if u.App.Pages.Depth() != 1 {
		t.Fatalf("closing the details: depth %d", u.App.Pages.Depth())
	}
	// the details alone: their Disinstalla is the only one
	for _, p := range u.Svc.Installed() {
		if p.ID == "org.kde.kdenlive" {
			u.App.Pages.ReplaceAll(u.detailsPage(p))
		}
	}
	frames(tt, 2)
	if err := tt.Click("Disinstalla"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if len(real.ran) != 0 || !u.confirmOn || !tt.HasText("Rimuovi Kdenlive con Flatpak (sistema)?") {
		t.Fatalf("no confirmation: ran %q, %v", real.ran, tt.Texts())
	}
	tt.Click("Annulla")
	frames(tt, 2)
	if len(real.ran) != 0 || u.confirmOn {
		t.Error("Annulla ran it")
	}
}

func TestUjustPretendsWithoutAsking(t *testing.T) {
	u, real := testUI(t)
	plan := u.Svc.ImagePlan()
	u.ask(plan)
	for range 100 {
		if j := u.Svc.Job(service.JobKey(plan)); j != nil && !j.Running {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(real.ran) != 0 || u.confirmOn {
		t.Errorf("ujust: ran %q, asked %v", real.ran, u.confirmOn)
	}
}

func TestLocalFindsNoRemoteAndOffersOne(t *testing.T) {
	u, _ := testUI(t)
	u.open("local")
	tt := ui.NewTester(u.View, 1300, 900)
	frames(tt, 2)
	if !tt.HasText("InkyCap") || !tt.HasText("rpm-ostree") {
		t.Fatalf("local: %v", tt.Texts())
	}
	if err := tt.Click("Cerca nei repo"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 20)
	if !u.local.addingRepo || !tt.HasText("Aggiungi repo custom") {
		t.Errorf("no pop-up: %v", tt.Texts())
	}
}

// settingsView is a section of the settings, in a kiriGO window as the
// settings' own window shows it (kiriGO opens that one as a real window).
func settingsView(u *UI, title string) func(*ui.Context) {
	k := &kirigo.App{AppID: "stratotanker"}
	for _, s := range u.App.Settings.Sections {
		if s.Title == title {
			k.Pages.Push(&kirigo.Page{Key: title, Title: title, Content: s.Content, Bare: s.Bare})
		}
	}
	return k.View
}

// settingsSections are StratoTanker's own: kiriGO puts its Aspetto
// (secLook) after the first.
var settingsSections = []string{secGeneral, secKinds, secFlatpak, secAppImage, secScramJet, secTray, secAdvanced}

func TestSettingsAreKiriGOs(t *testing.T) {
	u, _ := testUI(t)
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	// kiriGO's entry at the bottom of the sidebar, no sections of their own
	texts := tt.Texts()
	if indexOf(texts, "Impostazioni & info") < 0 {
		t.Errorf("no Impostazioni & info: %v", texts)
	}
	for _, s := range texts {
		if s == "Impostazioni" || s == "Informazioni" {
			t.Errorf("a section %q in the sidebar: %v", s, texts)
		}
	}
	var titles []string
	for _, s := range u.App.Settings.Sections {
		titles = append(titles, s.Title)
	}
	if strings.Join(titles, ",") != strings.Join(settingsSections, ",") {
		t.Errorf("sections %v, want %v", titles, settingsSections)
	}
	// one Aspetto, kiriGO's, with StratoTanker's sidebar row after its own
	if u.App.Settings.NoAppearance || u.App.Settings.Appearance == nil {
		t.Error("not kiriGO's Aspetto, or no rows of StratoTanker's in it")
	}
	k := &kirigo.App{AppID: "stratotanker"}
	k.Pages.Push(&kirigo.Page{Key: secLook, Title: secLook, Content: func(c *ui.Context, pc *kirigo.PageContext) {
		kirigo.FormLayout(c, pc, func(f *kirigo.Form) { u.App.Settings.Appearance(c, pc, f) })
	}})
	lt := ui.NewTester(k.View, 900, 660)
	frames(lt, 2)
	if !lt.HasText("Ridotta alle icone") {
		t.Errorf("no sidebar row in Aspetto: %v", lt.Texts())
	}
	for _, title := range settingsSections { // every section builds (a panic would end the window)
		st := ui.NewTester(settingsView(u, title), 900, 660)
		frames(st, 2)
	}
	// a change is saved at once: no Cambia
	st := ui.NewTester(settingsView(u, secKinds), 900, 660)
	frames(st, 2)
	if err := st.Click("Gestisci KDE Store"); err != nil {
		t.Fatal(err)
	}
	frames(st, 10)
	if !u.Svc.Settings().Disabled["kde"] {
		t.Error("KDE Store was not turned off")
	}
	if st.HasText("Cambia") {
		t.Error("a Cambia button is still there")
	}
}

// TestSnapshots writes the window to $SNAP_OUT, as PNG.
func TestSnapshots(t *testing.T) {
	out := os.Getenv("SNAP_OUT")
	if out == "" {
		t.Skip("SNAP_OUT not set")
	}
	shots := []struct {
		name string
		w, h int
		set  func(u *UI)
	}{
		{"home", 1300, 820, func(u *UI) {}},
		{"collapsed", 1300, 820, func(u *UI) { u.App.Sidebar.Collapsed = true }},
		{"updates", 1300, 820, func(u *UI) { u.open("updates") }},
		{"installed", 1300, 820, func(u *UI) { u.open("installed") }},
		{"categories", 1300, 820, func(u *UI) { u.open("categories") }},
		{"local", 1300, 900, func(u *UI) { u.open("local") }},
		{"details", 1300, 820, func(u *UI) {
			u.open("installed")
			for _, p := range u.Svc.Installed() {
				if p.ID == "org.mozilla.firefox" {
					u.App.Pages.Push(u.detailsPage(p))
				}
			}
		}},
		{"home-details", 1180, 760, func(u *UI) { // the window as it opens: the list keeps its rows whole
			if l := u.Svc.List("home:trending"); len(l.Packages) > 0 {
				u.App.Pages.Push(u.detailsPage(l.Packages[0]))
			}
		}},
		{"narrow", 480, 820, func(u *UI) {}},
		{"output", 1300, 820, func(u *UI) {
			u.open("updates")
			for _, p := range u.Svc.Updates() {
				if p.ID == "org.mozilla.firefox" {
					plan, _ := u.Svc.Plan(p, "", provider.Update)
					u.start(plan)
					time.Sleep(50 * time.Millisecond)
				}
			}
		}},
	}
	for _, s := range shots {
		u, _ := testUI(t)
		s.set(u)
		tt := ui.NewTester(u.View, s.w, s.h)
		frames(tt, 3)
		f, err := os.Create(filepath.Join(out, strings.ReplaceAll(s.name, " ", "-")+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	// the screenshots under the installation, and their viewer
	for _, name := range []string{"details-screenshots", "gallery"} {
		u, _ := testUIWith(t, withScreenshots(t, 3))
		tt := openDetails(t, u)
		if name == "gallery" {
			tt.Click("Schermata 2 di 3")
		}
		for range 40 { // the images load
			tt.Frame()
			time.Sleep(5 * time.Millisecond)
		}
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	// the settings' sections, as their window shows them
	for _, title := range []string{secGeneral, secKinds, secScramJet, secAdvanced} {
		u, _ := testUI(t)
		if title == secAdvanced {
			u.loadImport([]byte(`{"format": "bauh-apps", "version": 1, "flatpak": [{"id": "org.kde.krita", "name": "Krita", "origin": "flathub"}], "brew": ["fastfetch"]}`), nil)
		}
		tt := ui.NewTester(settingsView(u, title), 900, 660)
		frames(tt, 3)
		f, err := os.Create(filepath.Join(out, "settings-"+strings.ToLower(title)+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
}

func TestImportInstallsTheMissing(t *testing.T) {
	u, real := testUI(t)
	u.loadImport([]byte(`{"format": "bauh-apps", "version": 1, "flatpak": [{"id": "org.kde.krita", "name": "Krita", "origin": "flathub"}],
		"appimage": [], "brew": ["fastfetch", "htop"]}`), nil)
	st := ui.NewTester(settingsView(u, secAdvanced), 900, 660)
	frames(st, 2)
	if !st.HasText("Da installare: 2 su 2") || !st.HasText("fastfetch") {
		t.Fatalf("import: %v", st.Texts())
	}
	if err := st.Click("Installa i selezionati (2)"); err != nil {
		t.Fatal(err)
	}
	// the question is in the main window (on a page with no Installa of its own)
	if !u.confirmOn {
		t.Fatal("no question")
	}
	u.open("categories")
	tt := ui.NewTester(u.View, 1300, 820)
	frames(tt, 2)
	if err := tt.Click("Installa"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 20)
	if all := strings.Join(real.ran, "\n"); len(real.ran) != 2 || !strings.Contains(all, "brew install --formula fastfetch") ||
		!strings.Contains(all, "flatpak install --user --noninteractive -y flathub org.kde.krita") {
		t.Errorf("ran %q", real.ran)
	}
}

func TestNoSuperfluousTitle(t *testing.T) {
	u, _ := testUI(t)
	u.open("updates")
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	n := 0
	for _, s := range tt.Texts() {
		if s == "Aggiornamenti" || s == "Aggiornamenti · 4" {
			n++
		}
	}
	if n > 2 { // the sidebar's entry, as text and as label
		t.Errorf("the section's name is in the header too: %v", tt.Texts())
	}
}

func TestDetailsFollowTheSettingsInstallation(t *testing.T) {
	u, _ := testUI(t)
	s := u.Svc.Settings()
	s.FlatpakScope = "system"
	u.Svc.SetSettings(s)
	krita := model.Package{Kind: model.Flatpak, ID: "org.kde.krita", Name: "Krita", Remote: "flathub"}
	u.App.Pages.ReplaceAll(u.detailsPage(krita))
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	if tt.HasText("Utente") || tt.HasText("Sistema") {
		t.Errorf("the details still choose the installation: %v", tt.Texts())
	}
	if !tt.HasText("$ flatpak install --system --noninteractive -y flathub " + krita.ID) {
		t.Errorf("the plan does not follow the settings: %v", tt.Texts())
	}
}

// indexOf is where the first text containing s is, -1 nowhere.
func indexOf(texts []string, s string) int {
	for i, t := range texts {
		if strings.Contains(t, s) {
			return i
		}
	}
	return -1
}

func TestImageIsTheFirstUpdate(t *testing.T) {
	u, _ := testUI(t)
	u.open("updates")
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	texts := tt.Texts()
	img := indexOf(texts, "Immagine di sistema")
	for _, other := range []string{"KDE Store", "Cargo", "Flatpak"} {
		if i := indexOf(texts, other); img < 0 || i < img {
			t.Errorf("%q (%d) before the image (%d): %v", other, i, img, texts)
		}
	}
	if !tt.HasText("45.20261217.2 → 45.20261224") {
		t.Errorf("no versions: %v", texts)
	}
	if plans := u.selectedUpdates(); len(plans) == 0 || plans[0].Package.Kind != model.Image {
		t.Errorf("the image is not the first selected: %+v", plans)
	}
}

func TestStagedImageWaitsForReboot(t *testing.T) {
	read := service.Fake()
	read.System = func() sources.System {
		return sources.System{Name: "Aurora DX", Booted: "45.20261217.2", Staged: "45.20261222.1"}
	}
	read.CheckImage = func() string { return "" } // rpm-ostree: "No updates available", the staged one is the latest
	read.Updates = func(func(model.Kind) bool) map[string]string { return nil }
	svc := service.New(read, &settings.Store{Path: filepath.Join(t.TempDir(), "settings.json")})
	u := New(svc, &catalog.Images{Dir: t.TempDir()})
	for range 400 {
		if !svc.Scanning() && !svc.Checking() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	u.open("updates")
	tt := ui.NewTester(u.View, 1300, 800)
	frames(tt, 2)
	if !tt.HasText("Pronta per il prossimo riavvio: 45.20261217.2 → 45.20261222.1") || tt.HasText("Tutto aggiornato") {
		t.Errorf("staged image: %v", tt.Texts())
	}
}

// withScreenshots is the fake reader with Flathub details that have n
// screenshots: PNG files of their own colors, so no network.
func withScreenshots(t *testing.T, n int) service.Reader {
	t.Helper()
	dir := t.TempDir()
	var shots []string
	for i := range n {
		img := image.NewRGBA(image.Rect(0, 0, 640, 360))
		draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{uint8(60 * i), 120, 200 - uint8(50*i), 255}}, image.Point{}, draw.Src)
		path := filepath.Join(dir, fmt.Sprintf("shot-%d.png", i))
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, img)
		f.Close()
		shots = append(shots, path)
	}
	read := service.Fake()
	read.Details = func(context.Context, string) (catalog.Details, error) {
		return catalog.Details{Description: "Una descrizione di prova.", Screenshots: shots}, nil
	}
	return read
}

// openDetails opens Krita's details, and waits for Flathub's (the fake's).
func openDetails(t *testing.T, u *UI) *ui.Tester {
	t.Helper()
	for _, p := range u.Svc.List("home:trending").Packages {
		if p.ID == "org.kde.krita" {
			u.App.Pages.Push(u.detailsPage(p))
		}
	}
	tt := ui.NewTester(u.View, 1300, 820)
	for range 100 {
		tt.Frame()
		if _, loading := u.Svc.Details("org.kde.krita"); !loading {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	frames(tt, 5)
	tt.Advance(time.Second) // past the details sliding in
	tt.Frame()
	return tt
}

func TestScreenshotsUnderTheInstallation(t *testing.T) {
	u, _ := testUIWith(t, withScreenshots(t, 3))
	tt := openDetails(t, u)
	texts := tt.Texts()
	inst, shots, desc := indexOf(texts, "Installazione"), indexOf(texts, "Schermate"), indexOf(texts, "Descrizione")
	if inst < 0 || shots < inst || desc < shots {
		t.Fatalf("Installazione %d, Schermate %d, Descrizione %d: %v", inst, shots, desc, texts)
	}
	if err := tt.Click("Schermata 2 di 3"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	if !u.gallery.on || u.gallery.at != 1 {
		t.Fatalf("viewer: %+v", u.gallery)
	}
	tt.Click("Schermata successiva")
	frames(tt, 2)
	if u.gallery.at != 2 {
		t.Errorf("next: at %d", u.gallery.at)
	}
	tt.Click("Schermata successiva") // from the last, the first
	frames(tt, 2)
	if u.gallery.at != 0 {
		t.Errorf("next from the last: at %d", u.gallery.at)
	}
	tt.Click("Chiudi")
	frames(tt, 2)
	if u.gallery.on {
		t.Error("Chiudi did not close the viewer")
	}
}

func TestNoScreenshotsNoHeading(t *testing.T) {
	u, _ := testUI(t)
	tt := openDetails(t, u)
	if tt.HasText("Schermate") || !tt.HasText("Una descrizione di prova.") {
		t.Errorf("details: %v", tt.Texts())
	}
}
