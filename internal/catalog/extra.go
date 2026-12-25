package catalog

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

//go:embed bundles.json
var bundlesJSON []byte

// Bundle is more programs installed at once (v1's data/bundles.yml).
type Bundle struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Kind is "set" (programs together), "workaround" (with the Flatpak
	// fixes) or "scramjet".
	Kind  string       `json:"kind"`
	Icon  string       `json:"icon"`
	Items []BundleItem `json:"items"`
	// Custom: added by the user, in the Pacchetti locali page.
	Custom bool `json:"custom,omitempty"`
}

// BundleItem is a program of a bundle.
type BundleItem struct {
	Gem  string `json:"gem,omitempty"` // "flatpak" when empty
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// Package is the item as a package of its kind.
func (i BundleItem) Package() model.Package {
	p := model.Package{Kind: model.Kind(i.Gem), ID: i.ID, Name: i.Name, Summary: i.Note}
	switch i.Gem {
	case "", "flatpak":
		p.Kind, p.Remote, p.IconURL = model.Flatpak, "flathub", fmt.Sprintf("https://dl.flathub.org/repo/appstream/x86_64/icons/128x128/%s.png", i.ID)
	default:
		p.IconName = p.Kind.Icon()
	}
	if p.Name == "" {
		p.Name = i.ID
	}
	return p
}

// Bundles are v1's bundles.
func Bundles() []Bundle {
	var out []Bundle
	json.Unmarshal(bundlesJSON, &out)
	return out
}

func getJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StratoTanker (https://github.com/Kasull-454/sic-stratotanker)") // crates.io asks for one
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// PopularCLI is the CLI category: the formulae most installed on request
// in the last 30 days and crates.io's most downloaded command line
// programs, alternated (as v1).
func PopularCLI(ctx context.Context, n int) ([]model.Package, error) {
	var brew struct {
		Items []struct {
			Formula string `json:"formula"`
			Count   string `json:"count"`
		} `json:"items"`
	}
	var crates struct {
		Crates []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			MaxVersion  string `json:"max_stable_version"`
		} `json:"crates"`
	}
	errBrew := getJSON(ctx, "https://formulae.brew.sh/api/analytics/install-on-request/30d.json", &brew)
	errCrates := getJSON(ctx, fmt.Sprintf("https://crates.io/api/v1/crates?category=command-line-utilities&sort=downloads&per_page=%d", n), &crates)
	if errBrew != nil && errCrates != nil {
		return nil, errBrew
	}
	var out []model.Package
	for i := 0; i < n && (i < len(brew.Items) || i < len(crates.Crates)); i++ {
		if i < len(brew.Items) {
			f := brew.Items[i]
			out = append(out, model.Package{Kind: model.Brew, ID: f.Formula, Name: f.Formula, Remote: "homebrew/core",
				Summary: f.Count + " installazioni in 30 giorni", IconName: model.Brew.Icon(), Categories: []string{CLI}})
		}
		if i < len(crates.Crates) {
			c := crates.Crates[i]
			out = append(out, model.Package{Kind: model.Cargo, ID: c.Name, Name: c.Name, Remote: "crates.io",
				Summary: c.Description, Version: c.MaxVersion, IconName: model.Cargo.Icon(), Categories: []string{CLI}})
		}
	}
	return out, nil
}
