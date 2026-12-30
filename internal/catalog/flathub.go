// Package catalog is what StratoTanker shows besides what is installed:
// Flathub's collections, categories and search (its API v2, as
// StratoTanker v1's bauh/view/kirigami/catalog.py reads it), and the
// categories of the Categorie page.
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// API is Flathub's API v2.
const API = "https://flathub.org/api/v2"

// Collection is a list of the Home.
type Collection struct{ Key, Label string }

// HomeLists are the Home's lists, Flathub's collections.
var HomeLists = []Collection{
	{"recently-added", "Novità"},
	{"recently-updated", "Aggiornate da poco"},
	{"trending", "In tendenza"},
	{"popular", "Popolari"},
}

// Category is a category of the Categorie page.
type Category struct{ Key, Label, Desc, Icon string }

// CLI is the category of the command line tools (Homebrew and Cargo).
const CLI = "CLI"

// Categories are Flathub's main ones, as in its own store, with CLI at the
// end: v1's list.
var Categories = []Category{
	{"AudioVideo", "Multimedia", "Audio, video, musica e streaming", "applications-multimedia"},
	{"Game", "Gaming", "Giochi, launcher ed emulatori", "applications-games"},
	{"Office", "Ufficio", "Documenti, fogli di calcolo, note e PDF", "applications-office"},
	{"Graphics", "Grafica", "Disegno, foto, 3D e design", "applications-graphics"},
	{"Network", "Internet", "Browser, posta, chat e download", "applications-internet"},
	{"Development", "Sviluppo", "Editor, IDE e strumenti per programmare", "applications-development"},
	{"Education", "Istruzione", "Imparare, studiare, insegnare", "applications-education"},
	{"Science", "Scienza", "Matematica, astronomia, dati", "applications-science"},
	{"System", "Sistema", "Monitor, dischi, impostazioni", "applications-system"},
	{"Utility", "Accessori", "Piccoli strumenti di tutti i giorni", "applications-utilities"},
	{CLI, "CLI", "I più usati da Homebrew e Cargo", "utilities-terminal"},
}

// Flathub reads Flathub's API, keeping what it read for a while.
type Flathub struct {
	HTTP *http.Client
	// Base is the API's address; "" is API (tests set another).
	Base string

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	at   time.Time
	apps []model.Package
}

const cacheFor = 30 * time.Minute

func (f *Flathub) base() string {
	if f.Base != "" {
		return f.Base
	}
	return API
}

func (f *Flathub) client() *http.Client {
	if f.HTTP != nil {
		return f.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// hit is an app of a collection, a category or a search.
type hit struct {
	AppID          string   `json:"app_id"`
	Name           string   `json:"name"`
	Summary        string   `json:"summary"`
	Icon           string   `json:"icon"`
	Type           string   `json:"type"`
	Developer      string   `json:"developer_name"`
	License        string   `json:"project_license"`
	MainCategories any      `json:"main_categories"`
	SubCategories  []string `json:"sub_categories"`
}

type hits struct {
	Hits []hit `json:"hits"`
}

func (h hit) pkg() model.Package {
	return model.Package{Kind: model.Flatpak, ID: h.AppID, Name: h.Name, Summary: h.Summary, Developer: h.Developer,
		License: h.License, IconURL: h.Icon, Remote: "flathub"}
}

func (f *Flathub) get(ctx context.Context, path string, body any, out any) error {
	method, reader := http.MethodGet, (*bytes.Reader)(nil)
	if body != nil {
		data, _ := json.Marshal(body)
		method, reader = http.MethodPost, bytes.NewReader(data)
	}
	var req *http.Request
	var err error
	if reader != nil {
		req, err = http.NewRequestWithContext(ctx, method, f.base()+path, reader)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, f.base()+path, nil)
	}
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StratoTanker")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := f.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("flathub %s: %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// apps reads a list of apps, from the cache while it is fresh.
func (f *Flathub) apps(ctx context.Context, key, path string, body any) ([]model.Package, error) {
	f.mu.Lock()
	if c, ok := f.cache[key]; ok && time.Since(c.at) < cacheFor {
		f.mu.Unlock()
		return c.apps, nil
	}
	f.mu.Unlock()
	var res hits
	if err := f.get(ctx, path, body, &res); err != nil {
		return nil, err
	}
	var out []model.Package
	for _, h := range res.Hits {
		if h.AppID == "" || (h.Type != "" && h.Type != "desktop-application" && h.Type != "console-application") {
			continue
		}
		out = append(out, h.pkg())
	}
	f.mu.Lock()
	if f.cache == nil {
		f.cache = map[string]cached{}
	}
	f.cache[key] = cached{time.Now(), out}
	f.mu.Unlock()
	return out, nil
}

// Collection is a collection of the Home ("popular", "trending"…).
func (f *Flathub) Collection(ctx context.Context, key string, n int) ([]model.Package, error) {
	return f.apps(ctx, "collection:"+key, fmt.Sprintf("/collection/%s?page=1&per_page=%d&locale=it", key, n), nil)
}

// Category is the apps of one of Flathub's categories.
func (f *Flathub) Category(ctx context.Context, key string, n int) ([]model.Package, error) {
	return f.apps(ctx, "category:"+key, fmt.Sprintf("/collection/category/%s?page=1&per_page=%d&locale=it", key, n), nil)
}

// Search searches Flathub.
func (f *Flathub) Search(ctx context.Context, query string, n int) ([]model.Package, error) {
	return f.apps(ctx, "search:"+query, "/search?locale=it",
		map[string]any{"query": query, "hitsPerPage": n, "page": 1})
}

// Details is what Flathub's appstream says of an app: its description
// and screenshots.
type Details struct {
	Description string
	Homepage    string
	Screenshots []string // the addresses of pictures about 1 kpx wide
}

// Details reads an app's appstream.
func (f *Flathub) Details(ctx context.Context, id string) (Details, error) {
	var res struct {
		Description string            `json:"description"`
		URLs        map[string]string `json:"urls"`
		Screenshots []struct {
			Sizes json.RawMessage `json:"sizes"`
		} `json:"screenshots"`
	}
	if err := f.get(ctx, "/appstream/"+url.PathEscape(id)+"?locale=it", nil, &res); err != nil {
		return Details{}, err
	}
	d := Details{Description: stripTags(res.Description), Homepage: res.URLs["homepage"]}
	for _, s := range res.Screenshots {
		if u := pickSize(s.Sizes); u != "" {
			d.Screenshots = append(d.Screenshots, u)
		}
	}
	return d, nil
}

// pickSize is the screenshot's size closest to 1 kpx wide. Flathub gives
// the sizes as a list ({width, height, scale, src}); older answers as a
// map, "1248x702" → URL.
func pickSize(raw json.RawMessage) string {
	var list []struct {
		Width string `json:"width"`
		Scale string `json:"scale"`
		Src   string `json:"src"`
	}
	if json.Unmarshal(raw, &list) == nil {
		best, bestD := "", math.MaxFloat64
		for _, s := range list {
			w, err := strconv.ParseFloat(s.Width, 64)
			if err != nil || s.Src == "" || (s.Scale != "" && s.Scale != "1x") {
				continue
			}
			if d := math.Abs(w - 1248); d < bestD {
				best, bestD = s.Src, d
			}
		}
		if best == "" && len(list) > 0 {
			best = list[0].Src
		}
		return best
	}
	var sizes map[string]string
	if json.Unmarshal(raw, &sizes) != nil {
		return ""
	}
	for _, want := range []string{"1248x702", "1504x846", "1000x562", "752x423", "624x351", "orig"} {
		if u, ok := sizes[want]; ok {
			return u
		}
	}
	for _, u := range sizes {
		return u
	}
	return ""
}

// stripTags turns appstream's little HTML into text: paragraphs and list
// items on lines of their own.
func stripTags(s string) string {
	var b bytes.Buffer
	in := false
	tag := ""
	for _, r := range s {
		switch {
		case r == '<':
			in, tag = true, ""
		case r == '>':
			in = false
			switch tag {
			case "/p", "br", "br/", "/li":
				b.WriteString("\n")
			case "li":
				b.WriteString("• ")
			}
		case in:
			tag += string(r)
		default:
			b.WriteRune(r)
		}
	}
	return collapse(b.String())
}

// collapse trims the lines and drops the empty ones.
func collapse(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.Join(strings.Fields(line), " "); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}
