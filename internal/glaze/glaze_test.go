package glaze

import (
	"strings"
	"testing"
)

func TestFlatpakListKeepsTheInstallation(t *testing.T) {
	out := "ai.loomfy.Loomfy\tLoomfy\t2.0.4\t494,2 MB\tuser\tflathub\n" +
		"org.kde.kdenlive\tKdenlive\t\t1,1 GB\tsystem\tflathub\n"
	pkgs := ParseFlatpakList(out)
	if len(pkgs) != 2 {
		t.Fatalf("got %d packages", len(pkgs))
	}
	if p := pkgs[0]; p.ID != "ai.loomfy.Loomfy" || p.Name != "Loomfy" || p.Scope != "user" || p.SizeBytes != 494200000 {
		t.Errorf("first %+v", p)
	}
	if p := pkgs[1]; p.Version != "" || p.Scope != "system" || p.Key() != "flatpak:org.kde.kdenlive@system" {
		t.Errorf("second %+v (key %s)", p, p.Key())
	}
}

func TestFlatpakCommandsNameTheScope(t *testing.T) {
	f := &Flatpak{}
	for _, args := range [][]string{f.InstallArgs("flathub", "org.kde.krita", "system"),
		f.RemoveArgs("org.kde.krita", "system"), f.UpgradeArgs("org.kde.krita", "system")} {
		if !strings.Contains(strings.Join(args, " "), " --system ") {
			t.Errorf("%q has no --system", args)
		}
	}
}

func TestBrew(t *testing.T) {
	pkgs, err := ParseBrewInfo([]byte(`{"formulae":[
		{"name":"htop","desc":"Process viewer","installed":[{"version":"3.4.1","installed_on_request":true}]},
		{"name":"ncurses","desc":"lib","installed":[{"version":"6.5","installed_on_request":false}]}]}`))
	if err != nil || len(pkgs) != 1 || pkgs[0].Name != "htop" || pkgs[0].Version != "3.4.1" {
		t.Errorf("pkgs %+v, err %v", pkgs, err)
	}
	up := ParseBrewOutdated([]byte(`{"formulae":[{"name":"htop","current_version":"3.4.2"}],"casks":[]}`))
	if up["brew:htop"] != "3.4.2" {
		t.Errorf("updates %v", up)
	}
}

func TestCargo(t *testing.T) {
	pkgs := ParseCargoList("ripgrep v14.1.1:\n    rg\nblue-build v0.9.42 (/src):\n    bluebuild\n")
	if len(pkgs) != 2 || pkgs[0].Name != "ripgrep" || pkgs[0].Version != "14.1.1" || pkgs[1].Version != "0.9.42" {
		t.Errorf("pkgs %+v", pkgs)
	}
	found := ParseCargoSearch(`ripgrep = "15.1.0"    # ripgrep is a line-oriented search tool` + "\n... and 10 crates more\n")
	if len(found) != 1 || found[0].Version != "15.1.0" || !strings.HasPrefix(found[0].Description, "ripgrep is") {
		t.Errorf("found %+v", found)
	}
}
