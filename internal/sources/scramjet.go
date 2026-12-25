package sources

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// scramjetData is ScramJet's data folder, as v1's gem reads it.
func scramjetData() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local/share")
	}
	return filepath.Join(base, "scramjet")
}

// ParseScramJetMeta reads a package's meta file: "key=value" lines, the
// "abi:" ones apart.
func ParseScramJetMeta(content string) map[string]string {
	meta := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(k, "abi:") {
			meta[k] = v
		}
	}
	return meta
}

// scramjetPackages are the packages ScramJet installed: its db folder,
// one folder with a meta file for each.
func scramjetPackages() ([]model.Package, error) {
	db := filepath.Join(scramjetData(), "db")
	entries, err := os.ReadDir(db)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []model.Package
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(db, e.Name(), "meta"))
		if err != nil {
			continue
		}
		meta := ParseScramJetMeta(string(data))
		where := "in ~/.local"
		if meta["mode"] == "system" {
			where = "come layer rpm-ostree"
		}
		summary := "Compilato dai sorgenti, " + where
		if v := meta["variant"]; v != "" && v != "default" {
			summary += " · variante " + v
		}
		out = append(out, model.Package{Kind: model.ScramJet, ID: e.Name(), Name: e.Name(), Version: meta["commit"],
			Summary: summary, Remote: "scramjet", Installed: true, IconName: model.ScramJet.Icon(),
			Local: strings.HasPrefix(meta["recipe"], "/") && !strings.HasPrefix(meta["recipe"], filepath.Join(scramjetData(), "recipes"))})
	}
	return out, nil
}

var reConfigVar = regexp.MustCompile(`^\s*([A-Z_][A-Z0-9_]*)=(["']?)(.*?)(["']?)\s*$`)

// ScramJetConfig is the simple VAR=value lines of ScramJet's config (a
// shell script): BOX_NAME, BOX_IMAGE, ABI_LEVEL, JOBS…
func ScramJetConfig() map[string]string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	data, _ := os.ReadFile(filepath.Join(base, "scramjet", "config"))
	return parseConfig(string(data))
}

func parseConfig(s string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		if m := reConfigVar.FindStringSubmatch(line); m != nil && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			out[m[1]] = m[3]
		}
	}
	return out
}

// ScramJetRecipes are the recipes of ScramJet's repositories, by name.
func ScramJetRecipes() []string {
	var names []string
	filepath.WalkDir(filepath.Join(scramjetData(), "recipes"), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.HasSuffix(path, ".sjpkg") || strings.HasSuffix(path, ".scram")) {
			names = append(names, strings.TrimSuffix(strings.TrimSuffix(d.Name(), ".sjpkg"), ".scram"))
		}
		return nil
	})
	sort.Strings(names)
	return names
}
