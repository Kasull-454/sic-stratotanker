package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/settings"
)

// recorder runs nothing and records the commands.
type recorder struct{ ran []string }

func (r *recorder) Run(_ context.Context, s provider.Step, line func(string)) error {
	r.ran = append(r.ran, s.Command())
	return nil
}

func testService(t *testing.T) (*Service, *recorder) {
	t.Helper()
	s := New(Fake(), &settings.Store{Path: filepath.Join(t.TempDir(), "settings.json")})
	real := &recorder{}
	s.Runner, s.Dry = real, provider.DryRunner{Delay: time.Millisecond}
	return s, real
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("waiting for %s", what)
}

func refreshed(t *testing.T, s *Service) {
	t.Helper()
	s.Refresh()
	waitFor(t, "the updates", func() bool { return !s.Scanning() && !s.Checking() && len(s.Installed()) > 0 })
}

func TestInstalledUpdatesAndImage(t *testing.T) {
	s, _ := testService(t)
	refreshed(t, s)
	if n := len(s.Updates()); n != 3 {
		t.Errorf("updates %d, want 3", n)
	}
	if s.ImageUpdate() != "45.20261224" || s.System().Name != "Aurora DX" {
		t.Errorf("image %q, system %+v", s.ImageUpdate(), s.System())
	}
	if n := len(s.Local()); n != 2 {
		t.Errorf("local %d, want 2", n)
	}
}

func TestDisabledKindDisappears(t *testing.T) {
	s, _ := testService(t)
	refreshed(t, s)
	set := s.Settings()
	set.Disabled = map[model.Kind]bool{model.KDE: true}
	s.SetSettings(set)
	waitFor(t, "the new read", func() bool { return !s.Scanning() && !s.Checking() })
	for _, p := range s.Installed() {
		if p.Kind == model.KDE {
			t.Fatal("a disabled kind is still listed")
		}
	}
	if got := (&settings.Store{Path: s.Store.Path}).Load(); !got.Disabled[model.KDE] {
		t.Error("the settings were not saved")
	}
}

func TestUjustPretends(t *testing.T) {
	s, real := testService(t)
	refreshed(t, s)
	firefox, _ := s.Lookup(model.Package{Kind: model.Flatpak, ID: "org.mozilla.firefox"})
	plan, err := s.Plan(firefox, "", provider.Update)
	if err != nil {
		t.Fatal(err)
	}
	s.Start(plan)
	waitFor(t, "the update", func() bool { j := s.Job(JobKey(plan)); return j != nil && !j.Running })
	if len(real.ran) != 1 || real.ran[0] != "flatpak update --user --noninteractive -y org.mozilla.firefox" {
		t.Errorf("ran %q", real.ran)
	}

	plan = s.ImagePlan()
	s.Start(plan)
	waitFor(t, "the image update", func() bool { j := s.Job(JobKey(plan)); return j != nil && !j.Running })
	if len(real.ran) != 1 {
		t.Errorf("ujust ran for real: %q", real.ran)
	}
}

func TestNewFlatpakGoesWhereTheSettingsSay(t *testing.T) {
	s, _ := testService(t)
	set := s.Settings()
	set.FlatpakScope = model.System
	s.SetSettings(set)
	plan, _ := s.Plan(model.Package{Kind: model.Flatpak, ID: "org.kde.krita", Name: "Krita", Remote: "flathub"}, "", provider.Install)
	if plan.Scope != model.System {
		t.Errorf("scope %q", plan.Scope)
	}
}

func TestListsAreDecorated(t *testing.T) {
	s, _ := testService(t)
	refreshed(t, s)
	s.List("home:popular")
	waitFor(t, "the list", func() bool { return !s.List("home:popular").Loading })
	for _, p := range s.List("home:popular").Packages {
		if p.ID == "org.kde.kdenlive" && (!p.Installed || p.Scope != model.System) {
			t.Errorf("kdenlive %+v", p)
		}
	}
}

func TestSearchRemotes(t *testing.T) {
	s, _ := testService(t)
	refreshed(t, s)
	inky := s.Local()[0]
	s.SearchRemotes(inky)
	waitFor(t, "the search", func() bool { f := s.Found(inky); return f != nil && !f.Searching })
	if f := s.Found(inky); f.Remote != "" {
		t.Errorf("found %q, the fake remotes do not have it", f.Remote)
	}
}

func TestExportAndImport(t *testing.T) {
	s, _ := testService(t)
	refreshed(t, s)
	path := filepath.Join(t.TempDir(), "apps.json")
	e, err := s.WriteExport(path)
	if err != nil {
		t.Fatal(err)
	}
	// what was installed from a file (InkyCap, the local RPM) is not in the list
	if len(e.Flatpak) != 2 || len(e.Brew) != 1 || len(e.Cargo) != 1 || len(e.OSTree) != 1 {
		t.Errorf("export %+v", e)
	}
	data, _ := os.ReadFile(path)
	got, err := ReadExport(data)
	if err != nil || len(got.Flatpak) != 2 {
		t.Fatalf("read back %+v, %v", got, err)
	}
	if m := s.Missing(got); len(m) != 0 {
		t.Errorf("all is installed here, missing %+v", m)
	}

	// a v1 file: its Flatpaks (one of the system) and AppImages
	v1 := `{"format": "bauh-apps", "version": 1, "exported": "2026-12-01T10:00:00",
		"flatpak": [{"id": "org.kde.krita", "name": "Krita", "origin": "flathub", "installation": "system"},
		            {"id": "org.mozilla.firefox", "origin": "flathub", "installation": "user"}],
		"appimage": [{"name": "LocalSend", "repository": "localsend/localsend"}]}`
	got, err = ReadExport([]byte(v1))
	if err != nil {
		t.Fatal(err)
	}
	missing := s.Missing(got)
	if len(missing) != 1 || missing[0].ID != "org.kde.krita" || missing[0].Scope != model.System {
		t.Fatalf("missing %+v", missing)
	}
	plan := s.ImportPlan(missing)
	if !plan.Real || len(plan.Steps) != 1 || plan.Steps[0].Command() != "flatpak install --system --noninteractive -y flathub org.kde.krita" {
		t.Errorf("plan %+v", plan)
	}
	if _, err := ReadExport([]byte(`{"format": "other"}`)); err == nil {
		t.Error("a file of another format must be refused")
	}
}
