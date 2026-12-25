package provider

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Kasull-454/stratotanker-v2/internal/glaze"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

var (
	glazeFlatpak glaze.Flatpak
	glazeBrew    glaze.Brew
	glazeCargo   glaze.Cargo
)

// Flatpak plans with glaze's Flatpak commands, which name the
// installation, and runs them for real.
type Flatpak struct{}

func (Flatpak) Kind() model.Kind { return model.Flatpak }
func (Flatpak) Available() bool  { return has("flatpak") }

func (Flatpak) Plan(p model.Package, scope model.Scope, op Operation) (Plan, error) {
	if p.Installed && p.Scope != "" {
		scope = p.Scope // an installed app stays in its installation
	}
	if scope != model.User && scope != model.System {
		return Plan{}, fmt.Errorf("flatpak: installazione %q", scope)
	}
	plan := Plan{Package: p, Scope: scope, Operation: op, Real: true}
	s := string(scope)
	switch op {
	case Install:
		remote := p.Remote
		if remote == "" {
			remote = "flathub"
		}
		plan.Steps = []Step{{Title: "Installazione di " + p.ID, Args: glazeFlatpak.InstallArgs(remote, p.ID, s)}}
	case Remove:
		plan.Steps = []Step{{Title: "Rimozione di " + p.ID, Args: glazeFlatpak.RemoveArgs(p.ID, s)}}
	case Update:
		plan.Steps = []Step{{Title: "Aggiornamento di " + p.ID, Args: glazeFlatpak.UpgradeArgs(p.ID, s)}}
	default:
		return Plan{}, fmt.Errorf("flatpak: %s", op)
	}
	if scope == model.System {
		plan.Notes = append(plan.Notes, "Installazione di sistema: Plasma chiederà la password.")
	}
	return plan, nil
}

// OSTree layers RPM packages on the system image: they apply at the next
// boot, and rpm-ostree asks polkit itself.
type OSTree struct{}

func (OSTree) Kind() model.Kind { return model.OSTree }
func (OSTree) Available() bool  { return has("rpm-ostree") }

func (OSTree) Plan(p model.Package, _ model.Scope, op Operation) (Plan, error) {
	plan := Plan{Package: p, Operation: op, Real: true, Notes: []string{"I pacchetti RPM si applicano al prossimo riavvio."}}
	switch op {
	case Install:
		plan.Steps = []Step{{Title: "Aggiunta di " + p.ID + " all'immagine", Args: []string{"rpm-ostree", "install", "--idempotent", p.ID}}}
	case Remove:
		plan.Steps = []Step{{Title: "Rimozione di " + p.ID + " dall'immagine", Args: []string{"rpm-ostree", "uninstall", p.ID}}}
	case Update:
		plan.Steps = []Step{{Title: "Aggiornamento dell'immagine", Args: []string{"rpm-ostree", "upgrade"}}}
		plan.Notes = append(plan.Notes, "Un pacchetto aggiunto si aggiorna con tutta l'immagine.")
	default:
		return Plan{}, fmt.Errorf("rpm-ostree: %s", op)
	}
	return plan, nil
}

// Brew plans with glaze's Homebrew commands (formulae only).
type Brew struct{}

func (Brew) Kind() model.Kind { return model.Brew }
func (Brew) Available() bool  { return has("brew") }

func (Brew) Plan(p model.Package, _ model.Scope, op Operation) (Plan, error) {
	var args []string
	switch op {
	case Install:
		args = glazeBrew.InstallArgs(p.ID)
	case Remove:
		args = glazeBrew.RemoveArgs(p.ID)
	case Update:
		args = glazeBrew.UpgradeArgs(p.ID)
	default:
		return Plan{}, fmt.Errorf("brew: %s", op)
	}
	return Plan{Package: p, Operation: op, Real: true, Steps: []Step{{Title: op.Label() + " " + p.ID, Args: args}}}, nil
}

// Cargo plans with glaze's Cargo commands: an update is an install of the
// new version.
type Cargo struct{}

func (Cargo) Kind() model.Kind { return model.Cargo }
func (Cargo) Available() bool  { return has("cargo") }

func (Cargo) Plan(p model.Package, _ model.Scope, op Operation) (Plan, error) {
	plan := Plan{Package: p, Operation: op, Real: true}
	switch op {
	case Install, Update:
		plan.Steps = []Step{{Title: "Compilazione di " + p.ID, Args: glazeCargo.InstallArgs(p.ID)}}
		plan.Notes = []string{"Cargo compila dai sorgenti: può volerci qualche minuto."}
	case Remove:
		plan.Steps = []Step{{Title: "Rimozione di " + p.ID, Args: glazeCargo.RemoveArgs(p.ID)}}
	default:
		return Plan{}, fmt.Errorf("cargo: %s", op)
	}
	return plan, nil
}

// KDE updates KDE Store components with plasmoid-updater, for real.
// Installing and removing go through KNewStuff's registry in v1: not yet
// here, so they open Plasma's "Get New…" (knewstuff-dialog6) and pretend.
type KDE struct{}

func (KDE) Kind() model.Kind { return model.KDE }
func (KDE) Available() bool  { return has("plasmoid-updater") }

func (KDE) Plan(p model.Package, _ model.Scope, op Operation) (Plan, error) {
	plan := Plan{Package: p, Operation: op}
	switch op {
	case Update:
		plan.Real = true
		plan.Steps = []Step{{Title: "Aggiornamento di " + p.Name,
			Args: []string{plasmoidUpdater(), "update", "--yes", "--no-restart-plasma", p.ID}}}
	case Install, Remove:
		plan.Steps = []Step{{Title: "Scarica nuovi elementi di Plasma", Args: []string{"knewstuff-dialog6"}}}
	default:
		return Plan{}, fmt.Errorf("kde: %s", op)
	}
	return plan, nil
}

// AppImage installs a release file of a GIT repository (GitHub, Forgejo,
// Gitea), in Go with no external command (bauh/commons/github_repos.py in
// v1). Not written yet: the plan only describes it.
type AppImage struct{}

func (AppImage) Kind() model.Kind { return model.AppImage }
func (AppImage) Available() bool  { return true }

func (AppImage) Plan(p model.Package, _ model.Scope, op Operation) (Plan, error) {
	plan := Plan{Package: p, Operation: op}
	switch op {
	case Install, Update:
		plan.Steps = []Step{{Title: "Scaricamento di " + p.ID, Args: []string{"stratotanker-appimage", "install", p.Remote, p.ID}}}
	case Remove:
		plan.Steps = []Step{{Title: "Rimozione di " + p.ID, Args: []string{"stratotanker-appimage", "remove", p.ID}}}
	default:
		return Plan{}, fmt.Errorf("appimage: %s", op)
	}
	return plan, nil
}

// ImagePlan is the update of the system image: ujust update, which
// updates the Flatpaks and Homebrew too. Not run for now.
func ImagePlan(name, version string) Plan {
	return Plan{
		Package:   model.Package{Kind: model.Image, ID: "system-image", Name: name, Latest: version},
		Operation: Update,
		Steps:     []Step{{Title: "ujust update", Args: []string{"ujust", "update"}}},
		Notes:     []string{"Aggiorna anche Flatpak e Homebrew. La nuova immagine vale dal prossimo riavvio."},
	}
}

// LocalPlan installs a local file by its kind: a Flatpak bundle, a
// .flatpakref or a .flatpakrepo (run for real), an AppImage or an RPM
// (described).
func LocalPlan(path string, scope model.Scope) (Plan, error) {
	name := filepath.Base(path)
	p := model.Package{ID: path, Name: name, Local: true}
	s := "--" + string(scope)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flatpak":
		p.Kind = model.Flatpak
		return Plan{Package: p, Scope: scope, Operation: Install, Real: true, Steps: []Step{{Title: "Installazione di " + name,
			Args: []string{"flatpak", "install", s, "--noninteractive", "-y", "--bundle", path}}}}, nil
	case ".flatpakref":
		p.Kind = model.Flatpak
		return Plan{Package: p, Scope: scope, Operation: Install, Real: true, Steps: []Step{{Title: "Installazione di " + name,
			Args: []string{"flatpak", "install", s, "--noninteractive", "-y", "--from", path}}}}, nil
	case ".flatpakrepo":
		p.Kind = model.Flatpak
		remote := strings.TrimSuffix(name, filepath.Ext(name))
		return Plan{Package: p, Scope: scope, Operation: Install, Real: true, Steps: []Step{{Title: "Aggiunta del repo " + remote,
			Args: []string{"flatpak", "remote-add", s, "--if-not-exists", remote, path}}}}, nil
	case ".scram", ".sjpkg":
		return RecipePlan(path), nil
	case ".appimage":
		p.Kind = model.AppImage
		return Plan{Package: p, Operation: Install, Steps: []Step{{Title: "Installazione di " + name,
			Args: []string{"stratotanker-appimage", "install-file", path}}}}, nil
	case ".rpm":
		p.Kind = model.OSTree
		return Plan{Package: p, Operation: Install, Real: true, Notes: []string{"I pacchetti RPM si applicano al prossimo riavvio."},
			Steps: []Step{{Title: "Aggiunta di " + name + " all'immagine", Args: []string{"rpm-ostree", "install", path}}}}, nil
	}
	return Plan{}, fmt.Errorf("%s: tipo di file non supportato (.flatpak, .flatpakref, .flatpakrepo, .AppImage, .rpm, .scram, .sjpkg)", name)
}

// RemoteAddPlan adds a Flatpak repository by its address (a .flatpakrepo
// URL or the repository's own), for real.
func RemoteAddPlan(name, address string, scope model.Scope) Plan {
	return Plan{Package: model.Package{Kind: model.Flatpak, ID: name, Name: name}, Scope: scope, Operation: Install, Real: true,
		Steps: []Step{{Title: "Aggiunta del repo " + name,
			Args: []string{"flatpak", "remote-add", "--" + string(scope), "--if-not-exists", name, address}}}}
}

// ReinstallFromPlan reinstalls a local Flatpak bundle from a remote that
// has it, so that it updates from there: for real.
func ReinstallFromPlan(p model.Package, remote string) Plan {
	scope := string(p.Scope)
	return Plan{Package: p, Scope: p.Scope, Operation: Install, Real: true,
		Notes: []string{"L'app resta installata: cambia solo da dove arrivano gli aggiornamenti."},
		Steps: []Step{{Title: "Reinstallazione di " + p.ID + " da " + remote,
			Args: []string{"flatpak", "install", "--" + scope, "--noninteractive", "-y", "--reinstall", remote, p.ID}}}}
}

// plasmoidUpdater is plasmoid-updater's path: in PATH, or where cargo
// installs it.
func plasmoidUpdater() string {
	if path, err := exec.LookPath("plasmoid-updater"); err == nil {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		if path := filepath.Join(home, ".cargo/bin/plasmoid-updater"); fileExists(path) {
			return path
		}
	}
	return "plasmoid-updater"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// askpass is the environment that has sudo ask for the password in a
// window: Plasma's ksshaskpass, as v1's ScramJet and ujust gems do.
func askpass() []string {
	for _, p := range []string{"/usr/bin/ksshaskpass", "/usr/libexec/openssh/ssh-askpass"} {
		if fileExists(p) {
			return []string{"SUDO_ASKPASS=" + p, "SSH_ASKPASS=" + p}
		}
	}
	return nil
}

// ScramJet builds programs from source with its recipes, in a distrobox.
type ScramJet struct{}

func (ScramJet) Kind() model.Kind { return model.ScramJet }
func (ScramJet) Available() bool  { return scramjetPath() != "" }

func scramjetPath() string {
	if path, err := exec.LookPath("scramjet"); err == nil {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		if path := filepath.Join(home, ".local/bin/scramjet"); fileExists(path) {
			return path
		}
	}
	return ""
}

func scramjet(title string, args ...string) Step {
	bin := scramjetPath()
	if bin == "" {
		bin = "scramjet"
	}
	return Step{Title: title, Args: append([]string{bin}, args...), Env: askpass()}
}

func (ScramJet) Plan(p model.Package, _ model.Scope, op Operation) (Plan, error) {
	plan := Plan{Package: p, Operation: op, Real: true,
		Notes: []string{"ScramJet compila nel container: può volerci parecchio."}}
	switch op {
	case Install:
		plan.Steps = []Step{scramjet("Compilazione di "+p.Name, "install", p.ID)}
	case Update:
		plan.Steps = []Step{scramjet("Ricompilazione di "+p.Name, "upgrade", p.ID)}
	case Remove:
		plan.Steps = []Step{scramjet("Rimozione di "+p.Name, "remove", p.ID)}
		plan.Notes = nil
	default:
		return Plan{}, fmt.Errorf("scramjet: %s", op)
	}
	return plan, nil
}

// ScramJetAction is an action of ScramJet itself, for the settings' tab:
// "update" (the recipe repositories), "check" (host and container),
// "box-upgrade" (the container's packages), "upgrade" (rebuild what is
// out of date), "repo-add" (a repository of recipes: arg is its URL).
func ScramJetAction(action, arg string) Plan {
	p := Plan{Package: model.Package{Kind: model.ScramJet, ID: "scramjet-" + action, Name: "ScramJet"}, Real: true,
		Operation: Update}
	switch action {
	case "update":
		p.Package.Name, p.Steps = "le ricette", []Step{scramjet("Aggiornamento delle ricette", "update")}
	case "check":
		p.Package.Name, p.Steps = "il confronto host ⇄ container", []Step{scramjet("Confronto host ⇄ container", "check")}
	case "box-upgrade":
		p.Package.Name, p.Steps = "il container", []Step{scramjet("Aggiornamento del container", "box", "upgrade")}
		p.Notes = []string{"Aggiorna i pacchetti del distrobox in cui ScramJet compila."}
	case "upgrade":
		p.Package.Name, p.Steps = "i pacchetti obsoleti", []Step{scramjet("Ricompilazione degli obsoleti", "upgrade")}
		p.Notes = []string{"Ricompila ciò che ha l'ABI cambiata o nuovi commit."}
	case "repo-add":
		p.Operation, p.Package.Name = Install, "il repository "+arg
		p.Steps = []Step{scramjet("Aggiunta del repository", "repo", "add", arg)}
	}
	return p
}

// RecipePlan builds and installs a recipe file (.scram, .sjpkg).
func RecipePlan(path string) Plan {
	name := filepath.Base(path)
	return Plan{Package: model.Package{Kind: model.ScramJet, ID: path, Name: name, Local: true}, Operation: Install, Real: true,
		Notes: []string{"ScramJet compila nel container: può volerci parecchio."},
		Steps: []Step{scramjet("Compilazione di "+name, "install", path)}}
}
