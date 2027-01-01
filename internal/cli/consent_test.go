package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/interrogator"
	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

type typed struct {
	io.Reader
	io.Writer
}

func (typed) Close() error { return nil }

// attended lets answer be typed at the terminal that attends; without one
// when it is "".
func attended(t *testing.T, answer string) *strings.Builder {
	t.Helper()
	shown := &strings.Builder{}
	orig := askers
	t.Cleanup(func() { askers = orig })
	askers = func() interrogator.World {
		w := interrogator.Machine()
		w.LookPath = func(string) (string, error) { return "", errors.New("nowhere") }
		w.Terminal = func() (io.ReadWriteCloser, error) {
			if answer == "" {
				return nil, errors.New("no terminal attends the invocation")
			}
			return typed{strings.NewReader(answer), shown}, nil
		}
		return w
	}
	return shown
}

func TestInvoke_AsksForConsent(t *testing.T) {
	for _, tc := range []struct {
		name, answer string
		runes        []string
		code         int
		preset       string
		notified     bool
	}{
		{"consented", "y\n", nil, 0, "5", false},
		{"refused", "n\n", nil, markRefused, "2", false},
		{"by the rune", "", []string{"--consent"}, 0, "5", false},
		{"nobody there", "", nil, markRefused, "2", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, rig := newEnv(t), lexmechanicatest.New(t)
			t.Setenv("SERVITOR_STATE", rig.State)
			if tc.answer != "" {
				e.terminal(80)
			}
			shown := attended(t, tc.answer)
			rig.Set("unsaved", "")
			e.addRite("rites/recall.json", `{"pattern": "Mark II", "aspects": ["five", "two"], "subjects": [
			  {"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["preset"], "omens": {"five": "5", "two": "2"}}]}`)
			if out := e.mustRun("invoke", "recall", "five", "--foresee"); !strings.Contains(out, "consent will be asked for subject preset: Recalling discards") {
				t.Errorf("foreseen:\n%s", out)
			}
			_, errOut, code := e.run(append([]string{"invoke", "recall", "five"}, tc.runes...)...)
			if code != tc.code || rig.Get("preset") != tc.preset {
				t.Errorf("exit %d, preset %s\n%s", code, rig.Get("preset"), errOut)
			}
			if tc.code != 0 && !strings.Contains(errOut, "nothing was touched") {
				t.Errorf("lament:\n%s", errOut)
			}
			if asked := strings.Contains(shown.String(), `The rite "recall" awaits your consent`); asked != (tc.answer != "") {
				t.Errorf("shown %q", shown.String())
			}
			if got := strings.Contains(e.notified(), "awaited its master's consent in vain"); got != tc.notified {
				t.Errorf("notified %q", e.notified())
			}
		})
	}
}
