// Package provider turns an operation on an application into a plan: the
// commands that do it, as ryomarket's providers do. The interface never
// builds commands: it asks for a plan, shows it, and runs it.
//
// A backend is small, as glazepkg's managers are: Kind, Available and Plan;
// what only some can do (find what is installed, check for updates) are
// interfaces of their own.
package provider

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/Kasull-454/stratotanker-v2/internal/model"
)

// Operation is what a plan does.
type Operation string

const (
	Install Operation = "install"
	Remove  Operation = "remove"
	Update  Operation = "update"
)

// Label is the operation's verb in the interface.
func (o Operation) Label() string {
	switch o {
	case Install:
		return "Installa"
	case Remove:
		return "Rimuovi"
	case Update:
		return "Aggiorna"
	}
	return string(o)
}

// Step is one command of a plan.
type Step struct {
	Title string
	Args  []string // the command and its arguments, never a shell line
	// Elevated runs it with pkexec. rpm-ostree and flatpak --system ask
	// polkit themselves, so they are not elevated.
	Elevated bool
	// Env is added to the environment ("NAME=value").
	Env []string
}

// Command is the step as the interface shows it.
func (s Step) Command() string {
	args := s.Args
	if s.Elevated {
		args = append([]string{"pkexec"}, args...)
	}
	return strings.Join(args, " ")
}

// Plan is an operation on a package, ready to run.
type Plan struct {
	Package   model.Package
	Scope     model.Scope
	Operation Operation
	Steps     []Step
	// Notes are what the user should know first (a reboot, a scope).
	Notes []string
	// Title is the plan in one line where Summary's would be wrong (a plan
	// of more kinds).
	Title string
	// Real: the steps run for real. For now only Flatpak's do; the others
	// show their commands and pretend (DryRunner).
	Real bool
}

// Summary is the plan in one line: "Installa Krita con Flatpak (utente)".
func (p Plan) Summary() string {
	if p.Title != "" {
		return p.Title
	}
	s := fmt.Sprintf("%s %s con %s", p.Operation.Label(), p.Package.Name, p.Package.Kind.Label())
	if p.Scope != "" {
		s += " (" + p.Scope.Label() + ")"
	}
	return s
}

// Backend plans the operations of a kind.
type Backend interface {
	Kind() model.Kind
	// Available is whether the kind's tool is on this computer.
	Available() bool
	Plan(p model.Package, scope model.Scope, op Operation) (Plan, error)
}

// Runner runs a plan's steps, sending each line of their output.
type Runner interface {
	Run(ctx context.Context, step Step, line func(string)) error
}

// Execute runs the steps of a plan in order, until one fails.
func Execute(ctx context.Context, r Runner, p Plan, line func(string)) error {
	for _, s := range p.Steps {
		line("$ " + s.Command())
		if err := r.Run(ctx, s, line); err != nil {
			return fmt.Errorf("%s: %w", s.Title, err)
		}
	}
	return nil
}

// DryRunner pretends: it prints what each step would do, slowly enough to
// see the interface follow it. The dummy uses it, so nothing changes.
type DryRunner struct{ Delay time.Duration }

func (d DryRunner) Run(ctx context.Context, s Step, line func(string)) error {
	delay := d.Delay
	if delay == 0 {
		delay = 400 * time.Millisecond
	}
	for _, msg := range []string{"(prova) " + s.Title + "…", "(prova) fatto: il sistema non è stato modificato"} {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			line(msg)
		}
	}
	return nil
}

// ExecRunner runs the commands for real, their output line by line.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, s Step, line func(string)) error {
	args := s.Args
	if s.Elevated {
		args = append([]string{"pkexec"}, args...)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	// no terminal: questions get no answer on a tty StratoTanker was started
	// from, sudo asks through SUDO_ASKPASS, polkit through Plasma's agent
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	cmd.Env = append(cmd.Env, s.Env...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout // one stream, in order
	if err := cmd.Start(); err != nil {
		return err
	}
	scan(out, func(l string) { line(reANSI.ReplaceAllString(l, "")) })
	return cmd.Wait()
}

var reANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func scan(r io.Reader, line func(string)) {
	s := bufio.NewScanner(r)
	for s.Scan() {
		line(s.Text())
	}
}

// Registry is the backends of StratoTanker, by kind.
func Registry() map[model.Kind]Backend {
	out := map[model.Kind]Backend{}
	for _, b := range []Backend{Flatpak{}, OSTree{}, Brew{}, Cargo{}, KDE{}, ScramJet{}, AppImage{}} {
		out[b.Kind()] = b
	}
	return out
}

func has(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}
