package service

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
)

// ExportFormat is v1's (bauh/view/core/portable.py): a file of either reads
// in the other. v2 adds the lists of the other kinds, which v1 ignores.
const ExportFormat = "bauh-apps"

// Export is the list of the apps installed, in a JSON file.
type Export struct {
	Format   string           `json:"format"`
	Version  int              `json:"version"`
	Exported string           `json:"exported"`
	Flatpak  []ExportFlatpak  `json:"flatpak"`
	AppImage []map[string]any `json:"appimage"`
	Brew     []string         `json:"brew,omitempty"`
	Cargo    []string         `json:"cargo,omitempty"`
	OSTree   []string         `json:"rpm-ostree,omitempty"`
	ScramJet []string         `json:"scramjet,omitempty"`
}

// ExportFlatpak is a Flatpak of the list, as v1 writes it.
type ExportFlatpak struct {
	ID           string `json:"id"`
	Name         string `json:"name,omitempty"`
	Origin       string `json:"origin,omitempty"`
	Installation string `json:"installation,omitempty"`
}

// ExportData is the list of what is installed from a repository: what is
// installed from a file has nowhere to come from again.
func (s *Service) ExportData() Export {
	e := Export{Format: ExportFormat, Version: 1, Exported: time.Now().Format("2006-01-02T15:04:05"),
		Flatpak: []ExportFlatpak{}, AppImage: []map[string]any{}}
	for _, p := range s.Installed() {
		if p.Local {
			continue
		}
		switch p.Kind {
		case model.Flatpak:
			e.Flatpak = append(e.Flatpak, ExportFlatpak{ID: p.ID, Name: p.Name, Origin: p.Remote, Installation: string(p.Scope)})
		case model.Brew:
			e.Brew = append(e.Brew, p.ID)
		case model.Cargo:
			e.Cargo = append(e.Cargo, p.ID)
		case model.OSTree:
			e.OSTree = append(e.OSTree, p.ID)
		case model.ScramJet:
			e.ScramJet = append(e.ScramJet, p.ID)
		}
	}
	return e
}

// WriteExport writes the list to a file.
func (s *Service) WriteExport(path string) (Export, error) {
	e := s.ExportData()
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return e, err
	}
	return e, os.WriteFile(path, data, 0o644)
}

// ErrNotExport is a file that is not a list of apps.
var ErrNotExport = errors.New("il file non è un elenco di app esportato da StratoTanker o da bauh")

// ReadExport reads a list of apps (v1's or v2's).
func ReadExport(data []byte) (Export, error) {
	var e Export
	if json.Unmarshal(data, &e) != nil || e.Format != ExportFormat {
		return Export{}, ErrNotExport
	}
	var fl []ExportFlatpak
	for _, f := range e.Flatpak {
		if f.ID != "" {
			fl = append(fl, f)
		}
	}
	e.Flatpak = fl
	return e, nil
}

// Missing is what the list has and this computer has not (of the enabled
// kinds), as packages to install.
func (s *Service) Missing(e Export) []model.Package {
	var out []model.Package
	add := func(p model.Package) {
		if !s.enabled(p.Kind) {
			return
		}
		if _, ok := s.Lookup(p); !ok {
			out = append(out, p)
		}
	}
	for _, f := range e.Flatpak {
		remote := f.Origin
		if remote == "" || strings.HasSuffix(remote, "-origin") {
			remote = "flathub"
		}
		scope := model.Scope(f.Installation)
		if scope != model.System {
			scope = model.User
		}
		add(model.Package{Kind: model.Flatpak, ID: f.ID, Name: firstNonEmpty(f.Name, f.ID), Remote: remote, Scope: scope,
			IconURL: "https://dl.flathub.org/repo/appstream/x86_64/icons/128x128/" + f.ID + ".png"})
	}
	for _, l := range []struct {
		kind   model.Kind
		remote string
		names  []string
	}{{model.Brew, "homebrew/core", e.Brew}, {model.Cargo, "crates.io", e.Cargo}, {model.OSTree, "fedora", e.OSTree},
		{model.ScramJet, "scramjet", e.ScramJet}} {
		for _, n := range l.names {
			add(model.Package{Kind: l.kind, ID: n, Name: n, Remote: l.remote, IconName: l.kind.Icon()})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ImportPlan installs packages of a list, one after the other, each in
// its own installation: one plan, for one yes.
func (s *Service) ImportPlan(pkgs []model.Package) provider.Plan {
	all := provider.Plan{Package: model.Package{Kind: model.Flatpak, ID: "import", Name: "i pacchetti importati"},
		Operation: provider.Install, Real: true, Title: "Installa i pacchetti importati"}
	notes := map[string]bool{}
	for _, p := range pkgs {
		plan, err := s.Plan(p, p.Scope, provider.Install)
		if err != nil {
			continue
		}
		if !plan.Real {
			all.Real = false // one step that pretends makes it all pretend: the user sees it in the plan
		}
		all.Steps = append(all.Steps, plan.Steps...)
		for _, n := range plan.Notes {
			if !notes[n] {
				notes[n], all.Notes = true, append(all.Notes, n)
			}
		}
	}
	return all
}
