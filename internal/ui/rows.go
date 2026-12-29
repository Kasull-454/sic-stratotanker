package ui

import (
	"math"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Kasull-454/libchiyuki/controls"
	"github.com/Kasull-454/libchiyuki/kirigo"
	"github.com/Kasull-454/stratotanker-v2/internal/model"
	"github.com/Kasull-454/stratotanker-v2/internal/provider"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
)

const mono = "monospace"

// icon is a package's icon: its picture (Flathub's, or the file a Flatpak
// exported), the theme's icon, or its initial.
func (u *UI) icon(c *ui.Context, p model.Package, size float32) {
	if img := u.Images.Get(p.IconURL); img != nil {
		ui.Image(c, img).Size(size, size).Fit(ui.Contain).Shrink(0)
		return
	}
	if svg := controls.ThemeIcon(int(size), p.ID, p.IconName); svg != nil {
		ui.Image(c, svg).Size(size, size).Shrink(0)
		return
	}
	ui.Avatar(c, p.Name, nil).Size(size, size).Shrink(0)
}

// kindIcon is the small icon of a package's kind.
func kindIcon(c *ui.Context, p kirigo.Palette, k model.Kind) {
	if svg := controls.ThemeIcon(16, k.Icon()); svg != nil {
		ui.Image(c, svg).Size(16, 16).Shrink(0).Tooltip(k.Label())
	} else {
		ui.Text(c, k.Label()).FontSize(11).TextColor(p.MutedText)
	}
}

// rowOptions say what a row shows on its right.
type rowOptions struct {
	// action is the button: "" the package's own (Installa / Disinstalla),
	// "none" no button.
	action string
	// version is the text in place of the version (as "1.0 → 1.1").
	version string
	// check is the row's check box (the Aggiornamenti page).
	check *bool
	// extra builds more on the right, before the button.
	extra func()
}

// row is a package as v1's rows: icon, name and version, summary, where it
// comes from, its kind's icon and its button; a click opens its details
// beside the page from.
func (u *UI) row(c *ui.Context, pc *kirigo.PageContext, from *kirigo.Page, pkg model.Package, o rowOptions) {
	p := pc.Palette
	key := pkg.Key()
	r := ui.Row(c.Key(key)).Gap(12).Padding(8, 12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(p.Window.Mix(p.View, 0.5)).Border(1, p.Separator)
	r.Children(func() {
		if o.check != nil {
			ui.Checkbox(c, o.check, "").Label("Seleziona " + pkg.Name)
		}
		u.icon(c, pkg, 32)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, pkg.Name).Bold().TextColor(p.ViewText).Ellipsis("…").Shrink(1)
				version := pkg.Version
				if o.version != "" {
					version = ""
				}
				if version != "" {
					ui.Text(c, version).FontSize(12).TextColor(p.MutedText).Shrink(0)
				}
			})
			if pkg.Summary != "" {
				ui.Text(c, pkg.Summary).FontSize(12).TextColor(p.MutedText).MaxLines(1).Ellipsis("…")
			}
		})
		if o.version != "" {
			ui.Text(c, o.version).FontSize(12).Bold().TextColor(p.ViewText).Shrink(0)
		}
		if pc.Wide {
			where := pkg.Remote
			if pkg.Scope != "" {
				where += " · " + pkg.Scope.Label()
			}
			ui.Text(c, where).FontSize(12).TextColor(p.MutedText).Width(150).Shrink(0).Ellipsis("…").TextAlign(ui.End)
		}
		kindIcon(c, p, pkg.Kind)
		if o.extra != nil {
			o.extra()
		}
		if o.action != "none" {
			u.rowButton(c, pkg)
		}
	})
	if r.Hovered() {
		r.Border(1, p.Accent.Alpha(0.6))
	}
	if r.Clicked() {
		u.App.Pages.PushAfter(from, u.detailsPage(pkg))
	}
}

// rowButton is a package's button: Installa, Disinstalla, or a spinner
// while its operation runs.
func (u *UI) rowButton(c *ui.Context, pkg model.Package) {
	op := provider.Install
	if pkg.Installed {
		op = provider.Remove
	}
	plan, err := u.Svc.Plan(pkg, "", op)
	if err != nil {
		return
	}
	job := u.Svc.Job(service.JobKey(plan))
	ui.Row(c).Width(110).Shrink(0).Justify(ui.End).Children(func() {
		if job != nil && job.Running {
			ui.Spinner(c)
			return
		}
		label := "Installa"
		if pkg.Installed {
			label = "Disinstalla"
		}
		if ui.Button(c, label).Clicked() {
			u.ask(plan)
		}
	})
}

// ask runs a plan: at once where it only pretends, after a yes where it
// changes the system.
func (u *UI) ask(plan provider.Plan) {
	if !plan.Real {
		u.start(plan)
		return
	}
	u.confirm, u.confirmOn = &plan, true
	if u.App.SettingsOpen() && u.App.Window != nil {
		u.App.Window.Focus() // the question is in the main window: asked from the settings, it comes in front
	}
	u.invalidate()
}

// confirmDialog asks before an operation that runs for real.
func (u *UI) confirmDialog(c *ui.Context) {
	if u.confirm == nil {
		return
	}
	plan := *u.confirm
	p := u.App.Palette()
	ui.Modal(c, &u.confirmOn, func() {
		ui.Column(c).Gap(10).MaxWidth(560).Children(func() {
			ui.Text(c, plan.Summary()+"?").FontSize(16).Bold()
			for i, s := range plan.Steps {
				ui.Text(c.Key(i), "$ "+s.Command()).Font(mono).FontSize(12).Padding(6, 10).Radius(6).Background(p.View).Selectable()
			}
			for i, n := range plan.Notes {
				ui.Text(c.Key(100+i), "ⓘ "+n).TextColor(p.MutedText)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "Annulla").Clicked() {
					u.confirmOn = false
				}
				if ui.PrimaryButton(c, plan.Operation.Label()).AutoFocus().Clicked() {
					u.confirmOn = false
					u.start(plan)
				}
			})
		})
	})
	if !u.confirmOn {
		u.confirm = nil
	}
}

// filterState is a page's filter: its text and its kind (v1's chips).
type filterState struct {
	text string
	kind int // 0 is Tutti, then model.Kinds
}

// chips are the kinds' filter: Tutti, AppImage, Cargo, Flatpak, Homebrew,
// KDE Store, rpm-ostree, ScramJet.
func (u *UI) chips(c *ui.Context, f *filterState) {
	labels := []string{"Tutti"}
	for _, k := range model.Kinds {
		labels = append(labels, k.Label())
	}
	ui.Segmented(c, &f.kind, labels...).Label("Tipo").FillWidth()
}

// filtered is the packages of the filter's kind (and text, when withText).
func (f *filterState) filtered(pkgs []model.Package, withText bool) []model.Package {
	var out []model.Package
	for _, p := range pkgs {
		if f.kind > 0 && p.Kind != model.Kinds[f.kind-1] {
			continue
		}
		if withText && strings.TrimSpace(f.text) != "" && !p.Matches(f.text) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// start runs a plan; one that changes the system shows its output in the
// output window as it runs.
func (u *UI) start(plan provider.Plan) {
	u.Svc.Start(plan)
	if plan.Real {
		u.showOutput(service.JobKey(plan))
	}
}

func (u *UI) showOutput(key string) {
	u.output, u.outputOn, u.copied = key, true, false
	u.outputScroll = ui.ScrollState{}
	u.invalidate()
}

// jobView is the operation running or done on a package, in one line: how
// it goes, and the buttons that show its output and forget it. A failure
// opens the output by itself, as v1's terminal does.
func (u *UI) jobView(c *ui.Context, pc *kirigo.PageContext, key string) {
	job := u.Svc.Job(key)
	if job == nil {
		return
	}
	p := pc.Palette
	if job.Err != nil && !u.failedShown[key] {
		u.failedShown[key] = true
		u.showOutput(key)
	}
	ui.Row(c.Key("job-" + key)).Gap(8).AlignItems(ui.Center).Children(func() {
		what := job.Plan.Summary()
		if !job.Plan.Real {
			what += " (prova: nessuna modifica)"
		}
		switch {
		case job.Running:
			ui.Spinner(c)
			ui.Text(c, what+"…").TextColor(p.ViewText).Grow(1).Shrink(1)
		case job.Err != nil:
			ui.Text(c, "Non riuscito: "+what).TextColor(p.Negative).Grow(1).Shrink(1)
		default:
			ui.Text(c, "Fatto: "+what).TextColor(p.Positive).Grow(1).Shrink(1)
		}
		if ui.Button(c, "Mostra l'output").Clicked() {
			u.showOutput(key)
		}
		if !job.Running && ui.Button(c, "Chiudi").Tooltip("Togli questa riga").Clicked() {
			u.Svc.Dismiss(key)
		}
	})
}

// outputDialog is the output of an operation, in a window over the page:
// line by line as it runs, with a button that copies it.
func (u *UI) outputDialog(c *ui.Context) {
	if !u.outputOn {
		return
	}
	job := u.Svc.Job(u.output)
	if job == nil {
		u.outputOn = false
		return
	}
	p := u.App.Palette()
	ui.Modal(c, &u.outputOn, func() {
		ui.Column(c).Gap(10).Width(760).MaxWidth(760).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				switch {
				case job.Running:
					ui.Spinner(c)
				case job.Err != nil:
					if svg := kirigo.Icon("dialog-error", 18); svg != nil {
						ui.Icon(c, svg).Size(18, 18).TextColor(p.Negative)
					}
				default:
					if svg := kirigo.Icon("dialog-positive", 18); svg != nil {
						ui.Icon(c, svg).Size(18, 18).TextColor(p.Positive)
					}
				}
				ui.Text(c, "Output · "+job.Plan.Summary()).FontSize(15).Bold().Grow(1).Shrink(1).Ellipsis("…")
			})
			if job.Err != nil {
				ui.Text(c, "Non riuscito: "+job.Err.Error()).TextColor(p.Negative)
			}
			if u.outputScroll.Y >= u.outputScroll.MaxY {
				u.outputScroll.Y = math.MaxFloat32 // it follows the last line, unless scrolled up
			}
			ui.Scroll(c).TrackScroll(&u.outputScroll).Height(380).Padding(8, 10).Radius(6).Background(p.View).Gap(2).Children(func() {
				for i, line := range job.Output {
					ui.Text(c.Key(i), line).Font(mono).FontSize(12).TextColor(p.ViewText).Selectable()
				}
				if len(job.Output) == 0 {
					ui.Text(c, "Nessun output, per ora.").TextColor(p.MutedText)
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if u.copied {
					ui.Text(c, "Copiato negli appunti").TextColor(p.Positive)
				}
				ui.Spacer(c)
				if ui.Button(c, "Copia").Clicked() {
					text := strings.Join(job.Output, "\n")
					go mygo.Clipboard.WriteText(text)
					u.copied = true
				}
				if ui.PrimaryButton(c, "Chiudi").AutoFocus().Clicked() {
					u.outputOn = false
				}
			})
		})
	})
}

// placeholderList is a list's state when it has no rows: loading, failed,
// or empty.
func placeholderList(c *ui.Context, pc *kirigo.PageContext, l service.List, empty string) bool {
	switch {
	case l.Loading:
		ui.Row(c).Gap(8).Padding(24).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "Caricamento…").TextColor(pc.Palette.MutedText)
		})
		return true
	case len(l.Packages) == 0 && l.Err != nil:
		kirigo.InlineMessage(c, pc, kirigo.Error, "Non è stato possibile caricare l'elenco: "+l.Err.Error())
		return true
	case len(l.Packages) == 0:
		kirigo.PlaceholderMessage(c, pc, "edit-none", empty, "")
		return true
	}
	return false
}

func serviceLoading() service.List { return service.List{Loading: true} }
