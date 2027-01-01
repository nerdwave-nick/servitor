package rituals

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/invocation"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// fallen is a rite of one lexmechanic subject whose recessional falls.
func fallen(aspects, omens, spirit, fall string) string {
	return `{"pattern": "Mark II", "aspects": ` + aspects + `,
	  "observances": [{"name": "fall", "designation": "incantation", "words": "` + fall + `"}],
	  "subjects": [{"name": "s", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ` + spirit + `,
	    "omens": ` + omens + `, "recessional": ["fall"]}]}`
}

// What the device showed is restored, though no aspect names it: neither
// the former aspect's omen nor nothing.
func TestLexmechanic_AnUndeclaredOmenIsRestored(t *testing.T) {
	for _, former := range []bool{false, true} {
		fx, rig := enlisted(t)
		if former {
			fx.rite("volume", fallen(`["half", "low"]`, `{"half": "0.5", "low": "0.2"}`, `["level"]`, "true"))
			if res, err := invoke(t, fx, "volume", "low", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
				t.Fatalf("%+v, %v", res.Outcome, err)
			}
		}
		fx.rite("volume", fallen(`["half", "low"]`, `{"half": "0.5", "low": "0.2"}`, `["level"]`, "exit 1"))
		rig.Set("level", "0.37")
		res, err := invoke(t, fx, "volume", "half", false)
		if err != nil || res.Outcome.Verdict != invocation.Reverted || rig.Get("level") != "0.37" {
			t.Errorf("former known %v: %+v, %v; level %q, want 0.37", former, res.Outcome, err, rig.Get("level"))
		}
	}
}

// A reversion undoes what was done: an incantation that asked for consent,
// or whose binary was refused, did nothing.
func TestLexmechanic_TheReversionOfWhatNeverHappenedIsNotSpoken(t *testing.T) {
	for name, hinder := range map[string]func(*testing.T, func(), func()){
		"consent": func(_ *testing.T, unsaved, _ func()) { unsaved() }, // amid the liturgy: it was foreseen without it
		"altered": func(_ *testing.T, _, alter func()) { alter() },
	} {
		fx, rig := enlisted(t)
		script := fx.vessel("alter", "")
		hinder(t, func() { os.WriteFile(script, []byte("touch "+rig.Hall+"/unsaved"), 0o600) }, func() {
			os.WriteFile(script, []byte("cp "+rig.Binary+" "+rig.Binary+".n; echo '# x' >> "+rig.Binary+".n; mv "+rig.Binary+".n "+rig.Binary), 0o600)
		})
		fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
		  {"designation": "incantation", "words": "sh `+script+`"},
		  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"],
		   "reversion": "echo spoken > `+rig.Hall+`/undone"}]}`)
		res, err := invoke(t, fx, "advance", "", false)
		if err != nil || res.Outcome.Fell == nil {
			t.Fatalf("%s: %+v, %v", name, res.Outcome, err)
		}
		if rig.Get("undone") != "" || rig.Get("preset") != "2" {
			t.Errorf("%s: the reversion was spoken (%q), preset %q", name, rig.Get("undone"), rig.Get("preset"))
		}
	}
}

// The reversion is spoken when the lexmechanic may have acted.
func TestLexmechanic_AReversionFollowsWhatMayHaveHappened(t *testing.T) {
	fx, rig := enlisted(t)
	rig.Set("fell", "")
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["mute", "enact", "2B", "on"],
	   "reversion": "echo spoken > `+rig.Hall+`/undone"}]}`)
	if res, err := invoke(t, fx, "advance", "", false); err != nil || res.Outcome.Fell == nil || rig.Get("undone") != "spoken" {
		t.Errorf("%+v, %v; undone %q", res.Outcome, err, rig.Get("undone"))
	}
}

// An observance is judged only for the invocations its guards admit.
func TestLexmechanic_GuardedObservancesAreJudgedWhereTheyAreSpoken(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("guarded", `{"pattern": "Mark II", "aspects": ["A", "B", "off"],
	  "inscriptions": {"scene": {"decrees": {"A": "C"}}},
	  "observances": [
	    {"name": "named", "designation": "incantation", "to": ["A", "B"], "lexmechanic": "rig", "spirit": ["scene", "enact", "{{aspect}}"]},
	    {"name": "decreed", "designation": "incantation", "to": ["A"], "lexmechanic": "rig", "spirit": ["scene", "enact", "{{inscription.scene}}"]},
	    {"name": "back", "designation": "incantation", "from": ["A"], "to": ["B"], "lexmechanic": "rig", "spirit": ["scene", "enact", "{{former}}"]}],
	  "subjects": [{"name": "m", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "1A"],
	    "omens": {"A": "on", "B": "off", "off": "off"}, "recessional": ["named", "decreed", "back"]}]}`)
	found, err := fx.servitor().Inquire(nil, false)
	if err != nil || found.Heretical() {
		t.Errorf("the inquisition: %v, %v", found, err)
	}
	rig.Set("mute-1A", "on")
	if res, err := invoke(t, fx, "guarded", "off", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
		t.Errorf("into off: %+v, %v", res.Outcome, err)
	}
	if res, err := invoke(t, fx, "guarded", "A", false); err != nil || res.Outcome.Verdict != invocation.Triumph || rig.Get("scene") != "C" {
		t.Errorf("into A: %+v, %v; scene %q", res.Outcome, err, rig.Get("scene"))
	}
}

// A device that keeps fractions in 32 bits shows what it was given.
func TestLexmechanic_FractionsOfThirtyTwoBitsAreAlike(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("volume", `{"pattern": "Mark II", "aspects": ["some", "none"], "subjects": [
	  {"name": "level", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["level"], "omens": {"some": "0.3", "none": "-0.0"}}]}`)
	for shown, want := range map[string]string{"0.30000001192092896": "some", "0": "none", "0.3001": ""} {
		rig.Set("level", shown)
		if a, err := fx.servitor().Augur("volume", false); err != nil || a.Aspect != want {
			t.Errorf("level %s reads %q, %v; want %q", shown, a.Aspect, err, want)
		}
	}
}

func TestLexmechanic_ABinaryThatCannotBeAwakenedLeavesNothingCorrupted(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("pulse", `{"pattern": "Mark II", "aspects": ["fast", "slow"], "subjects": [
	  {"name": "pulse", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["pulse"]}]}`)
	if err := os.Chmod(rig.Binary, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := invoke(t, fx, "pulse", "fast", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted {
		t.Errorf("%+v, %v", res.Outcome, err)
	}
	found, _ := fx.servitor().Inquire(nil, false)
	if n := told(found, librarium.Impurity, `cannot read its machine-spirit "pulse"`); n != 1 {
		t.Errorf("the unreadable spirit is told %d times:\n%v", n, found)
	}
}

// A binary altered amid the rite is awakened no more, not even to revert.
func TestLexmechanic_ABinaryAlteredAmidTheRiteIsAwakenedNoMore(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("amid", fallen(`["live", "idle"]`, `{"live": "B", "idle": "A"}`, `["scene"]`,
		"cp "+rig.Binary+" "+rig.Binary+".n; echo >> "+rig.Binary+".n; mv "+rig.Binary+".n "+rig.Binary+"; exit 1"))
	res, err := invoke(t, fx, "amid", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Faltered || len(res.Outcome.Reversions) == 0 {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if heard := rig.Heard(); slices.ContainsFunc(heard, func(h string) bool { return strings.Contains(h, "--consent") }) {
		t.Errorf("heard %q", heard)
	}
}
