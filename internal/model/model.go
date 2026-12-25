// Package model is what StratoTanker shows: packages of every kind, from
// the catalogs (Flathub, the searches) and from what is installed.
package model

import "strings"

// Kind is a way of installing software: a gestore, in StratoTanker v1.
type Kind string

const (
	Flatpak  Kind = "flatpak"
	AppImage Kind = "appimage"
	Cargo    Kind = "cargo"
	Brew     Kind = "brew"
	KDE      Kind = "kde"
	OSTree   Kind = "rpm-ostree" // RPM packages layered on the system image
	ScramJet Kind = "scramjet"
	Image    Kind = "ujust" // the system image itself
)

// Kinds are the kinds of the filters, in V1's order.
var Kinds = []Kind{AppImage, Cargo, Flatpak, Brew, KDE, OSTree, ScramJet}

// Label is the kind's name in the interface.
func (k Kind) Label() string {
	switch k {
	case Flatpak:
		return "Flatpak"
	case AppImage:
		return "AppImage"
	case OSTree:
		return "rpm-ostree"
	case Brew:
		return "Homebrew"
	case Cargo:
		return "Cargo"
	case KDE:
		return "KDE Store"
	case ScramJet:
		return "ScramJet"
	case Image:
		return "ujust update"
	}
	return string(k)
}

// Icon is the kind's icon, from the icon theme.
func (k Kind) Icon() string {
	switch k {
	case Flatpak:
		return "flatpak-discover"
	case AppImage:
		return "application-x-iso"
	case OSTree:
		return "package-x-generic"
	case Brew:
		return "utilities-terminal"
	case Cargo:
		return "text-x-rust"
	case KDE:
		return "plasma"
	case ScramJet:
		return "run-build"
	case Image:
		return "system-software-update"
	}
	return "package-x-generic"
}

// Scope is where a Flatpak goes: the user's installation or the system's.
// The other kinds leave it empty.
type Scope string

const (
	User   Scope = "user"
	System Scope = "system"
)

// Label is the scope's name in the interface.
func (s Scope) Label() string {
	switch s {
	case User:
		return "utente"
	case System:
		return "sistema"
	}
	return ""
}

// Package is a package of any kind, as a row shows it.
type Package struct {
	Kind Kind
	// ID is what the kind installs by: a Flatpak app id, a formula, a
	// crate, an RPM name, a KDE Store component's name.
	ID          string
	Name        string
	Summary     string
	Description string
	Developer   string
	License     string
	// IconURL is a picture to download (Flathub's); IconName an icon of the
	// theme, where there is no picture.
	IconURL  string
	IconName string
	// Remote is where it comes from: "flathub", "homebrew/core",
	// "crates.io", "fedora", or a Flatpak bundle's own origin.
	Remote  string
	Scope   Scope
	Version string // the version installed, or the catalog's
	// Latest is the new version an update check found ("" none).
	Latest    string
	Installed bool
	// Update: an update was found (Latest may be empty, as Flatpak's
	// remotes often give no version).
	Update     bool
	Size       string
	Categories []string
	// Local: installed from a file (a Flatpak bundle, an RPM, an
	// AppImage), not from a repository it updates from.
	Local bool
}

// Key is the package across kinds and installations.
func (p Package) Key() string {
	k := string(p.Kind) + ":" + p.ID
	if p.Scope != "" {
		k += "@" + string(p.Scope)
	}
	return k
}

// Same is whether q is the same software (whatever the installation).
func (p Package) Same(q Package) bool { return p.Kind == q.Kind && p.ID == q.ID }

// SearchText is the text a filter looks in.
func (p Package) SearchText() string {
	return strings.ToLower(strings.Join([]string{p.ID, p.Name, p.Summary, p.Developer, p.Remote}, " "))
}

// Matches is whether the text has every word of query.
func (p Package) Matches(query string) bool {
	text := p.SearchText()
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}
