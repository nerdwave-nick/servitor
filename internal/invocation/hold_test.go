package invocation

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

// An exalted machine-spirit the invoker can read is proven at the end though
// it was never set; only the exalted servitor could restore it, and it
// restores what it set alone, so the verdict tells that it stays changed.
func TestHold_AnExaltedSubjectUndoneIsToldAndNotHidden(t *testing.T) {
	fx := newFixture(t)
	write(t, fx.data, "smt", "off\n", 0o644) // in the omen of "on" already
	write(t, fx.data, "boost", "0\n", 0o644)
	r := fx.stateRite(t, strings.Replace(strings.Replace(exaltedState, "echo boost {{omen}} >> $DATA/said", "echo on > $DATA/smt", 1),
		`"tether": "$DATA/current"`, `"tether": "$DATA/bound"`, 1))
	if err := os.Symlink(filepath.Join(fx.data, "on"), filepath.Join(fx.data, "bound")); err != nil {
		t.Fatal(err)
	}
	inv, err := Prepare(r, fx.options(r, "on", ""))
	if err != nil {
		t.Fatal(err)
	}
	if inv.Exalts() {
		t.Fatal("nothing exalted changes")
	}
	out, err := inv.PerformExalted(t.Context(), nil)
	if err != nil || out.Verdict != Faltered || out.Fell == nil || out.Fell.Subject != "smt" {
		t.Fatalf("outcome %+v, %v", out, err)
	}
	if i := slices.IndexFunc(out.Reversions, func(r Reversion) bool { return r.Subject == "smt" }); i < 0 ||
		!strings.Contains(out.Reversions[i].Heresy.Error(), "restores only what it set itself") {
		t.Errorf("reversions %+v", out.Reversions)
	}
}

// The exalted servitor performs in written order alone: a sway that turns
// exalted deeds about is refused before anything is touched.
func TestSway_ThatTurnsExaltedDeedsAboutIsRefused(t *testing.T) {
	rig := lexmechanicatest.New(t)
	const mic, preset = `{"name": "mic", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"],
	    "omens": {"on": "on", "*": "off"}, "introit": ["a"]}`, `{"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig",
	    "spirit": ["preset"], "omens": {"on": "5", "*": "2"}, "introit": ["b"]}`
	for _, tc := range []struct {
		subjects string
		exalted  string
		refused  bool
	}{{mic + "," + preset, "true", true}, {preset + "," + mic, "true", false}, {mic + "," + preset, "false", false}} {
		fx := newFixture(t)
		r := fx.stateRite(t, `{"pattern": "Mark II", "aspects": ["on", "off"], "subjects": [`+tc.subjects+`], "observances": [
		  {"name": "a", "designation": "incantation", "exalted": `+tc.exalted+`, "words": "true"},
		  {"name": "b", "designation": "incantation", "exalted": `+tc.exalted+`, "words": "true"}]}`)
		_, err := Prepare(r, Options{Aspect: "on", Env: func(k string) (string, bool) { return rig.State, k == "SERVITOR_STATE" }})
		if refused := err != nil; refused != tc.refused || refused && !strings.Contains(err.Error(), `write "preset" before "mic"`) {
			t.Errorf("exalted %s: %v", tc.exalted, err)
		}
	}
	// A subject that stays as it is sways nothing, and turns nothing about.
	fx := newFixture(t)
	r := fx.stateRite(t, `{"pattern": "Mark II", "aspects": ["on", "off"], "subjects": [`+mic+`,
	  {"name": "x", "designation": "machine-spirit", "exalted": true, "enact": {"*": "true"}}, `+strings.Replace(preset, `, "introit": ["b"]`, "", 1)+`],
	  "observances": [{"name": "a", "designation": "incantation", "exalted": true, "words": "true"}]}`)
	inv, err := Prepare(r, Options{Aspect: "on", Readings: []Reading{{Omen: "off", Aspects: []string{"off"}}, {}, {Omen: "5", Aspects: []string{"on"}}},
		Env: func(k string) (string, bool) { return rig.State, k == "SERVITOR_STATE" }})
	var order []string
	for _, f := range inv.Foresee() {
		order = append(order, f.Subject+f.Observance)
	}
	if err != nil || !slices.Equal(order, []string{"a", "mic", "x", "preset"}) {
		t.Errorf("foreseen %q, %v", order, err)
	}
}
