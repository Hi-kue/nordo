package editor_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	. "github.com/Hi-kue/nordo/internal/editor"
)

var bg = context.Background()

// macroEd has macros a and b, and commands that note the order they ran in.
func macroEd(t *testing.T, macros ...Macro) (*Editor, *[]string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	e := newEd("")
	e.LogDir = t.TempDir()
	ran := &[]string{}
	for _, name := range []string{"one", "two"} {
		e.Register(name, func(*Editor) error { *ran = append(*ran, name); return nil })
	}
	for _, m := range macros {
		if err := e.AddMacro(m); err != nil {
			t.Fatal(err)
		}
	}
	return e, ran
}

func TestStepsRunInOrder(t *testing.T) {
	var fn bool
	e, ran := macroEd(t,
		Macro{Name: "a", Steps: []Step{{Cmd: "one"}, {Cmd: "b"}, {Fn: func() error { fn = true; return nil }}, {Cmd: "one"}}},
		Macro{Name: "b", Steps: []Step{{Cmd: "two"}}})
	r := e.RunMacro(bg, "a")
	eq(t, r.Err, nil)
	eq(t, strings.Join(*ran, " "), "one two one")
	eq(t, fn, true)
	eq(t, e.Run("a"), nil)
}

func TestStopsAtFirstFailure(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "never")
	e, _ := macroEd(t, Macro{Name: "a", Steps: []Step{{Shell: "true"}, {Shell: "echo oops >&2; exit 3"}, {Shell: "touch " + mark}}})
	r := e.RunMacro(bg, "a")
	eq(t, r.Err != nil, true)
	eq(t, r.FailedStep, 1)
	eq(t, r.LastLine, "oops")
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the step after the failure ran")
	}
	msg := r.String()
	for _, want := range []string{"a", "step 2", "exit status 3", "oops"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("%q does not mention %q", msg, want)
		}
	}
}

func TestFunctionStepErrorStops(t *testing.T) {
	e, ran := macroEd(t, Macro{Name: "a", Steps: []Step{{Fn: func() error { return errors.New("bad") }}, {Cmd: "one"}}})
	eq(t, e.RunMacro(bg, "a").FailedStep, 0)
	eq(t, len(*ran), 0)
}

func TestCycleDetected(t *testing.T) {
	e, ran := macroEd(t,
		Macro{Name: "a", Steps: []Step{{Cmd: "one"}, {Cmd: "b"}}},
		Macro{Name: "b", Steps: []Step{{Cmd: "a"}}})
	r := e.RunMacro(bg, "a")
	if r.Err == nil || !strings.Contains(r.Err.Error(), "cycle") {
		t.Fatalf("got %v", r.Err)
	}
	eq(t, len(*ran), 0)
}

func TestUnknownStepFailsBeforeAnyStepRuns(t *testing.T) {
	e, ran := macroEd(t, Macro{Name: "a", Steps: []Step{{Cmd: "one"}, {Cmd: "nope"}}})
	r := e.RunMacro(bg, "a")
	eq(t, errors.Is(r.Err, ErrUnknownCommand), true)
	eq(t, r.FailedStep, 1)
	eq(t, len(*ran), 0)
}

func TestShellRunsInStartDir(t *testing.T) {
	e, _ := macroEd(t, Macro{Name: "a", Steps: []Step{{Shell: "pwd -P"}}})
	wd, _ := os.Getwd()
	wd, _ = filepath.EvalSymlinks(wd)
	eq(t, e.RunMacro(bg, "a").LastLine, wd)
}

func TestTraceStatusWritesNoFile(t *testing.T) {
	e, _ := macroEd(t, Macro{Name: "a", Steps: []Step{{Shell: "echo first; echo done; echo"}}})
	r := e.RunMacro(bg, "a")
	eq(t, r.LastLine, "done")
	eq(t, r.LogPath, "")
	left, _ := os.ReadDir(e.LogDir)
	eq(t, len(left), 0)
}

func TestTraceLogsWritesFullOutput(t *testing.T) {
	e, _ := macroEd(t, Macro{Name: "clean-up", Trace: "logs", Steps: []Step{{Shell: "echo out; echo err >&2"}, {Cmd: "one"}, {Shell: "echo second; false"}}})
	e.LogDir = filepath.Join(e.LogDir, "made", "for", "me")
	r := e.RunMacro(bg, "clean-up")
	if !regexp.MustCompile(`^clean-up-\d{8}-\d{6}\.log$`).MatchString(filepath.Base(r.LogPath)) {
		t.Fatalf("log name %q", r.LogPath)
	}
	text, err := os.ReadFile(r.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"out\n", "err\n", "second\n", "one", "exit status 1"} {
		if !strings.Contains(string(text), want) {
			t.Fatalf("log lacks %q:\n%s", want, text)
		}
	}
}

func TestTwoRunsInOneSecondKeepBothLogs(t *testing.T) {
	e, _ := macroEd(t, Macro{Name: "a", Trace: "logs", Steps: []Step{{Shell: "echo x"}}})
	eq(t, e.RunMacro(bg, "a").Err, nil)
	eq(t, e.RunMacro(bg, "a").Err, nil)
	left, _ := os.ReadDir(e.LogDir)
	eq(t, len(left), 2)
}

func TestMacroNameCannotEscapeLogDir(t *testing.T) {
	e, _ := macroEd(t, Macro{Name: "../../x", Trace: "logs", Steps: []Step{{Shell: "true"}}})
	eq(t, filepath.Dir(e.RunMacro(bg, "../../x").LogPath), e.LogDir)
}

func TestCancelStopsHungStep(t *testing.T) {
	// The sleep is a child of sh, so killing only sh would leave it running.
	mark := filepath.Join(t.TempDir(), "survived")
	e, _ := macroEd(t, Macro{Name: "a", Steps: []Step{{Shell: "(sleep 1; touch " + mark + ") ; true"}}})
	ctx, cancel := context.WithTimeout(bg, 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	r := e.RunMacro(ctx, "a")
	if d := time.Since(start); d > 900*time.Millisecond {
		t.Fatalf("took %v", d)
	}
	eq(t, errors.Is(r.Err, context.DeadlineExceeded), true)
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the child process kept running")
	}
}

func TestLongLineIsNotKeptInMemory(t *testing.T) {
	var w LastLine
	for range 100 {
		w.Write([]byte(strings.Repeat("x", 1000)))
	}
	if n := len(w.String()); n > MaxLastLine {
		t.Fatalf("kept %d bytes", n)
	}
}

func TestAddMacroRejects(t *testing.T) {
	e := newEd("")
	for _, m := range []Macro{
		{Name: "", Steps: []Step{{Cmd: "save"}}},
		{Name: "save", Steps: []Step{{Cmd: "undo"}}},
		{Name: "a", Trace: "banana", Steps: []Step{{Cmd: "save"}}},
		{Name: "a"},
	} {
		if e.AddMacro(m) == nil {
			t.Fatalf("%+v was accepted", m)
		}
	}
}
