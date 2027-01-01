package interrogator

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nerdwave-nick/servitor/internal/invocation"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

var questions = []invocation.Question{
	{Words: `Recalling discards "Lead".`, Askers: []string{"preset", "onward"}},
	{Words: "The oil is spilled.", Askers: []string{"pump"}},
}

// tty is a terminal at which answer was typed.
type tty struct {
	io.Reader
	bytes.Buffer
}

func (t *tty) Read(p []byte) (int, error) { return t.Reader.Read(p) }
func (t *tty) Close() error               { return nil }

func world(t *testing.T, terminal *tty, logis string) World {
	t.Helper()
	w := World{Patience: 300 * time.Millisecond,
		Terminal: func() (io.ReadWriteCloser, error) {
			if terminal == nil {
				return nil, errUnattended
			}
			return terminal, nil
		},
		LookPath: func(string) (string, error) { return "", errors.New("nowhere") }}
	if logis != "" {
		path := filepath.Join(t.TempDir(), "logis")
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+logis+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		w.LookPath = func(string) (string, error) { return path, nil }
	}
	return w
}

func TestTheTerminalConsentsByYesAlone(t *testing.T) {
	for typed, want := range map[string]bool{"y\n": true, "YES \n": true, "n\n": false, "\n": false, "": false, "yep\n": false, "no, y\n": false, "y": false} {
		at := &tty{Reader: strings.NewReader(typed)}
		got, err := world(t, at, "").Interrogator(librarium.InterrogatorAuto, `the rite "focus"`)(t.Context(), questions)
		if err != nil || got != want {
			t.Errorf("%q: %v, %v", typed, got, err)
		}
		const shown = "⚙ The rite \"focus\" awaits your consent:\n  Recalling discards \"Lead\".  (preset, onward)\n  The oil is spilled.  (pump)\nDo you consent? [y/N] "
		if got := strings.TrimSuffix(at.String(), "\n"); got != shown {
			t.Errorf("shown %q", at.String())
		}
	}
}

func TestAHaltEndsTheWaitAtTheTerminal(t *testing.T) {
	r, _ := io.Pipe() // nobody types
	ctx, halt := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer halt()
	if got, err := world(t, &tty{Reader: r}, "").Interrogator(librarium.InterrogatorTerminal, "x")(ctx, questions); got || err == nil {
		t.Errorf("%v, %v", got, err)
	}
}

func TestLogisAsksWhereNoTerminalAttends(t *testing.T) {
	kept := filepath.Join(t.TempDir(), "kept")
	keep := `printf '%s\n' "$@" > ` + kept + `; cat >> ` + kept + `; `
	for name, tc := range map[string]struct {
		logis   string
		want    bool
		lament  string
		setting string
	}{
		"consent":         {keep + "echo 1", true, "", librarium.InterrogatorAuto},
		"refusal":         {"cat >/dev/null; echo 0", false, "", librarium.InterrogatorAuto},
		"another row":     {"cat >/dev/null; echo 2", false, "", librarium.InterrogatorAuto},
		"dismissed":       {"cat >/dev/null; exit 1", false, "", librarium.InterrogatorAuto},
		"cannot serve":    {"cat >/dev/null; echo 'no usable session' >&2; exit 2", false, "logis could not ask: no usable session", librarium.InterrogatorAuto},
		"nobody answers":  {"cat >/dev/null; sleep 30", false, "nobody answered the window of logis within 300ms", librarium.InterrogatorLogis},
		"logis is absent": {"", false, "no terminal attends the invocation, and logis is nowhere", librarium.InterrogatorAuto},
		"terminal alone":  {"echo 1", false, "no terminal attends", librarium.InterrogatorTerminal},
		"off":             {"echo 1", false, "forbid asking", librarium.InterrogatorOff},
	} {
		start := time.Now()
		got, err := world(t, nil, tc.logis).Interrogator(tc.setting, `the rite "focus"`)(t.Context(), questions)
		if got != tc.want || (err == nil) != (tc.lament == "") || err != nil && !strings.Contains(err.Error(), tc.lament) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
	data, _ := os.ReadFile(kept)
	want := "--dmenu\n--index\n--only-match\n--match-nth=9\n--lines=3\n--width=100\n--prompt=The rite \"focus\": \n--placeholder=do you consent?\n" +
		"Refuse\tnothing is changed\nConsent\tRecalling discards \"Lead\". (preset, onward)\n\tThe oil is spilled. (pump)\n"
	if string(data) != want {
		t.Errorf("logis heard:\n%s\nwant:\n%s", data, want)
	}
}

func TestLogisMayBeChosenDespiteATerminal(t *testing.T) {
	at := &tty{Reader: strings.NewReader("y\n")}
	if got, err := world(t, at, "cat >/dev/null; echo 0").Interrogator(librarium.InterrogatorLogis, "x")(t.Context(), questions); got || err != nil || at.Len() != 0 {
		t.Errorf("%v, %v; the terminal showed %q", got, err, at.String())
	}
}

// A window cuts what is wider than it: a long question takes several rows,
// and none of them consents but the first.
func TestALongQuestionIsFoldedNotCut(t *testing.T) {
	long := "Recalling another preset discards the unsaved changes to \"" + strings.Repeat("Sustain ", 12) + strings.Repeat("x", 200) + "\"."
	rows := fold(long, rowWidth)
	if len(rows) < 4 || strings.Join(strings.Fields(strings.Join(rows, "")), "") != strings.Join(strings.Fields(long), "") {
		t.Errorf("rows %q", rows)
	}
	for _, r := range rows {
		if n := len([]rune(r)); n == 0 || n > rowWidth {
			t.Errorf("a row of %d characters: %q", n, r)
		}
	}
	if got := fold("", rowWidth); len(got) != 1 {
		t.Errorf("no words: %q", got)
	}
}
