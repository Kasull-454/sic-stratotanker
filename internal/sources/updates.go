package sources

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// Updates checks the updates of the enabled kinds: package key
// (model.Package.Key) → new version ("" where the kind gives none).
func Updates(enabled func(model.Kind) bool) map[string]string {
	type checker struct {
		kind  model.Kind
		check func() map[string]string
	}
	checkers := []checker{
		// glaze's keys are model's: "<kind>:<id>[@<scope>]"
		{model.Flatpak, func() map[string]string { return flatpak.CheckUpdates(nil) }},
		{model.Brew, func() map[string]string {
			if !brew.Available() {
				return nil
			}
			return brew.CheckUpdates(nil)
		}},
		{model.KDE, kdeUpdates},
	}
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = map[string]string{}
	)
	for _, c := range checkers {
		if !enabled(c.kind) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := c.check()
			mu.Lock()
			for k, v := range res {
				out[k] = v
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// kdeUpdates reads `plasmoid-updater check`: NAME CURRENT AVAILABLE ID SIZE
// TYPE.
func kdeUpdates() map[string]string {
	tool := plasmoidUpdater()
	if tool == "" {
		return nil
	}
	out, _ := exec.Command(tool, "check").Output()
	res := map[string]string{}
	for _, row := range parseTable(string(out), 6) {
		res[model.Package{Kind: model.KDE, ID: row[0]}.Key()] = row[2]
	}
	return res
}

// System is the system image.
type System struct {
	// Name is the image's name for people: "Aurora DX".
	Name string
	// Logo is the distribution's logo: a file path, or "" for the icon
	// theme's "distributor-logo".
	Logo string
	// Booted and Staged are the image's versions running and ready for the
	// next boot; Available is a newer one in the registry.
	Booted, Staged, Available string
}

// ReadSystem reads the image's name, logo and versions (not Available,
// which CheckImage asks the registry for).
func ReadSystem() System {
	s := System{Name: imageName(), Logo: logo()}
	if st, err := readOSTree(); err == nil {
		for _, d := range st.Deployments {
			switch {
			case d.Booted:
				s.Booted = d.Version
			case d.Staged:
				s.Staged = d.Version
			}
		}
	}
	return s
}

var (
	reCheckVersion = regexp.MustCompile(`(?m)^\s*Version:\s*(\S+)`)
	reCheckDigest  = regexp.MustCompile(`(?m)^\s*(?:Digest|Commit):\s*(?:sha256:)?(\S+)`)
)

// CheckImage asks the registry for a newer image, as v1's ujust gem does
// (`rpm-ostree upgrade --check`, which changes nothing): its version, ""
// when there is none.
func CheckImage() string {
	if _, err := exec.LookPath("rpm-ostree"); err != nil {
		return ""
	}
	out, _ := exec.Command("rpm-ostree", "upgrade", "--check").Output()
	_, after, ok := strings.Cut(string(out), "AvailableUpdate")
	if !ok {
		return ""
	}
	if m := reCheckVersion.FindStringSubmatch(after); m != nil {
		return m[1]
	}
	if m := reCheckDigest.FindStringSubmatch(after); m != nil {
		return m[1][:min(12, len(m[1]))] // no version: the digest, short, as v1 shows it
	}
	return "nuova immagine"
}

// imageName is the image's name, as v1's dux_layout reads it: Universal
// Blue's image-info.json, then os-release.
func imageName() string {
	if data, err := os.ReadFile("/usr/share/ublue-os/image-info.json"); err == nil {
		if m := regexp.MustCompile(`"image-name"\s*:\s*"([^"]+)"`).FindSubmatch(data); m != nil {
			return prettyImage(string(m[1]))
		}
	}
	data, _ := os.ReadFile("/etc/os-release")
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			fields[k] = strings.Trim(v, `"`)
		}
	}
	if id := fields["IMAGE_ID"]; id != "" {
		return prettyImage(id)
	}
	if fields["NAME"] != "" {
		return fields["NAME"]
	}
	return "Linux"
}

// prettyImage: "aurora-dx" → "Aurora DX".
func prettyImage(id string) string {
	parts := strings.Split(id, "-")
	for i, p := range parts {
		switch {
		case len(p) <= 3:
			parts[i] = strings.ToUpper(p)
		case p != "":
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// logo is the distribution's logo as KDE's "About this System" finds it:
// kcm-about-distrorc's LogoPath, if the file is there.
func logo() string {
	data, _ := os.ReadFile("/etc/xdg/kcm-about-distrorc")
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "LogoPath" {
			if path := strings.TrimSpace(v); fileExists(path) {
				return path
			}
		}
	}
	return ""
}
