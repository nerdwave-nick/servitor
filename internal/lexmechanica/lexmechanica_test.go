package lexmechanica_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica"
	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

func env(rig *lexmechanicatest.Rig) func(string) (string, bool) {
	return func(key string) (string, bool) {
		if key == "SERVITOR_STATE" {
			return rig.State, true
		}
		return "", false
	}
}

func summoned(t *testing.T, rig *lexmechanicatest.Rig) *lexmechanica.Enlisted {
	t.Helper()
	e, err := lexmechanica.Summon(env(rig), "rig")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestTheWordsThatBidALexmechanic(t *testing.T) {
	rig := lexmechanicatest.New(t)
	e := summoned(t, rig)
	enact := func(spirit []string, omen string, in lexmechanica.Manner) func() ([]string, error) {
		return func() ([]string, error) { return e.Enact(spirit, omen, in) }
	}
	speak := func(words ...string) func() ([]string, error) {
		return func() ([]string, error) { return e.Incantation(words, lexmechanica.Plainly) }
	}
	for name, tc := range map[string]struct {
		compose func() ([]string, error)
		want    string // the words after the binary
	}{
		"scan":                  {func() ([]string, error) { return e.Scan([]string{"mute", "2B"}) }, "mute scan 2B"},
		"enact":                 {enact([]string{"mute", "2B"}, "on", lexmechanica.Plainly), "mute enact 2B on"},
		"enact with consent":    {enact([]string{"scene"}, "B", lexmechanica.Consented), "scene enact --consent B"},
		"an omen with a dash":   {enact([]string{"level"}, "-0.5", lexmechanica.Plainly), "level enact -- -0.5"},
		"an unreadable spirit":  {enact([]string{"pulse"}, "fast", lexmechanica.Plainly), "pulse enact fast"},
		"an incantation":        {speak("preset", "next"), "preset next"},
		"enact as incantation":  {speak("mute", "enact", "1A", "off"), "mute enact 1A off"},
		"never read, no heresy": {func() ([]string, error) { return e.Scan([]string{"pulse"}) }, ""},
	} {
		got, err := tc.compose()
		want := []string(nil)
		if tc.want != "" {
			want = append([]string{rig.Binary}, strings.Fields(tc.want)...)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %q, %v; want %q", name, got, err, want)
		}
	}
	for name, tc := range map[string]struct {
		compose func() ([]string, error)
		want    string
	}{
		"unknown spirit":       {enact([]string{"scone"}, "A", lexmechanica.Plainly), `knows no machine-spirit "scone" (it knows "scene", "mute"`},
		"missing facet":        {enact([]string{"mute"}, "on", lexmechanica.Plainly), "is told apart by 1: ROW, yet 0 are written"},
		"unwanted facet":       {enact([]string{"scene", "x"}, "A", lexmechanica.Plainly), "has no facets, yet 1 are written"},
		"unknown facet":        {enact([]string{"mute", "9Z"}, "on", lexmechanica.Plainly), `the facet ROW of the machine-spirit "mute" cannot be "9Z" (it may be "1A", "2B")`},
		"unknown omen":         {enact([]string{"scene"}, "Z", lexmechanica.Plainly), `knows no omen "Z" (it may be "A", "B", "C")`},
		"no number":            {enact([]string{"level"}, "loud", lexmechanica.Plainly), `"loud", which is no number`},
		"beyond the bounds":    {enact([]string{"level"}, "2", lexmechanica.Plainly), "lies beyond its bounds (from -1 to 1)"},
		"between the steps":    {enact([]string{"preset"}, "1.5", lexmechanica.Plainly), "no whole number of steps of 1 from 0"},
		"read only":            {enact([]string{"dirty"}, "no", lexmechanica.Plainly), "can only be read, never set"},
		"no incantation named": {speak("preset"), `yet no incantation of it (it knows "next", "skip", "mark", "enact")`},
		"unknown incantation":  {speak("preset", "last"), `knows no incantation "last"`},
		"too many words":       {speak("preset", "next", "2"), "takes at most 0 words after its name, yet 1 are written"},
		"scan as incantation":  {speak("scene", "scan"), `knows no incantation "scan"`},
		"enact without omen":   {speak("scene", "enact"), "name no omen"},
	} {
		if got, err := tc.compose(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %q, %v; want %q", name, got, err, tc.want)
		}
	}
	if !e.Reads([]string{"scene"}) || e.Reads([]string{"pulse"}) || !e.Reads([]string{"scone"}) {
		t.Error("only a spirit known to bear no scan is never read")
	}
	if heard := rig.Heard(); heard != nil {
		t.Errorf("composing words awakened the rig: %q", heard)
	}
}

func TestOnlyTheBinaryEnlistedIsProven(t *testing.T) {
	rig := lexmechanicatest.New(t)
	e := summoned(t, rig)
	for range 2 { // the second proof is remembered
		if err := e.Proven(); err != nil {
			t.Fatal(err)
		}
	}
	rig.Alter()
	if err := e.Proven(); err == nil || !strings.Contains(err.Error(), "was altered since it enlisted") ||
		!strings.Contains(err.Error(), "lex enlist") {
		t.Fatalf("altered: %v", err)
	}
	// Altered without a change of size, under the same name.
	rig.Enlist()
	e = summoned(t, rig)
	if err := e.Proven(); err != nil {
		t.Fatalf("enlisted anew: %v", err)
	}
	data, _ := os.ReadFile(rig.Binary)
	if err := os.WriteFile(rig.Binary, []byte(strings.Replace(string(data), "altered", "ALTERED", 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.Proven(); err == nil {
		t.Fatal("a binary altered in place, of the same size, was proven")
	}
	os.Remove(rig.Binary)
	if err := e.Proven(); err == nil || !strings.Contains(err.Error(), "taken away") {
		t.Fatalf("removed: %v", err)
	}
}

func TestSummonTellsWhyALexmechanicCannotBeBidden(t *testing.T) {
	rig := lexmechanicatest.New(t)
	if _, err := lexmechanica.Summon(env(rig), "ghost"); err == nil || !strings.Contains(err.Error(), `speaking "ghost lex enlist"`) {
		t.Errorf("not enlisted: %v", err)
	}
	path := lexmechanica.Path(env(rig), "rig")
	if want := filepath.Join(rig.State, "lexmechanics", "rig.json"); path != want {
		t.Errorf("path %s, want %s", path, want)
	}
	for words, want := range map[string]string{
		"{":                  "no scripture the servitor can read",
		`{"lexmechanic": 9}`: "breaks the contract",
	} {
		if err := os.WriteFile(path, []byte(words), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := lexmechanica.Summon(env(rig), "rig"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", words, err, want)
		}
	}
}
