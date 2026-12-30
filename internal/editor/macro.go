package editor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Step is one part of a macro. Exactly one field is set.
type Step struct {
	Cmd   string       // a command, or another macro
	Shell string       // a shell command
	Fn    func() error // a Lua function
}

func (s Step) String() string {
	switch {
	case s.Shell != "":
		return "$" + s.Shell
	case s.Cmd != "":
		return s.Cmd
	}
	return "function"
}

// Macro is a name for a chain of steps that always runs the same way.
type Macro struct {
	Name  string
	Trace string // "status", the default, or "logs"
	Steps []Step
}

// Result says how a macro went. Err is nil if every step worked.
type Result struct {
	Name       string
	Err        error
	FailedStep int    // counts from 0; only means something if Err is set
	Failed     Step   // the step that failed
	LastLine   string // the last thing the last shell step printed
	LogPath    string // empty unless the macro traces to logs
}

// String is the line for the status bar.
func (r Result) String() string {
	var b strings.Builder
	if r.Err == nil {
		fmt.Fprintf(&b, "%s: done", r.Name)
	} else {
		fmt.Fprintf(&b, "%s stopped at step %d (%s): %v", r.Name, r.FailedStep+1, r.Failed, r.Err)
	}
	if r.LogPath != "" {
		fmt.Fprintf(&b, " | log: %s", r.LogPath)
	} else if r.LastLine != "" {
		fmt.Fprintf(&b, " | %s", r.LastLine)
	}
	return b.String()
}

// AddMacro makes a macro available by name.
func (e *Editor) AddMacro(m Macro) error {
	switch {
	case strings.TrimSpace(m.Name) == "":
		return errors.New("a macro needs a name")
	case e.commands[m.Name] != nil:
		return fmt.Errorf("macro %q has the same name as a command", m.Name)
	case !slices.Contains([]string{"", "status", "logs"}, m.Trace):
		return fmt.Errorf(`macro %q: trace is %q; use "status" or "logs"`, m.Name, m.Trace)
	case len(m.Steps) == 0:
		return fmt.Errorf("macro %q has no steps", m.Name)
	}
	e.macros[m.Name] = m
	return nil
}

// IsMacro reports whether name is a macro.
func (e *Editor) IsMacro(name string) bool { _, ok := e.macros[name]; return ok }

// flatStep is a step with the macros inside it opened up. top is which step
// of the outer macro it came from.
type flatStep struct {
	Step
	top int
}

// flatten replaces macro steps with their own steps, so that unknown names
// and cycles are found before anything runs.
func (e *Editor) flatten(name string, inside []string) ([]flatStep, int, error) {
	inside = append(inside, name)
	var flat []flatStep
	for i, s := range e.macros[name].Steps {
		if !e.IsMacro(s.Cmd) {
			if s.Cmd != "" && e.commands[s.Cmd] == nil {
				return nil, i, fmt.Errorf("%w: %s", ErrUnknownCommand, s.Cmd)
			}
			flat = append(flat, flatStep{s, i})
			continue
		}
		if slices.Contains(inside, s.Cmd) {
			return nil, i, fmt.Errorf("macro cycle: %s -> %s", strings.Join(inside, " -> "), s.Cmd)
		}
		sub, _, err := e.flatten(s.Cmd, inside)
		if err != nil {
			return nil, i, err
		}
		for _, f := range sub {
			flat = append(flat, flatStep{f.Step, i})
		}
	}
	return flat, 0, nil
}

// RunMacro runs a macro and waits for it, stopping at the first step that
// fails. It may be called from any goroutine if Do is set: only shell steps
// run outside Do.
func (e *Editor) RunMacro(ctx context.Context, name string) Result {
	r := Result{Name: name}
	var steps []flatStep
	var trace, logDir string
	r.Err = e.Do(func() (err error) {
		if !e.IsMacro(name) {
			return fmt.Errorf("%w: %s", ErrUnknownCommand, name)
		}
		trace, logDir = e.macros[name].Trace, e.LogDir
		steps, r.FailedStep, err = e.flatten(name, nil)
		if err != nil {
			r.Failed = e.macros[name].Steps[r.FailedStep]
		}
		return err
	})
	if r.Err != nil {
		return r
	}

	log := io.Discard
	if trace == "logs" {
		f, err := createLog(logDir, name, time.Now())
		if err != nil {
			r.Err, r.Failed = err, steps[0].Step
			return r
		}
		defer f.Close()
		log, r.LogPath = f, f.Name()
	}
	for _, s := range steps {
		fmt.Fprintf(log, "==> %s\n", s)
		var err error
		switch {
		case ctx.Err() != nil:
			err = ctx.Err()
		case s.Shell != "":
			var last lastLine
			err = RunShell(ctx, s.Shell, io.MultiWriter(log, &last))
			r.LastLine = last.String()
		case s.Fn != nil:
			err = e.Do(s.Fn)
		default:
			err = e.Do(func() error { return e.Run(s.Cmd) })
		}
		if err != nil {
			fmt.Fprintf(log, "==> failed: %v\n", err)
			r.Err, r.FailedStep, r.Failed = err, s.top, s.Step
			return r
		}
	}
	return r
}

// RunShell runs a shell command and waits for it, sending all it prints to
// out.
func RunShell(ctx context.Context, command string, out io.Writer) error {
	cmd := shellCommand(ctx, command)
	cmd.Stdout, cmd.Stderr = out, out
	// Don't wait for a program the step left running in the background.
	cmd.WaitDelay = 500 * time.Millisecond
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

const maxLastLine = 500

// lastLine remembers only the last line written to it that isn't blank.
type lastLine struct{ line, partial []byte }

func (w *lastLine) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			w.add(p)
			return n, nil
		}
		w.add(p[:i])
		if len(bytes.TrimSpace(w.partial)) > 0 {
			w.line = w.partial
		}
		w.partial, p = nil, p[i+1:]
	}
}

func (w *lastLine) add(p []byte) {
	w.partial = append(w.partial, p[:min(len(p), maxLastLine-len(w.partial))]...)
}

func (w *lastLine) String() string {
	line := w.line
	if len(bytes.TrimSpace(w.partial)) > 0 {
		line = w.partial
	}
	return string(bytes.TrimSpace(line))
}
