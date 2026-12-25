package provider

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

var krita = model.Package{Kind: model.Flatpak, ID: "org.kde.krita", Name: "Krita", Remote: "flathub"}

func TestFlatpakNamesTheScopeAndRuns(t *testing.T) {
	for _, op := range []Operation{Install, Remove, Update} {
		for _, scope := range []model.Scope{model.User, model.System} {
			p, err := Flatpak{}.Plan(krita, scope, op)
			if err != nil {
				t.Fatal(err)
			}
			if cmd := p.Steps[0].Command(); !strings.Contains(cmd, "--"+string(scope)+" ") {
				t.Errorf("%s %s: %q has no --%s", op, scope, cmd, scope)
			}
			if !p.Real {
				t.Errorf("%s: a Flatpak plan runs for real", op)
			}
		}
	}
	if _, err := (Flatpak{}).Plan(krita, "", Remove); err == nil {
		t.Error("a Flatpak plan without an installation must fail")
	}
}

func TestInstalledFlatpakKeepsItsInstallation(t *testing.T) {
	installed := krita
	installed.Installed, installed.Scope = true, model.System
	p, _ := Flatpak{}.Plan(installed, model.User, Remove)
	if got := p.Steps[0].Command(); got != "flatpak uninstall --system --noninteractive -y org.kde.krita" {
		t.Errorf("got %q", got)
	}
}

func TestRealButUjust(t *testing.T) {
	for _, b := range []Backend{OSTree{}, Brew{}, Cargo{}, KDE{}, ScramJet{}} {
		p, err := b.Plan(model.Package{Kind: b.Kind(), ID: "x", Name: "x"}, "", Update)
		if err != nil || !p.Real {
			t.Errorf("%s update: real %v, err %v", b.Kind(), p.Real, err)
		}
	}
	if p, _ := (AppImage{}).Plan(model.Package{Kind: model.AppImage, ID: "x"}, "", Install); p.Real {
		t.Error("AppImage has no installer yet: it must pretend")
	}
	if p, _ := (KDE{}).Plan(model.Package{Kind: model.KDE, ID: "x"}, "", Remove); p.Real {
		t.Error("KDE Store removal is not written yet: it must pretend")
	}
	if ImagePlan("Aurora DX", "45").Real {
		t.Error("ujust update must not run yet")
	}
	if p := ScramJetAction("box-upgrade", ""); !p.Real || !strings.HasSuffix(p.Steps[0].Command(), " box upgrade") {
		t.Errorf("box upgrade: %+v", p)
	}
}

func TestLocalPlans(t *testing.T) {
	cases := map[string]string{
		"/tmp/InkyCap-26.12.4.flatpak": "flatpak install --user --noninteractive -y --bundle /tmp/InkyCap-26.12.4.flatpak",
		"/tmp/app.flatpakref":          "flatpak install --user --noninteractive -y --from /tmp/app.flatpakref",
		"/tmp/fedora.flatpakrepo":      "flatpak remote-add --user --if-not-exists fedora /tmp/fedora.flatpakrepo",
		"/tmp/x.rpm":                   "rpm-ostree install /tmp/x.rpm",
		"/tmp/glance.sjpkg":            "install /tmp/glance.sjpkg",
	}
	for path, want := range cases {
		p, err := LocalPlan(path, model.User)
		if err != nil || !strings.HasSuffix(p.Steps[0].Command(), want) {
			t.Errorf("%s: %q, err %v", path, p.Steps[0].Command(), err)
		}
	}
	if _, err := LocalPlan("/tmp/x.deb", model.User); err == nil {
		t.Error("a .deb is not supported")
	}
}

func TestDryRunnerChangesNothing(t *testing.T) {
	p, _ := Brew{}.Plan(model.Package{Kind: model.Brew, ID: "htop", Name: "htop"}, "", Install)
	var lines []string
	if err := Execute(context.Background(), DryRunner{Delay: time.Millisecond}, p, func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || lines[0] != "$ brew install --formula htop" {
		t.Errorf("output %q", lines)
	}
}

func TestExecRunnerStreamsLines(t *testing.T) {
	var lines []string
	err := ExecRunner{}.Run(context.Background(), Step{Args: []string{"printf", "a\\nb\\n"}}, func(l string) { lines = append(lines, l) })
	if err != nil || strings.Join(lines, ",") != "a,b" {
		t.Errorf("lines %q, err %v", lines, err)
	}
}
