// Package service is between the interface and the rest: what is
// installed and its updates (package sources), the catalogs (Flathub, the
// CLI tools), the operations running, and the settings. The interface reads
// it on every frame, so its methods are quick and safe from any goroutine:
// what takes long runs on goroutines of its own, which call Changed.
package service

import (
	"context"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/glaze"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/settings"
	"github.com/Kasull-454/stratotanker-v2/internal/sources"
)

// Job is an operation running or done.
type Job struct {
	Plan    provider.Plan
	Output  []string
	Running bool
	Err     error
}

// List is a list loading or loaded.
type List struct {
	Packages []model.Package
	Loading  bool
	Err      error
}

// Reader reads the computer: the sources package, or a fake one in the
// tests.
type Reader struct {
	Installed  func(enabled func(model.Kind) bool) ([]model.Package, map[model.Kind]error)
	Updates    func(enabled func(model.Kind) bool) map[string]string
	System     func() sources.System
	CheckImage func() string
	// Remotes are the Flatpak remotes of an installation; HasApp whether a
	// remote has an app.
	Remotes func(scope model.Scope) []string
	HasApp  func(scope model.Scope, remote, id string) bool
	// Lists loads a catalog's list by its key ("home:popular",
	// "category:Game", "search:krita").
	Lists func(ctx context.Context, key string) ([]model.Package, error)
	// Details reads Flathub's description and screenshots of an app.
	Details func(ctx context.Context, id string) (catalog.Details, error)
}

// Real reads this computer and Flathub.
func Real(fh *catalog.Flathub) Reader {
	return Reader{
		Installed: sources.Installed, Updates: sources.Updates, System: sources.ReadSystem, CheckImage: sources.CheckImage,
		Remotes: flatpakRemotes, HasApp: flatpakHasApp,
		Lists:   func(ctx context.Context, key string) ([]model.Package, error) { return loadList(ctx, fh, key) },
		Details: fh.Details,
	}
}

// Service is the state of StratoTanker.
type Service struct {
	Read     Reader
	Backends map[model.Kind]provider.Backend
	// Runner runs the plans that run for real; Dry the others.
	Runner, Dry provider.Runner
	Store       *settings.Store
	// Changed is called (from any goroutine) when something changed: the
	// interface redraws.
	Changed func()

	mu        sync.Mutex
	settings  settings.Settings
	installed []model.Package
	errs      map[model.Kind]error
	updates   map[string]string
	scanning  bool
	checking  bool
	system    sources.System
	image     string // the newer image, "" none
	imaging   bool   // the image being checked
	lists     map[string]*List
	details   map[string]*detailsState
	jobs      map[string]*Job
	found     map[string]*Found // "Cerca nei repo", by package key
}

type detailsState struct {
	catalog.Details
	loading bool
}

// Found is what "Cerca nei repo" found for a local package.
type Found struct {
	Searching bool
	Remote    string // "" none
}

// New makes the service over a reader.
func New(r Reader, store *settings.Store) *Service {
	return &Service{Read: r, Backends: provider.Registry(), Runner: provider.ExecRunner{}, Dry: provider.DryRunner{},
		Store: store, settings: store.Load(), updates: map[string]string{}, lists: map[string]*List{},
		details: map[string]*detailsState{}, jobs: map[string]*Job{}, found: map[string]*Found{}}
}

func (s *Service) changed() {
	if s.Changed != nil {
		s.Changed()
	}
}

// Settings is the settings now.
func (s *Service) Settings() settings.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Clone() // the caller's to change: SetSettings compares it with these
}

// SetSettings changes and saves the settings; a kind turned on or off
// reads the computer again.
func (s *Service) SetSettings(n settings.Settings) error {
	s.mu.Lock()
	old := s.settings
	s.settings = n
	s.mu.Unlock()
	err := s.Store.Save(n)
	for _, k := range model.Kinds {
		if old.Enabled(k) != n.Enabled(k) {
			s.Refresh()
			break
		}
	}
	s.changed()
	return err
}

func (s *Service) enabled(k model.Kind) bool { return s.Settings().Enabled(k) }

// Refresh reads again what is installed, then the updates and the image.
func (s *Service) Refresh() {
	s.mu.Lock()
	if s.scanning {
		s.mu.Unlock()
		return
	}
	s.scanning = true
	s.mu.Unlock()
	s.changed()
	go func() {
		sys := s.Read.System()
		pkgs, errs := s.Read.Installed(s.enabled)
		sort.Slice(pkgs, func(i, j int) bool { return strings.ToLower(pkgs[i].Name) < strings.ToLower(pkgs[j].Name) })
		imaging := s.enabled(model.Image)
		s.mu.Lock()
		s.system, s.installed, s.errs, s.scanning, s.checking = sys, pkgs, errs, false, true
		s.imaging = imaging
		s.mu.Unlock()
		s.changed()

		// the image (ujust update) apart and at once: it comes first in the
		// list, it must not wait for the others
		done := make(chan struct{})
		go func() {
			defer close(done)
			image := ""
			if s.enabled(model.Image) {
				image = s.Read.CheckImage()
			}
			s.mu.Lock()
			s.image, s.imaging = image, false
			s.mu.Unlock()
			s.changed()
		}()
		updates := s.Read.Updates(s.enabled)
		<-done
		s.mu.Lock()
		s.updates, s.checking = updates, false
		s.mu.Unlock()
		s.changed()
	}()
}

// Scanning is whether the installed packages are being read; Checking
// whether the updates are.
func (s *Service) Scanning() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.scanning }
func (s *Service) Checking() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.checking }

// System is the system image, as read last.
func (s *Service) System() sources.System { s.mu.Lock(); defer s.mu.Unlock(); return s.system }

// CheckingImage is whether the registry is being asked for a newer image.
func (s *Service) CheckingImage() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.imaging }

// ImageUpdate is the newer system image, "" when there is none.
func (s *Service) ImageUpdate() string { s.mu.Lock(); defer s.mu.Unlock(); return s.image }

// Errors are the kinds that could not be read.
func (s *Service) Errors() map[model.Kind]error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[model.Kind]error{}
	for k, e := range s.errs {
		out[k] = e
	}
	return out
}

// withUpdate is p with its update (s.mu held).
func (s *Service) withUpdate(p model.Package) model.Package {
	if v, ok := s.updates[p.Key()]; ok {
		p.Update, p.Latest = true, v
	}
	return p
}

// Installed is what is installed of the enabled kinds, by name, with the
// updates found.
func (s *Service) Installed() []model.Package {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Package, 0, len(s.installed))
	for _, p := range s.installed {
		if s.settings.Enabled(p.Kind) {
			out = append(out, s.withUpdate(p))
		}
	}
	return out
}

// Updates is what is installed and has an update.
func (s *Service) Updates() []model.Package {
	var out []model.Package
	for _, p := range s.Installed() {
		if p.Update {
			out = append(out, p)
		}
	}
	return out
}

// Local is what was installed from a file.
func (s *Service) Local() []model.Package {
	var out []model.Package
	for _, p := range s.Installed() {
		if p.Local {
			out = append(out, p)
		}
	}
	return out
}

// Lookup is the installed package of the same software as p, if any.
func (s *Service) Lookup(p model.Package) (model.Package, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range s.installed {
		if q.Same(p) {
			return s.withUpdate(q), true
		}
	}
	return model.Package{}, false
}

// Decorate marks the catalog's packages installed (with their
// installation and update) where they are.
func (s *Service) Decorate(pkgs []model.Package) []model.Package {
	out := make([]model.Package, len(pkgs))
	for i, p := range pkgs {
		if q, ok := s.Lookup(p); ok {
			p.Installed, p.Scope, p.Version, p.Update, p.Latest = true, q.Scope, q.Version, q.Update, q.Latest
		}
		out[i] = p
	}
	return out
}

// List is a catalog's list by its key, loaded on a goroutine the first
// time it is asked for; Reload asks for it again.
func (s *Service) List(key string) List {
	s.mu.Lock()
	l, ok := s.lists[key]
	if !ok {
		l = &List{Loading: true}
		s.lists[key] = l
		go s.load(key, l)
	}
	c := *l
	s.mu.Unlock()
	c.Packages = s.Decorate(c.Packages)
	return c
}

func (s *Service) load(key string, l *List) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	pkgs, err := s.Read.Lists(ctx, key)
	s.mu.Lock()
	var kept []model.Package
	for _, p := range pkgs {
		if s.settings.Enabled(p.Kind) {
			kept = append(kept, p)
		}
	}
	l.Packages, l.Err, l.Loading = kept, err, false
	s.mu.Unlock()
	s.changed()
}

// Details is Flathub's description and screenshots of an app, and whether
// they are loading.
func (s *Service) Details(id string) (catalog.Details, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.details[id]
	if !ok {
		d = &detailsState{loading: true}
		s.details[id] = d
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			got, _ := s.Read.Details(ctx, id)
			s.mu.Lock()
			d.Details, d.loading = got, false
			s.mu.Unlock()
			s.changed()
		}()
	}
	return d.Details, d.loading
}

// Plan is the plan of an operation on a package; scope is the Flatpak
// installation for a new app ("" the settings').
func (s *Service) Plan(p model.Package, scope model.Scope, op provider.Operation) (provider.Plan, error) {
	if scope == "" {
		scope = s.Settings().FlatpakScope
	}
	b, ok := s.Backends[p.Kind]
	if !ok {
		return provider.Plan{}, errNoBackend(p.Kind)
	}
	return b.Plan(p, scope, op)
}

type errNoBackend model.Kind

func (e errNoBackend) Error() string { return "nessun gestore per " + model.Kind(e).Label() }

// ImagePlan is the update of the system image.
func (s *Service) ImagePlan() provider.Plan {
	return provider.ImagePlan(s.System().Name, s.ImageUpdate())
}

// JobKey is the job of a plan: by its package.
func JobKey(p provider.Plan) string { return p.Package.Key() }

// Job is the operation on a package (by JobKey), nil when there is none.
func (s *Service) Job(key string) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[key]
	if !ok {
		return nil
	}
	c := *j
	c.Output = append([]string(nil), j.Output...)
	return &c
}

// Running is the operations running now.
func (s *Service) Running() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, j := range s.jobs {
		if j.Running {
			n++
		}
	}
	return n
}

// Start runs a plan on a goroutine of its own: for real where the plan
// does, pretending otherwise. A real one reads the computer again at the
// end.
func (s *Service) Start(p provider.Plan) {
	key := JobKey(p)
	s.mu.Lock()
	if j := s.jobs[key]; j != nil && j.Running {
		s.mu.Unlock()
		return
	}
	job := &Job{Plan: p, Running: true}
	s.jobs[key] = job
	s.mu.Unlock()
	s.changed()

	runner := s.Dry
	if p.Real {
		runner = s.Runner
	}
	go func() {
		err := provider.Execute(context.Background(), runner, p, func(line string) {
			s.mu.Lock()
			job.Output = append(job.Output, line)
			s.mu.Unlock()
			s.changed()
		})
		s.mu.Lock()
		job.Running, job.Err = false, err
		s.mu.Unlock()
		s.changed()
		if p.Real {
			s.Refresh()
		}
	}()
}

// Dismiss forgets an operation done.
func (s *Service) Dismiss(key string) {
	s.mu.Lock()
	if j := s.jobs[key]; j != nil && !j.Running {
		delete(s.jobs, key)
	}
	s.mu.Unlock()
	s.changed()
}

// SearchRemotes looks for a local Flatpak in the remotes of its
// installation ("Cerca nei repo"), on a goroutine; Found is the result.
func (s *Service) SearchRemotes(p model.Package) {
	key := p.Key()
	s.mu.Lock()
	if f := s.found[key]; f != nil && f.Searching {
		s.mu.Unlock()
		return
	}
	f := &Found{Searching: true}
	s.found[key] = f
	s.mu.Unlock()
	s.changed()
	go func() {
		remote := ""
		for _, r := range s.Read.Remotes(p.Scope) {
			if r != p.Remote && !strings.HasSuffix(r, "-origin") && s.Read.HasApp(p.Scope, r, p.ID) {
				remote = r
				break
			}
		}
		s.mu.Lock()
		f.Searching, f.Remote = false, remote
		s.mu.Unlock()
		s.changed()
	}()
}

// Found is what "Cerca nei repo" found for a package, nil before it was
// asked.
func (s *Service) Found(p model.Package) *Found {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.found[p.Key()]
	if !ok {
		return nil
	}
	c := *f
	return &c
}

func flatpakRemotes(scope model.Scope) []string {
	out, err := exec.Command("flatpak", "remotes", "--"+string(scope), "--columns=name").Output()
	if err != nil {
		return nil
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		if n := strings.TrimSpace(line); n != "" {
			names = append(names, n)
		}
	}
	return names
}

func flatpakHasApp(scope model.Scope, remote, id string) bool {
	return exec.Command("flatpak", "remote-info", "--"+string(scope), remote, id).Run() == nil
}

// loadList loads a catalog's list: "home:<collection>",
// "category:<key>", "search:<query>".
func loadList(ctx context.Context, fh *catalog.Flathub, key string) ([]model.Package, error) {
	kind, arg, _ := strings.Cut(key, ":")
	switch kind {
	case "home":
		return fh.Collection(ctx, arg, 50)
	case "category":
		if arg == catalog.CLI {
			return catalog.PopularCLI(ctx, 25)
		}
		return fh.Category(ctx, arg, 60)
	case "search":
		return search(ctx, fh, arg)
	}
	return nil, nil
}

// search is Flathub's results, then Homebrew's and Cargo's (glaze's
// searchers), each kind's own search running at once.
func search(ctx context.Context, fh *catalog.Flathub, query string) ([]model.Package, error) {
	var (
		wg      sync.WaitGroup
		flathub []model.Package
		others  [2][]model.Package
		err     error
	)
	wg.Add(3)
	go func() { defer wg.Done(); flathub, err = fh.Search(ctx, query, 40) }()
	for i, m := range []struct {
		s    glaze.Searcher
		kind model.Kind
		ok   bool
	}{{&glaze.Brew{}, model.Brew, (&glaze.Brew{}).Available()}, {&glaze.Cargo{}, model.Cargo, (&glaze.Cargo{}).Available()}} {
		go func() {
			defer wg.Done()
			if !m.ok {
				return
			}
			found, _ := m.s.Search(query)
			for j, p := range found {
				if j == 15 {
					break
				}
				others[i] = append(others[i], model.Package{Kind: m.kind, ID: p.InstallName(), Name: p.Name,
					Summary: p.Description, Version: p.Version, Remote: p.Repository, IconName: m.kind.Icon()})
			}
		}()
	}
	wg.Wait()
	out := append(flathub, others[0]...)
	out = append(out, others[1]...)
	if len(out) > 0 {
		err = nil
	}
	return out, err
}
