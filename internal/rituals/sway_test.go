package rituals

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/invocation"
	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

// show is a rite whose subjects are written against the sway of the rig: the
// mute first, the preset that brings its own last.
func show(fall string) string {
	return `{"pattern": "Mark II", "aspects": ["live", "idle"],
	  "observances": [{"name": "last", "designation": "incantation", "words": "` + fall + `"}],
	  "subjects": [
	    {"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}},
	    {"name": "scene", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"], "omens": {"live": "B", "idle": "A"}},
	    {"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["preset"], "omens": {"live": "5", "idle": "2"}, "recessional": ["last"]}]}`
}

func stands(t *testing.T, rig *lexmechanicatest.Rig, preset, scene, mute string) {
	t.Helper()
	if p, s, m := rig.Get("preset"), rig.Get("scene"), rig.Get("mute-2B"); p != preset || s != scene || m != mute {
		t.Errorf("preset %s, scene %s, mute %s; want %s, %s, %s", p, s, m, preset, scene, mute)
	}
}

func enacts(rig *lexmechanicatest.Rig) (out []string) {
	for _, h := range rig.Heard() {
		if strings.Contains(h, "enact") {
			out = append(out, strings.ReplaceAll(h, "--consent ", ""))
		}
	}
	return out
}

// Whatever order they are written in, and whatever they showed before, every
// subject shows its omen at the end.
func TestSway_TheWholeTargetHoldsAtTheEnd(t *testing.T) {
	for name, before := range map[string][2]string{"all differ": {"A", "off"}, "the swayed show their omens already": {"B", "on"}} {
		fx, rig := enlisted(t)
		rig.Set("brings", "")
		rig.Set("scene", before[0])
		rig.Set("mute-2B", before[1])
		fx.rite("show", show("true"))
		res, err := invoke(t, fx, "show", "live", true)
		if err != nil || len(res.Foresight) != 4 || res.Foresight[0].Subject != "preset" || res.Foresight[3].Subject != "microphone" {
			t.Fatalf("%s: foreseen %+v, %v", name, res.Foresight, err)
		}
		if before[1] == "on" && (res.Foresight[3].Plan.Swayed == "" || !res.Foresight[3].Plan.Changing || res.Foresight[3].Speech == nil) {
			t.Errorf("%s: the foresight tells not that the microphone is set anew: %+v", name, res.Foresight[3].Plan)
		}
		rig.Heard()
		if res, err = invoke(t, fx, "show", "live", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
			t.Fatalf("%s: %+v, %v", name, res.Outcome, err)
		}
		stands(t, rig, "5", "B", "on")
		if got := enacts(rig); !slices.Equal(got, []string{"preset enact 5", "scene enact B", "mute enact 2B on"}) {
			t.Errorf("%s: bidden in the order %q", name, got)
		}
		if !slices.Equal(res.Outcome.Changed, []string{"preset", "scene", "microphone"}) && before[1] == "off" {
			t.Errorf("%s: changed %q", name, res.Outcome.Changed)
		}
		// Nothing differs: nothing is set.
		if res, err = invoke(t, fx, "show", "live", false); err != nil || len(res.Outcome.Changed) != 0 || len(enacts(rig)) != 0 {
			t.Errorf("%s: invoked again: %+v, %v", name, res.Outcome, err)
		}
	}
}

// A reversion restores what sways first, and the swayed after it — also
// those whose turn never came, and those that were unchanged.
func TestSway_AReversionRestoresEverythingSwayed(t *testing.T) {
	for name, tc := range map[string]struct {
		mute   string
		hinder func(*lexmechanicatest.Rig)
		fall   string
	}{
		"after all are set":     {"off", func(*lexmechanicatest.Rig) {}, "exit 1"},
		"after all, mute on":    {"on", func(*lexmechanicatest.Rig) {}, "exit 1"},
		"at the swayed subject": {"off", func(r *lexmechanicatest.Rig) { r.Set("fell", "") }, "true"},
	} {
		fx, rig := enlisted(t)
		rig.Set("brings", "")
		rig.Set("mute-2B", tc.mute)
		rig.Set("scene", "B")
		tc.hinder(rig)
		fx.rite("show", show(tc.fall))
		res, err := invoke(t, fx, "show", "live", false)
		if err != nil || res.Outcome.Verdict != invocation.Reverted {
			t.Errorf("%s: %+v, %v", name, res.Outcome, err)
		}
		t.Log(name)
		stands(t, rig, "2", "B", tc.mute)
	}
}

// The preset fell before the turn of the subjects it sways: they are
// restored nonetheless.
func TestSway_ASubjectWhoseTurnNeverCameIsRestored(t *testing.T) {
	fx, rig := enlisted(t)
	rig.Set("brings", "")
	rig.Set("mute-2B", "on")
	rig.Set("scene", "B")
	// The recessional of the preset is spoken right after it.
	fx.rite("show", strings.Replace(show("exit 1"), `"omens": {"live": "on", "idle": "off"}`, `"omens": {"live": "off", "idle": "on"}`, 1))
	res, err := invoke(t, fx, "show", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || slices.Contains(enacts(rig), "mute enact 2B off") {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	stands(t, rig, "2", "B", "on")
}

// A question changes nothing, so nothing swayed is touched either.
func TestSway_APresetThatOnlyAskedSwaysNothing(t *testing.T) {
	fx, rig := enlisted(t)
	rig.Set("brings", "")
	rig.Set("unsaved", "")
	fx.rite("show", show("true"))
	res, err := invoke(t, fx, "show", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || !strings.Contains(res.Outcome.Fell.Heresy.Error(), "asks for its master's consent") {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if got := enacts(rig); !slices.Equal(got, []string{"preset enact 5"}) {
		t.Errorf("bidden %q", got)
	}
}

// What no lexicon tells is caught once all is set: here an ordinary
// machine-spirit, unchanged or set, that a later one undoes.
func TestHold_ASubjectUndoneByAnotherIsAFall(t *testing.T) {
	for _, before := range []string{"one", "other"} {
		fx := newFixture(t)
		a, b := filepath.Join(fx.data, "a"), filepath.Join(fx.data, "b")
		os.WriteFile(a, []byte(before), 0o600)
		os.WriteFile(b, []byte("other"), 0o600)
		fx.rite("quarrel", `{"pattern": "Mark II", "aspects": ["one", "other"], "subjects": [
		  {"name": "a", "designation": "machine-spirit", "auspex": {"scan": "cat `+a+`"}, "enact": {"*": "printf {{omen}} > `+a+`"}},
		  {"name": "b", "designation": "machine-spirit", "auspex": {"scan": "cat `+b+`"}, "enact": {"*": "printf {{omen}} > `+b+`; printf other > `+a+`"}}]}`)
		res, err := invoke(t, fx, "quarrel", "one", false)
		if err != nil || res.Outcome.Verdict != invocation.Reverted || res.Outcome.Fell.Subject != "a" ||
			!strings.Contains(res.Outcome.Fell.Heresy.Error(), `showed the omen "one", yet shows the omen "other" now that all is set`) {
			t.Errorf("a %s: %+v, %v", before, res.Outcome, err)
		}
		if got := fx.read(a); got != before {
			t.Errorf("a shows %q, want %q restored", got, before)
		}
	}
}
