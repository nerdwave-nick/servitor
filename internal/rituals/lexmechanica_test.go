package rituals

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/augury"
	"github.com/nerdwave-nick/servitor/internal/invocation"
	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// stage is a rite of the aspects live and idle whose subjects are
// machine-spirits of the rig, with the given observances and extra subjects.
const stage = `{"pattern": "Mark II", "aspects": ["live", "idle"],
  "inscriptions": {"row": {"decrees": {"*": "2B"}}},
  "subjects": [
    {"name": "scene", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"],
     "omens": {"live": "B", "idle": "A"}},
    {"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig",
     "spirit": ["mute", "{{inscription.row}}"], "omens": {"live": "on", "idle": "off"}}MORE
  ]}`

func enlisted(t *testing.T) (*fixture, *lexmechanicatest.Rig) {
	t.Helper()
	fx, rig := newFixture(t), lexmechanicatest.New(t)
	t.Setenv("SERVITOR_STATE", rig.State)
	return fx, rig
}

func invoke(t *testing.T, fx *fixture, rite, aspect string, foresee bool) (Result, error) {
	t.Helper()
	return fx.servitor().Invoke(context.Background(), Petition{Rite: rite, Aspect: aspect, Foresee: foresee})
}

func TestLexmechanic_SubjectsAreReadSetAndProven(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("stage", strings.Replace(stage, "MORE", "", 1))

	a, err := fx.servitor().Augur("stage", false)
	if err != nil || a.Aspect != "idle" || a.Standing != augury.Performed {
		t.Fatalf("augury: %q %q, %v", a.Aspect, a.Standing, err)
	}
	rig.Heard()

	res, err := invoke(t, fx, "stage", "live", true)
	if err != nil || rig.Get("scene") != "A" || len(res.Foresight) != 2 {
		t.Fatalf("foreseen: %+v, %v", res.Foresight, err)
	}
	if sp := res.Foresight[1].Speech; sp == nil || sp.Lexmechanic != "rig" || sp.Words != "rig mute enact 2B on" {
		t.Fatalf("foreseen speech %+v", sp)
	}
	if heard := rig.Heard(); !slices.Equal(heard, []string{"mute scan 2B", "scene scan"}) && !slices.Equal(heard, []string{"scene scan", "mute scan 2B"}) {
		t.Fatalf("foreseeing bade the rig %q", heard)
	}

	res, err = invoke(t, fx, "stage", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Triumph || !slices.Equal(res.Outcome.Changed, []string{"scene", "microphone"}) {
		t.Fatalf("invoked: %+v, %v", res.Outcome, err)
	}
	if rig.Get("scene") != "B" || rig.Get("mute-2B") != "on" || rig.Get("mute-1A") != "off" {
		t.Fatalf("scene %q, mutes %q %q", rig.Get("scene"), rig.Get("mute-2B"), rig.Get("mute-1A"))
	}
	rig.Heard()

	// Everything shows its omen already: nothing is enacted.
	res, err = invoke(t, fx, "stage", "live", false)
	if err != nil || len(res.Outcome.Changed) != 0 || slices.ContainsFunc(rig.Heard(), func(h string) bool { return strings.Contains(h, "enact") }) {
		t.Fatalf("invoked again: %+v, %v", res.Outcome, err)
	}
}

func TestLexmechanic_AFallIsRevertedWithConsent(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("stage", strings.Replace(stage, "MORE", `,
    {"name": "last", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "1A"],
     "omens": {"live": "on", "idle": "off"}}`, 1))
	// The first mute falls once it is done: both subjects set are restored.
	rig.Set("fell", "")
	res, err := invoke(t, fx, "stage", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if fell := res.Outcome.Fell; fell.Subject != "microphone" || !strings.Contains(fell.Heresy.Error(), "cannot tell whether its work was done") ||
		!strings.Contains(fell.Output, "the line is dead") {
		t.Errorf("fell: %+v", fell)
	}
	if rig.Get("scene") != "A" || rig.Get("mute-2B") != "off" || rig.Get("mute-1A") != "off" {
		t.Errorf("not restored: scene %q, mute %q", rig.Get("scene"), rig.Get("mute-2B"))
	}
	if heard := rig.Heard(); !slices.Contains(heard, "scene enact --consent A") || slices.Contains(heard, "scene enact --consent B") {
		t.Errorf("consent belongs to the reversion alone: %q", heard)
	}
}

// A lexmechanic that cannot reach its device leaves the subject untouched:
// nothing is enacted, and nothing lies corrupted.
func TestLexmechanic_AMuteSubjectIsLeftUntouched(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("stage", strings.Replace(stage, "MORE", "", 1))
	os.Remove(filepath.Join(rig.Hall, "mute-2B")) // the microphone cannot be read
	res, err := invoke(t, fx, "stage", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if got := res.Outcome.Fell.Heresy.Error(); !strings.Contains(got, `cannot read the subject "microphone", which was left untouched`) ||
		!strings.Contains(got, "mute-2B") {
		t.Errorf("fell: %s", got)
	}
	heard := rig.Heard()
	if slices.ContainsFunc(heard, func(h string) bool { return strings.HasPrefix(h, "mute enact") }) || rig.Get("scene") != "A" {
		t.Errorf("heard %q, scene %q", heard, rig.Get("scene"))
	}
}

// A subject mute before the invocation is read once more when its turn
// comes: one set before it may have awakened the device.
func TestLexmechanic_ASubjectAwakenedByAnotherIsSetAndRestored(t *testing.T) {
	fx, rig := enlisted(t)
	os.Remove(filepath.Join(rig.Hall, "scene"))
	rig.Set("pulse", "")
	fx.rite("wake", `{"pattern": "Mark II", "aspects": ["live", "idle"],
	  "observances": [{"name": "fall", "designation": "incantation", "words": "exit 1"}],
	  "subjects": [
	    {"name": "waker", "designation": "machine-spirit", "enact": {"*": "echo C > `+rig.Hall+`/scene"}},
	    {"name": "scene", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"],
	     "omens": {"live": "B", "idle": "C"}, "recessional": ["fall"]}]}`)
	res, err := invoke(t, fx, "wake", "live", false)
	if err != nil || res.Outcome.Fell == nil || res.Outcome.Fell.Observance != "fall" {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if heard := rig.Heard(); !slices.Contains(heard, "scene enact B") || !slices.Contains(heard, "scene enact --consent C") || rig.Get("scene") != "C" {
		t.Errorf("heard %q, scene %q", heard, rig.Get("scene"))
	}
}

func TestLexmechanic_WhatNeedsConsentFallsWithItsQuestion(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("recall", `{"pattern": "Mark II", "aspects": ["five", "two"], "subjects": [
	  {"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["preset"],
	   "omens": {"five": "5", "two": "2"}}]}`)
	rig.Set("unsaved", "")
	res, err := invoke(t, fx, "recall", "five", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if got := res.Outcome.Fell.Heresy.Error(); !strings.Contains(got, `"rig" asks for its master's consent, and changed nothing: Recalling discards what was never saved.`) ||
		strings.Contains(got, "nothing was changed") {
		t.Errorf("fell: %s", got)
	}
	if rig.Get("preset") != "2" {
		t.Errorf("preset %q", rig.Get("preset"))
	}
}

func TestLexmechanic_NumbersAreAlikeHoweverWritten(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("volume", `{"pattern": "Mark II", "aspects": ["half", "low"], "subjects": [
	  {"name": "level", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["level"],
	   "omens": {"half": "0.50", "low": "-0.250"}}]}`)
	if a, err := fx.servitor().Augur("volume", false); err != nil || a.Aspect != "half" {
		t.Fatalf("augury %q, %v", a.Aspect, err)
	}
	if res, err := invoke(t, fx, "volume", "low", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if rig.Get("level") != "-0.250" {
		t.Errorf("level %q", rig.Get("level"))
	}
}

func TestLexmechanic_IncantationsOfObservancesAndEdicts(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "inscriptions": {"scene": {"decrees": "C"}}, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]},
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["scene", "enact", "{{inscription.scene}}"]}]}`)
	if res, err := invoke(t, fx, "advance", "", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if rig.Get("preset") != "3" || rig.Get("scene") != "C" {
		t.Errorf("preset %q, scene %q", rig.Get("preset"), rig.Get("scene"))
	}
	fx.rite("observed", `{"pattern": "Mark II", "aspects": ["a", "b"],
	  "observances": [{"name": "onward", "designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}],
	  "subjects": [{"name": "scene", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"],
	    "omens": {"a": "A", "b": "B"}, "recessional": ["onward"]}]}`)
	rig.Set("scene", "A")
	rig.Set("unsaved", "")
	res, err := invoke(t, fx, "observed", "b", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || !strings.Contains(res.Outcome.Fell.Heresy.Error(), "asks for its master's consent") {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if rig.Get("scene") != "A" || rig.Get("preset") != "3" {
		t.Errorf("scene %q, preset %q", rig.Get("scene"), rig.Get("preset"))
	}
}

func TestLexmechanic_OneThatCannotBeReadIsAlwaysSet(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("pulse", `{"pattern": "Mark II", "aspects": ["fast", "slow"], "subjects": [
	  {"name": "pulse", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["pulse"]}]}`)
	for range 2 {
		res, err := invoke(t, fx, "pulse", "fast", false)
		if err != nil || res.Outcome.Verdict != invocation.Triumph || !slices.Equal(res.Outcome.Changed, []string{"pulse"}) {
			t.Fatalf("%+v, %v", res.Outcome, err)
		}
	}
	if heard := rig.Heard(); !slices.Equal(heard, []string{"pulse enact fast", "pulse enact fast"}) {
		t.Errorf("heard %q", heard)
	}
}

// A binary that is no longer the one enlisted is never awakened: its
// subjects are mute and the invocation is forbidden.
func TestLexmechanic_AnAlteredBinaryIsNeverAwakened(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("stage", strings.Replace(stage, "MORE", "", 1))
	rig.Alter()
	if a, err := fx.servitor().Augur("stage", false); err != nil || a.Aspect != "" || a.Auspex != augury.Mute {
		t.Errorf("augury %q %q, %v", a.Aspect, a.Auspex, err)
	}
	_, err := invoke(t, fx, "stage", "live", false)
	var hs invocation.Heresies
	if !errors.As(err, &hs) || len(hs) != 2 || !strings.Contains(hs[0].Error(), "was altered since it enlisted") {
		t.Errorf("invocation: %v", err)
	}
	found, err := fx.servitor().Inquire(nil, false)
	if err != nil || found.Heretical() {
		t.Fatalf("%v, %v", found, err)
	}
	if n := told(found, librarium.Impurity, "was altered since it enlisted"); n != 1 {
		t.Errorf("the inquisition told of the altered binary %d times:\n%v", n, found)
	}
	if heard := rig.Heard(); heard != nil {
		t.Errorf("the altered binary was awakened: %q", heard)
	}
	rig.Enlist()
	if res, err := invoke(t, fx, "stage", "live", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
		t.Errorf("enlisted anew: %+v, %v", res.Outcome, err)
	}
}

func told(fs librarium.Findings, sev librarium.Severity, words string) int {
	n := 0
	for _, f := range fs {
		if f.Severity == sev && strings.Contains(f.Message, words) {
			n++
		}
	}
	return n
}

func TestLexmechanic_TheInquisitionJudgesByTheLexicon(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("wrong", `{"pattern": "Mark II", "aspects": ["a", "b"], "inscriptions": {"row": {"mandatory": true}, "b": {}},
	  "observances": [{"name": "o", "designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "last"]}],
	  "subjects": [
	    {"name": "omen", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"], "omens": {"a": "Z", "b": "B"}, "introit": ["o"]},
	    {"name": "facet", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute"], "omens": {"a": "on", "b": "off"}},
	    {"name": "given", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "{{inscription.row}}"], "omens": {"a": "on", "b": "{{inscription.b}}"}},
	    {"name": "ghost", "designation": "machine-spirit", "lexmechanic": "ghost", "spirit": ["x"]}]}`)
	found, err := fx.servitor().Inquire(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for words, sev := range map[string]librarium.Severity{
		`knows no omen "Z"`:                          librarium.Heresy,
		"is told apart by 1: ROW, yet 0 are written": librarium.Heresy,
		`knows no incantation "last"`:                librarium.Heresy,
		`no lexmechanic "ghost" is enlisted`:         librarium.Impurity,
	} {
		if n := told(found, sev, words); n != 1 {
			t.Errorf("%q told %d times, want once:\n%v", words, n, found)
		}
	}
	if n := told(found, librarium.Heresy, "ROW of"); n != 0 {
		t.Errorf("a facet only an invocation gives was judged:\n%v", found)
	}
	for _, f := range found {
		if strings.Contains(f.Message, `knows no omen "Z"`) && f.Position.Line != 4 {
			t.Errorf("the unknown omen is told at %v", f.Position)
		}
	}
	if heard := rig.Heard(); slices.ContainsFunc(heard, func(h string) bool { return !strings.Contains(h, "scan") }) {
		t.Errorf("the inquisition did more than read: %q", heard)
	}
}
