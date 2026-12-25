package service

import (
	"context"
	"strings"

	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/sources"
)

// Fake reads made-up data: for the tests and the snapshots.
func Fake() Reader {
	installed := []model.Package{
		{Kind: model.Flatpak, ID: "org.mozilla.firefox", Name: "Firefox", Summary: "Navigatore web", Remote: "flathub",
			Scope: model.User, Version: "145.0.2", Installed: true},
		{Kind: model.Flatpak, ID: "org.kde.kdenlive", Name: "Kdenlive", Summary: "Editor video", Remote: "flathub",
			Scope: model.System, Version: "25.12.0", Installed: true},
		{Kind: model.Flatpak, ID: "app.inkycap.InkyCap", Name: "InkyCap", Summary: "Note e scrittura", Remote: "inkycap-origin",
			Scope: model.User, Version: "26.12.2", Installed: true, Local: true},
		{Kind: model.Brew, ID: "htop", Name: "htop", Summary: "Process viewer", Remote: "homebrew/core", Version: "3.4.1", Installed: true},
		{Kind: model.Cargo, ID: "ripgrep", Name: "ripgrep", Remote: "crates.io", Version: "14.1.1", Installed: true},
		{Kind: model.OSTree, ID: "kvantum", Name: "kvantum", Remote: "fedora", Version: "1.1.6-2.fc45", Installed: true},
		{Kind: model.OSTree, ID: "XPPenLinux-4.0.15-1.el7.x86_64", Name: "XPPenLinux-4.0.15-1.el7.x86_64", Installed: true, Local: true},
		{Kind: model.KDE, ID: "BeautyBeam", Name: "BeautyBeam", Summary: "Icon Theme", Version: "v1.1", Installed: true},
	}
	catalogApps := []model.Package{
		{Kind: model.Flatpak, ID: "org.kde.krita", Name: "Krita", Summary: "Pittura digitale, libertà creativa", Developer: "Krita Foundation", Remote: "flathub", License: "GPL-3.0-only"},
		{Kind: model.Flatpak, ID: "org.gimp.GIMP", Name: "GIMP", Summary: "Crea immagini e modifica fotografie", Developer: "The GIMP team", Remote: "flathub"},
		{Kind: model.Flatpak, ID: "org.mozilla.firefox", Name: "Firefox", Summary: "Navigatore web", Developer: "Mozilla", Remote: "flathub"},
		{Kind: model.Flatpak, ID: "com.obsproject.Studio", Name: "OBS Studio", Summary: "Registrazione e dirette", Developer: "OBS Project", Remote: "flathub"},
		{Kind: model.Flatpak, ID: "org.kde.kdenlive", Name: "Kdenlive", Summary: "Editor video", Developer: "KDE", Remote: "flathub"},
	}
	return Reader{
		Installed: func(enabled func(model.Kind) bool) ([]model.Package, map[model.Kind]error) {
			var out []model.Package
			for _, p := range installed {
				if enabled(p.Kind) {
					out = append(out, p)
				}
			}
			return out, nil
		},
		Updates: func(func(model.Kind) bool) map[string]string {
			return map[string]string{"flatpak:org.mozilla.firefox@user": "146.0.1", "cargo:ripgrep": "15.1.0", "kde:BeautyBeam": "v1.11"}
		},
		System:     func() sources.System { return sources.System{Name: "Aurora DX", Booted: "45.20261217.2"} },
		CheckImage: func() string { return "45.20261224" },
		Remotes:    func(model.Scope) []string { return []string{"flathub", "inkycap-origin"} },
		HasApp:     func(_ model.Scope, remote, id string) bool { return remote == "flathub" && id != "app.inkycap.InkyCap" },
		Lists: func(_ context.Context, key string) ([]model.Package, error) {
			if q, ok := strings.CutPrefix(key, "search:"); ok {
				var out []model.Package
				for _, p := range catalogApps {
					if p.Matches(q) {
						out = append(out, p)
					}
				}
				return out, nil
			}
			return catalogApps, nil
		},
		Details: func(context.Context, string) (catalog.Details, error) {
			return catalog.Details{Description: "Una descrizione di prova."}, nil
		},
	}
}
