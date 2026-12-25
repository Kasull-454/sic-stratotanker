package glaze

import (
	"bufio"
	"os/exec"
	"strings"
	"time"
)

// Flatpak is glazepkg's Flatpak manager, with the installations (user and
// system) apart.
type Flatpak struct{}

func (f *Flatpak) Name() Source { return SourceFlatpak }

func (f *Flatpak) Available() bool { return commandExists("flatpak") }

// Scopes are flatpak's installations, as its flags name them.
var Scopes = []string{"user", "system"}

func (f *Flatpak) Scan() ([]Package, error) {
	out, err := exec.Command("flatpak", "list", "--app",
		"--columns=application,name,version,size,installation,origin").Output()
	if err != nil {
		return nil, err
	}
	return ParseFlatpakList(string(out)), nil
}

// ParseFlatpakList reads `flatpak list --app
// --columns=application,name,version,size,installation,origin`. The columns
// are tab-separated and the version may be empty, so the lines are split on
// tabs (as glazepkg does).
func ParseFlatpakList(out string) []Package {
	var pkgs []Package
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) < 1 || strings.TrimSpace(fields[0]) == "" {
			continue
		}
		get := func(i int) string {
			if i < len(fields) {
				return strings.TrimSpace(fields[i])
			}
			return ""
		}
		pkg := Package{ID: get(0), Name: get(1), Version: get(2), Scope: get(4), Repository: get(5),
			Source: SourceFlatpak, InstalledAt: time.Now()}
		if pkg.Name == "" {
			pkg.Name = pkg.ID
		}
		if b := ParseFlatpakSize(get(3)); b > 0 {
			pkg.SizeBytes, pkg.Size = b, FormatBytes(b)
		}
		pkgs = append(pkgs, pkg)
	}
	return pkgs
}

// CheckUpdates reads the updates of each installation: the keys are
// "flatpak:<app id>@<scope>".
func (f *Flatpak) CheckUpdates(pkgs []Package) map[string]string {
	updates := map[string]string{}
	for _, scope := range Scopes {
		out, err := exec.Command("flatpak", "remote-ls", "--updates", "--app", "--"+scope,
			"--columns=application,version").Output()
		if err != nil {
			continue
		}
		for id, version := range ParseFlatpakUpdates(string(out)) {
			updates[Package{Source: SourceFlatpak, ID: id, Scope: scope}.Key()] = version
		}
	}
	return updates
}

// ParseFlatpakUpdates reads `flatpak remote-ls --updates
// --columns=application,version`: app id → new version ("" when the remote
// gives none, an update all the same).
func ParseFlatpakUpdates(out string) map[string]string {
	updates := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		id := strings.TrimSpace(fields[0])
		if id == "" {
			continue
		}
		version := ""
		if len(fields) > 1 {
			version = strings.TrimSpace(fields[1])
		}
		updates[id] = version
	}
	return updates
}

// Describe reads the descriptions of `flatpak info`.
func (f *Flatpak) Describe(pkgs []Package) map[string]string {
	descs := make(map[string]string)
	for _, pkg := range pkgs {
		args := []string{"info", pkg.InstallName()}
		if pkg.Scope != "" {
			args = []string{"info", "--" + pkg.Scope, pkg.InstallName()}
		}
		out, err := exec.Command("flatpak", args...).Output()
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(string(out)))
		for scanner.Scan() {
			if key, val, ok := parseField(scanner.Text()); ok && key == "Description" {
				descs[pkg.Key()] = val
				break
			}
		}
	}
	return descs
}

// InstallArgs installs an app from a remote into an installation.
func (f *Flatpak) InstallArgs(remote, id, scope string) []string {
	return []string{"flatpak", "install", "--" + scope, "--noninteractive", "-y", remote, id}
}

// RemoveArgs removes an app from its installation.
func (f *Flatpak) RemoveArgs(id, scope string) []string {
	return []string{"flatpak", "uninstall", "--" + scope, "--noninteractive", "-y", id}
}

// UpgradeArgs updates an app of an installation.
func (f *Flatpak) UpgradeArgs(id, scope string) []string {
	return []string{"flatpak", "update", "--" + scope, "--noninteractive", "-y", id}
}

// Search searches the remotes: `flatpak search` is tab-separated, Name,
// Description, Application ID, Version, Branch, Remotes.
func (f *Flatpak) Search(query string) ([]Package, error) {
	out, err := exec.Command("flatpak", "search", "--columns=name,description,application,version,remotes", query).Output()
	if err != nil {
		return nil, nil
	}
	var pkgs []Package
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) < 3 {
			continue
		}
		p := Package{Name: strings.TrimSpace(fields[0]), Description: strings.TrimSpace(fields[1]),
			ID: strings.TrimSpace(fields[2]), Source: SourceFlatpak}
		if len(fields) > 3 {
			p.Version = strings.TrimSpace(fields[3])
		}
		if len(fields) > 4 {
			p.Repository = strings.TrimSpace(strings.Split(fields[4], ",")[0])
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}
