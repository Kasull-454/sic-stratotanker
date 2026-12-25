// Package glaze is the part of glazepkg StratoTanker needs: the Flatpak,
// Homebrew and Cargo managers, with what they share.
//
// Copied from glazepkg by neur0map (https://github.com/neur0map/glazepkg,
// internal/manager and internal/model at commit 63acf3a6, GPL-3.0), and
// changed for StratoTanker:
//
//   - Flatpak knows the installation (user or system) of each app, checks
//     the updates of each, and its commands name it: glazepkg's uninstall
//     and update without --user / --system fail ("No installed refs found")
//     for an app of the other installation;
//   - Homebrew has the formulae only (the casks are for macOS) and no sizes;
//   - only the interfaces StratoTanker uses are here.
//
// Like glazepkg, the managers return commands (*exec.Cmd) and never run a
// shell; they read the tools' output, in JSON where the tool has it.
package glaze

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Source is the manager of a package.
type Source string

const (
	SourceFlatpak Source = "flatpak"
	SourceBrew    Source = "brew"
	SourceCargo   Source = "cargo"
)

// Package is a package a manager found, installed or in a search.
type Package struct {
	Name        string
	Version     string
	Source      Source
	Description string
	Size        string
	SizeBytes   int64
	// ID is what the manager installs by where it differs from Name: a
	// Flatpak's app id (its name is the display name).
	ID string
	// Scope is a Flatpak's installation: "user" or "system".
	Scope string
	// Repository is a Flatpak's remote ("flathub").
	Repository  string
	InstalledAt time.Time
}

// Key is the package across managers and installations.
func (p Package) Key() string {
	k := string(p.Source) + ":" + p.InstallName()
	if p.Scope != "" {
		k += "@" + p.Scope
	}
	return k
}

// InstallName is what the manager knows the package by.
func (p Package) InstallName() string {
	if p.ID != "" {
		return p.ID
	}
	return p.Name
}

// Manager finds what a package manager installed.
type Manager interface {
	Name() Source
	Available() bool
	Scan() ([]Package, error)
}

// UpdateChecker finds the updates: the key of each package (Package.Key)
// and its new version.
type UpdateChecker interface {
	CheckUpdates(pkgs []Package) map[string]string
}

// Searcher searches the packages the manager can install.
type Searcher interface {
	Search(query string) ([]Package, error)
}

// commandExists checks if a binary is in PATH.
func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// parseField splits "Key: value".
func parseField(line string) (key, val string, ok bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:]), true
}

// FormatBytes is a size for people: "1.5 MiB".
func FormatBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(b)/float64(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(b)/float64(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KiB", float64(b)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// ParseFlatpakSize reads a size of flatpak's columns, in any locale:
// "494,2 MB" (with a no-break space), "1.2 GB".
func ParseFlatpakSize(s string) int64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, " ", " "))
	parts := strings.Fields(s)
	if len(parts) != 2 {
		return 0
	}
	val, err := strconv.ParseFloat(strings.ReplaceAll(parts[0], ",", "."), 64)
	if err != nil {
		return 0
	}
	mult := map[string]float64{
		"byte": 1, "bytes": 1, "b": 1,
		"kb": 1e3, "mb": 1e6, "gb": 1e9, "tb": 1e12, "pb": 1e15,
		"kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40,
	}[strings.ToLower(parts[1])]
	if mult == 0 {
		return 0
	}
	return int64(val * mult)
}
