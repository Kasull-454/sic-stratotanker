// Package sources reads the computer: what is installed, of each kind, and
// its updates. Flatpak, Homebrew and Cargo through glaze (glazepkg's
// managers); rpm-ostree, the KDE Store (plasmoid-updater) and the system
// image as StratoTanker v1 reads them.
package sources

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/Kasull-454/stratotanker-v2/internal/glaze"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// FlathubIcon is Flathub's icon of an app.
const FlathubIcon = "https://dl.flathub.org/repo/appstream/x86_64/icons/128x128/%s.png"

var (
	flatpak glaze.Flatpak
	brew    glaze.Brew
	cargo   glaze.Cargo
)

// Installed reads what is installed of the enabled kinds, each kind on a
// goroutine of its own; a kind that fails gives its error and no packages.
func Installed(enabled func(model.Kind) bool) ([]model.Package, map[model.Kind]error) {
	readers := map[model.Kind]func() ([]model.Package, error){
		model.Flatpak:  installedFlatpaks,
		model.Brew:     func() ([]model.Package, error) { return fromGlaze(&brew, model.Brew) },
		model.Cargo:    func() ([]model.Package, error) { return fromGlaze(&cargo, model.Cargo) },
		model.OSTree:   layeredPackages,
		model.KDE:      kdeComponents,
		model.ScramJet: scramjetPackages,
	}
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		out  []model.Package
		errs = map[model.Kind]error{}
	)
	for kind, read := range readers {
		if !enabled(kind) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			pkgs, err := read()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs[kind] = err
				return
			}
			out = append(out, pkgs...)
		}()
	}
	wg.Wait()
	return out, errs
}

func fromGlaze(m glaze.Manager, kind model.Kind) ([]model.Package, error) {
	if !m.Available() {
		return nil, nil
	}
	pkgs, err := m.Scan()
	if err != nil {
		return nil, err
	}
	out := make([]model.Package, 0, len(pkgs))
	for _, p := range pkgs {
		out = append(out, model.Package{Kind: kind, ID: p.InstallName(), Name: p.Name, Summary: p.Description,
			Version: p.Version, Remote: p.Repository, Scope: model.Scope(p.Scope), Size: p.Size, Installed: true,
			IconName: kind.Icon()})
	}
	return out, nil
}

func installedFlatpaks() ([]model.Package, error) {
	pkgs, err := fromGlaze(&flatpak, model.Flatpak)
	for i := range pkgs {
		p := &pkgs[i]
		// a bundle installed from a file has its own remote, "<name>-origin"
		p.Local = strings.HasSuffix(p.Remote, "-origin")
		p.IconURL = exportedIcon(p.ID, p.Scope)
		if p.IconURL == "" && p.Remote == "flathub" {
			p.IconURL = fmt.Sprintf(FlathubIcon, p.ID)
		}
	}
	return pkgs, err
}

// exportedIcon is the icon a Flatpak exported, as a file path ("" none).
func exportedIcon(id string, scope model.Scope) string {
	base := "/var/lib/flatpak/exports/share/icons/hicolor"
	if scope == model.User {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local/share/flatpak/exports/share/icons/hicolor")
	}
	for _, size := range []string{"128x128", "256x256", "64x64", "512x512", "scalable"} {
		for _, ext := range []string{".png", ".svg"} {
			path := filepath.Join(base, size, "apps", id+ext)
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	return ""
}

// ostreeStatus is what `rpm-ostree status --json` says of the deployments.
type ostreeStatus struct {
	Deployments []struct {
		Booted          bool     `json:"booted"`
		Staged          bool     `json:"staged"`
		Version         string   `json:"version"`
		RequestedPkgs   []string `json:"requested-packages"`
		RequestedLocals []string `json:"requested-local-packages"`
	} `json:"deployments"`
}

func readOSTree() (*ostreeStatus, error) {
	out, err := exec.Command("rpm-ostree", "status", "--json").Output()
	if err != nil {
		return nil, err
	}
	var st ostreeStatus
	return &st, json.Unmarshal(out, &st)
}

// layeredPackages are the RPM packages added to the booted image, with
// their versions; the local ones (from a file) as Local.
func layeredPackages() ([]model.Package, error) {
	if _, err := exec.LookPath("rpm-ostree"); err != nil {
		return nil, nil
	}
	st, err := readOSTree()
	if err != nil {
		return nil, err
	}
	var out []model.Package
	for _, d := range st.Deployments {
		if !d.Booted {
			continue
		}
		versions := rpmVersions(d.RequestedPkgs)
		for _, name := range d.RequestedPkgs {
			out = append(out, model.Package{Kind: model.OSTree, ID: name, Name: name, Remote: "fedora",
				Version: versions[name], Installed: true, IconName: model.OSTree.Icon(), Summary: "Pacchetto RPM aggiunto all'immagine"})
		}
		for _, nevra := range d.RequestedLocals {
			out = append(out, model.Package{Kind: model.OSTree, ID: nevra, Name: nevra, Installed: true, Local: true,
				IconName: model.OSTree.Icon(), Summary: "Pacchetto RPM da file locale"})
		}
	}
	return out, nil
}

// rpmVersions is the version-release of the installed RPM packages.
func rpmVersions(names []string) map[string]string {
	out := map[string]string{}
	if len(names) == 0 {
		return out
	}
	res, _ := exec.Command("rpm", append([]string{"-q", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n"}, names...)...).Output()
	for _, line := range strings.Split(string(res), "\n") {
		if name, version, ok := strings.Cut(line, "\t"); ok {
			out[name] = version
		}
	}
	return out
}

var (
	reANSI    = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	reColumns = regexp.MustCompile(`\s{2,}`)
)

// parseTable reads plasmoid-updater's tables: the rows under the NAME
// header, the columns apart by two spaces at least (as v1's
// bauh/gems/kde/updater.py).
func parseTable(out string, columns int) [][]string {
	var rows [][]string
	header := false
	for _, line := range strings.Split(reANSI.ReplaceAllString(out, ""), "\n") {
		if !header {
			header = strings.HasPrefix(strings.TrimSpace(line), "NAME")
			continue
		}
		values := reColumns.Split(strings.TrimSpace(line), -1)
		if len(values) == columns {
			rows = append(rows, values)
		}
	}
	return rows
}

func plasmoidUpdater() string {
	if path, err := exec.LookPath("plasmoid-updater"); err == nil {
		return path
	}
	home, _ := os.UserHomeDir()
	if path := filepath.Join(home, ".cargo/bin/plasmoid-updater"); fileExists(path) {
		return path
	}
	return ""
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// kdeComponents are the KDE Store components plasmoid-updater knows.
func kdeComponents() ([]model.Package, error) {
	tool := plasmoidUpdater()
	if tool == "" {
		return nil, nil
	}
	out, err := exec.Command(tool, "list-installed").Output()
	if err != nil {
		return nil, err
	}
	var pkgs []model.Package
	for _, row := range parseTable(string(out), 3) {
		pkgs = append(pkgs, model.Package{Kind: model.KDE, ID: row[0], Name: row[0], Version: row[1], Summary: row[2],
			Remote: "store.kde.org", Installed: true, IconName: model.KDE.Icon()})
	}
	return pkgs, nil
}
