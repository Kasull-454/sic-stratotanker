package glaze

import (
	"bufio"
	"os/exec"
	"strings"
	"time"
)

// Cargo is glazepkg's Cargo manager: the programs `cargo install` built.
type Cargo struct{}

func (c *Cargo) Name() Source { return SourceCargo }

func (c *Cargo) Available() bool { return commandExists("cargo") }

func (c *Cargo) Scan() ([]Package, error) {
	out, err := exec.Command("cargo", "install", "--list").Output()
	if err != nil {
		return nil, err
	}
	return ParseCargoList(string(out)), nil
}

// ParseCargoList reads `cargo install --list`:
//
//	package-name v1.2.3:
//	    binary1
//	other v0.1.0 (path):
func ParseCargoList(out string) []Package {
	var pkgs []Package
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, " ") || line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		version := strings.TrimSuffix(strings.TrimPrefix(parts[1], "v"), ":")
		pkgs = append(pkgs, Package{Name: parts[0], Version: version, Source: SourceCargo,
			Repository: "crates.io", InstalledAt: time.Now()})
	}
	return pkgs
}

// Search: `cargo search` prints 'name = "version"    # description'.
func (c *Cargo) Search(query string) ([]Package, error) {
	out, err := exec.Command("cargo", "search", query).Output()
	if err != nil || len(out) == 0 {
		return nil, nil
	}
	return ParseCargoSearch(string(out)), nil
}

// ParseCargoSearch reads `cargo search`.
func ParseCargoSearch(out string) []Package {
	var pkgs []Package
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "...") {
			continue
		}
		eqIdx := strings.Index(line, " = ")
		if eqIdx < 0 {
			continue
		}
		name := strings.TrimSpace(line[:eqIdx])
		rest := line[eqIdx+3:]
		version := ""
		if q1 := strings.Index(rest, "\""); q1 >= 0 {
			if q2 := strings.Index(rest[q1+1:], "\""); q2 >= 0 {
				version = rest[q1+1 : q1+1+q2]
			}
		}
		desc := ""
		if hashIdx := strings.Index(rest, "# "); hashIdx >= 0 {
			desc = strings.TrimSpace(rest[hashIdx+2:])
		}
		pkgs = append(pkgs, Package{Name: name, Version: version, Source: SourceCargo, Description: desc, Repository: "crates.io"})
	}
	return pkgs
}

func (c *Cargo) InstallArgs(name string) []string {
	return []string{"cargo", "install", "--locked", name}
}
func (c *Cargo) UpgradeArgs(name string) []string {
	return []string{"cargo", "install", "--locked", name}
}
func (c *Cargo) RemoveArgs(name string) []string { return []string{"cargo", "uninstall", name} }
