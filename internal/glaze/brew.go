package glaze

import (
	"bufio"
	"encoding/json"
	"os/exec"
	"strings"
	"time"
)

// Brew is glazepkg's Homebrew manager, with the formulae only: the casks
// are macOS applications.
type Brew struct{}

func (b *Brew) Name() Source { return SourceBrew }

func (b *Brew) Available() bool { return commandExists("brew") }

// brewInfo is `brew info --json=v2 --installed`.
type brewInfo struct {
	Formulae []brewFormula `json:"formulae"`
}

type brewFormula struct {
	Name      string        `json:"name"`
	Desc      string        `json:"desc"`
	Installed []brewInstall `json:"installed"`
}

type brewInstall struct {
	Version            string `json:"version"`
	InstalledOnRequest bool   `json:"installed_on_request"`
}

func (b *Brew) Scan() ([]Package, error) {
	out, err := exec.Command("brew", "info", "--json=v2", "--installed").Output()
	if err != nil {
		return nil, err
	}
	return ParseBrewInfo(out)
}

// ParseBrewInfo reads `brew info --json=v2 --installed`: the formulae
// installed on request, not the dependencies.
func ParseBrewInfo(out []byte) ([]Package, error) {
	var info brewInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, err
	}
	var pkgs []Package
	for _, f := range info.Formulae {
		if len(f.Installed) == 0 || !f.Installed[0].InstalledOnRequest {
			continue
		}
		pkgs = append(pkgs, Package{Name: f.Name, Version: f.Installed[0].Version, Description: f.Desc,
			Source: SourceBrew, Repository: "homebrew/core", InstalledAt: time.Now()})
	}
	return pkgs, nil
}

func (b *Brew) CheckUpdates(pkgs []Package) map[string]string {
	out, err := exec.Command("brew", "outdated", "--json=v2", "--formula").Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	return ParseBrewOutdated(out)
}

// ParseBrewOutdated reads `brew outdated --json=v2`.
func ParseBrewOutdated(out []byte) map[string]string {
	var outdated struct {
		Formulae []struct {
			Name           string `json:"name"`
			CurrentVersion string `json:"current_version"`
		} `json:"formulae"`
	}
	if json.Unmarshal(out, &outdated) != nil {
		return nil
	}
	updates := make(map[string]string)
	for _, f := range outdated.Formulae {
		updates[Package{Source: SourceBrew, Name: f.Name}.Key()] = f.CurrentVersion
	}
	return updates
}

// Search: `brew search --formulae` returns names, one per line.
func (b *Brew) Search(query string) ([]Package, error) {
	out, err := exec.Command("brew", "search", "--formulae", query).Output()
	if err != nil {
		return nil, err
	}
	var pkgs []Package
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		name := strings.TrimSpace(scanner.Text())
		if name == "" || strings.HasPrefix(name, "==>") {
			continue
		}
		pkgs = append(pkgs, Package{Name: name, Source: SourceBrew, Repository: "homebrew/core"})
	}
	return pkgs, nil
}

func (b *Brew) InstallArgs(name string) []string {
	return []string{"brew", "install", "--formula", name}
}
func (b *Brew) RemoveArgs(name string) []string {
	return []string{"brew", "uninstall", "--formula", name}
}
func (b *Brew) UpgradeArgs(name string) []string {
	return []string{"brew", "upgrade", "--formula", name}
}
