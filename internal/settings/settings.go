// Package settings is StratoTanker's settings, in a JSON file:
// ~/.config/stratotanker-v2/settings.json. The tabs of the settings page
// are v1's (Tipi, Generale, Interfaccia, Tray, Avanzato, AppImage,
// Flatpak).
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// Settings is the settings.
type Settings struct {
	// Disabled are the kinds turned off in the Tipi tab (all on by
	// default).
	Disabled map[model.Kind]bool `json:"disabled,omitempty"`
	// Generale
	CheckUpdates bool `json:"check_updates"`
	// Interfaccia
	SidebarCollapsed bool `json:"sidebar_collapsed"`
	// DetailsWidth is the width of the details beside a list, in grid
	// units, as the user dragged it (0: kiriGO's).
	DetailsWidth float32 `json:"details_width,omitempty"`
	// Tray
	TrayAutostart bool   `json:"tray_autostart"`
	Interval      string `json:"interval"`
	Notify        bool   `json:"notify"`
	// AppImage
	AppImageDir string `json:"appimage_dir"`
	// Flatpak: the installation of new apps, "user" or "system".
	FlatpakScope model.Scope `json:"flatpak_scope"`
	// Pacchetti locali: the ScramJet recipes and custom bundles added.
	Recipes []string `json:"recipes,omitempty"`
	Bundles []Bundle `json:"bundles,omitempty"`
}

// Bundle is a custom bundle: a name and the ids of its Flatpaks.
type Bundle struct {
	Name string   `json:"name"`
	IDs  []string `json:"ids"`
}

// Default is the settings of a first start.
func Default() Settings {
	home, _ := os.UserHomeDir()
	return Settings{CheckUpdates: true, Interval: "Ogni ora", Notify: true, FlatpakScope: model.User,
		AppImageDir: filepath.Join(home, "Applications")}
}

// Enabled is whether a kind is on.
func (s Settings) Enabled(k model.Kind) bool { return !s.Disabled[k] }

// Clone is s with maps and lists of its own: changing it leaves s as it is.
func (s Settings) Clone() Settings {
	if s.Disabled != nil {
		d := make(map[model.Kind]bool, len(s.Disabled))
		for k, v := range s.Disabled {
			d[k] = v
		}
		s.Disabled = d
	}
	s.Recipes = append([]string(nil), s.Recipes...)
	if s.Bundles != nil {
		b := make([]Bundle, len(s.Bundles))
		for i, x := range s.Bundles {
			b[i] = Bundle{Name: x.Name, IDs: append([]string(nil), x.IDs...)}
		}
		s.Bundles = b
	}
	return s
}

// Store keeps the settings in their file.
type Store struct {
	Path string // "" is the default file
	mu   sync.Mutex
}

// File is the settings file.
func (st *Store) File() string { return st.path() }

func (st *Store) path() string {
	if st.Path != "" {
		return st.Path
	}
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "stratotanker-v2", "settings.json")
}

// Load reads the settings: the default ones where the file is missing.
func (st *Store) Load() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := Default()
	if data, err := os.ReadFile(st.path()); err == nil {
		json.Unmarshal(data, &s)
	}
	if s.FlatpakScope != model.System {
		s.FlatpakScope = model.User
	}
	return s
}

// Save writes the settings.
func (st *Store) Save(s Settings) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path()), 0o755); err != nil {
		return err
	}
	tmp := st.path() + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, st.path())
}
