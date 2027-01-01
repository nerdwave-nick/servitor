package rituals

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nerdwave-nick/servitor/internal/invocation"
)

// recalls is a rite that recalls the preset 5 and sets a mute, whose preset
// bears the further keys given.
func recalls(keys string) string {
	return `{"pattern": "Mark II", "aspects": ["live", "idle"], "subjects": [
	  {"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}},
	  {"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["preset"]` + keys + `, "omens": {"live": "5", "idle": "2"}}]}`
}

const discards = "Recalling discards what was never saved."

// master answers every question as told, and keeps what was asked.
type master struct {
	consents bool
	err      error
	asked    [][]invocation.Question
}

func (m *master) ask(_ context.Context, qs []invocation.Question) (bool, error) {
	m.asked = append(m.asked, qs)
	return m.consents, m.err
}

func asking(fx *fixture, rite string, m *master, p Petition) (Result, error) {
	p.Rite, p.Interrogate = rite, m.ask
	if p.Aspect == "" && rite != "advance" {
		p.Aspect = "live"
	}
	return fx.servitor().Invoke(context.Background(), p)
}

func TestConsent_IsAskedBeforeAnythingIsTouched(t *testing.T) {
	for _, consents := range []bool{true, false} {
		fx, rig := enlisted(t)
		fx.rite("show", recalls(""))
		rig.Set("unsaved", "")
		m := &master{consents: consents}
		res, err := asking(fx, "show", m, Petition{})
		if len(m.asked) != 1 || len(m.asked[0]) != 1 || m.asked[0][0].Words != discards || !slices.Equal(m.asked[0][0].Askers, []string{"subject preset"}) {
			t.Fatalf("asked %+v", m.asked)
		}
		if consents {
			if err != nil || res.Outcome.Verdict != invocation.Triumph || rig.Get("preset") != "5" || rig.Get("mute-2B") != "on" {
				t.Errorf("consented: %+v, %v", res.Outcome, err)
			}
			if got := enacts(rig); !slices.Contains(got, "preset enact 5") || !slices.Contains(got, "mute enact 2B on") {
				t.Errorf("bidden %q", got)
			}
			continue
		}
		var u *invocation.Unconsented
		if !errors.As(err, &u) || u.Unasked != nil || !strings.Contains(err.Error(), "nothing was touched: its master withheld their consent") {
			t.Errorf("refused: %v", err)
		}
		if got := enacts(rig); got != nil || len(fx.chronicled()) != 0 {
			t.Errorf("a refusal bade %q, or was chronicled", got)
		}
	}
}

// Only what asked is bidden with consent, and only once it asks.
func TestConsent_ReachesOnlyWhatAsked(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("show", recalls(""))
	rig.Set("unsaved", "")
	if _, err := asking(fx, "show", &master{consents: true}, Petition{}); err != nil {
		t.Fatal(err)
	}
	for _, h := range rig.Heard() {
		if strings.Contains(h, "--consent") != strings.HasPrefix(h, "preset enact --consent") {
			t.Errorf("bidden %q", h)
		}
	}
}

func TestConsent_NothingToLoseAsksNothing(t *testing.T) {
	fx, _ := enlisted(t)
	fx.rite("show", recalls(""))
	m := &master{}
	if res, err := asking(fx, "show", m, Petition{}); err != nil || res.Outcome.Verdict != invocation.Triumph || m.asked != nil {
		t.Errorf("%+v, %v, asked %+v", res.Outcome, err, m.asked)
	}
}

func TestConsent_GivenBeforehandAsksNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		keys string
		p    Petition
	}{"in the rite": {`, "consent": true`, Petition{}}, "by the rune": {"", Petition{Consented: true}}} {
		fx, rig := enlisted(t)
		fx.rite("show", recalls(tc.keys))
		rig.Set("unsaved", "")
		m := &master{}
		if res, err := asking(fx, "show", m, tc.p); err != nil || res.Outcome.Verdict != invocation.Triumph || m.asked != nil || rig.Get("preset") != "5" {
			t.Errorf("%s: %+v, %v, asked %+v", name, res.Outcome, err, m.asked)
		}
	}
}

// One question is asked once, with all who ask it, in an edict as well.
func TestConsent_OneQuestionIsAskedOnce(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]},
	  {"designation": "incantation", "words": "touch `+rig.Hall+`/unsaved"},
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}]}`)
	rig.Set("unsaved", "")
	m := &master{consents: true}
	res, err := asking(fx, "advance", m, Petition{})
	if err != nil || res.Outcome.Verdict != invocation.Triumph || rig.Get("preset") != "4" {
		t.Fatalf("%+v, %v; preset %s", res.Outcome, err, rig.Get("preset"))
	}
	if len(m.asked) != 1 || len(m.asked[0]) != 1 || !slices.Equal(m.asked[0][0].Askers, []string{"verse 1", "verse 3"}) {
		t.Errorf("asked %+v", m.asked)
	}
}

// A question that rises only amid the liturgy is asked there; refused, the
// invocation is reverted.
func TestConsent_AQuestionAmidTheLiturgyIsAskedThere(t *testing.T) {
	for _, consents := range []bool{true, false} {
		fx, rig := enlisted(t)
		fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
		  {"designation": "incantation", "words": "touch `+rig.Hall+`/unsaved", "reversion": "touch `+rig.Hall+`/undone"},
		  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}]}`)
		m := &master{consents: consents}
		res, err := asking(fx, "advance", m, Petition{})
		if err != nil || len(m.asked) != 1 || m.asked[0][0].Askers[0] != "verse 2" {
			t.Fatalf("%v, asked %+v", err, m.asked)
		}
		if consents && (res.Outcome.Verdict != invocation.Triumph || rig.Get("preset") != "3") {
			t.Errorf("consented: %+v", res.Outcome)
		}
		if !consents && (res.Outcome.Verdict != invocation.Reverted || rig.Get("preset") != "2" || !exists(rig.Hall+"/undone") ||
			!strings.Contains(res.Outcome.Fell.Heresy.Error(), "changed nothing, for its master withheld their consent: "+discards)) {
			t.Errorf("refused: %+v", res.Outcome)
		}
	}
}

func TestConsent_NobodyAnsweredIsNoConsent(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("show", recalls(""))
	rig.Set("unsaved", "")
	_, err := asking(fx, "show", &master{consents: true, err: errors.New("nobody came")}, Petition{})
	var u *invocation.Unconsented
	if !errors.As(err, &u) || u.Unasked == nil || !strings.Contains(err.Error(), "got no answer, for nobody came") || !strings.Contains(err.Error(), "--consent") {
		t.Errorf("%v", err)
	}
	if got := enacts(rig); got != nil {
		t.Errorf("bidden %q", got)
	}
}

// What asks for more than was consented to, when its turn comes, is asked
// anew: the price named before was another.
func TestConsent_AnotherPriceIsAnotherQuestion(t *testing.T) {
	for _, second := range []bool{true, false} {
		fx, rig := enlisted(t)
		fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
		  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]},
		  {"designation": "incantation", "words": "echo an hour of work > `+rig.Hall+`/unsaved"},
		  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}]}`)
		rig.Set("unsaved", "one mute")
		var asked []string
		res, err := fx.servitor().Invoke(context.Background(), Petition{Rite: "advance", Interrogate: func(_ context.Context, qs []invocation.Question) (bool, error) {
			asked = append(asked, qs[0].Words)
			return len(asked) == 1 || second, nil
		}})
		if err != nil || !slices.Equal(asked, []string{"one mute", "an hour of work"}) {
			t.Fatalf("asked %q, %v", asked, err)
		}
		if want := map[bool]invocation.Verdict{true: invocation.Triumph, false: invocation.Reverted}[second]; res.Outcome.Verdict != want {
			t.Errorf("second %v: %+v", second, res.Outcome)
		}
	}
}

// The same words of another asker may stand for another price.
func TestConsent_TheSameWordsOfAnotherAreAskedAnew(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]},
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "enact", "7"]}]}`)
	rig.Set("unsaved", "")
	m := &master{consents: true}
	// Both are foreseen to ask, so both are named at once, and neither again.
	if _, err := asking(fx, "advance", m, Petition{}); err != nil || len(m.asked) != 1 || len(m.asked[0][0].Askers) != 2 {
		t.Errorf("asked %+v, %v", m.asked, err)
	}
	fx, rig = enlisted(t)
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]},
	  {"designation": "incantation", "words": "touch `+rig.Hall+`/unsaved; rm -f `+rig.Hall+`/calm"},
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["pulse", "enact", "ERASE"]}]}`)
	rig.Set("unsaved", "")
	rig.Set("calm", "")
	m = &master{consents: true}
	if _, err := asking(fx, "advance", m, Petition{}); err != nil || len(m.asked) != 2 || !slices.Equal(m.asked[1][0].Askers, []string{"verse 3"}) {
		t.Errorf("asked %+v, %v", m.asked, err)
	}
}

// A subject and an observance of one name are two askers.
func TestConsent_AnObservanceSharingTheNameOfASubjectAsksForItself(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("stage", `{"pattern": "Mark II", "aspects": [{"name": "live", "introit": ["preset"]}, "idle"], "subjects": [
	  {"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["preset"], "omens": {"live": "7", "idle": "1"}}],
	  "observances": [{"name": "preset", "designation": "incantation", "lexmechanic": "rig", "spirit": ["pulse", "enact", "ERASE"]}]}`)
	rig.Set("unsaved", "")
	m := &master{consents: true}
	res, err := asking(fx, "stage", m, Petition{Aspect: "live"})
	if err != nil || len(m.asked) != 2 || !slices.Equal(m.asked[1][0].Askers, []string{"observance preset"}) {
		t.Errorf("asked %+v, %v, %+v", m.asked, err, res.Outcome)
	}
}

// Halted while it is foreseen, nothing goes on: no proof is asked, and
// nothing is chronicled.
func TestConsent_AHaltWhileForeseeingIsARefusal(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}]}`)
	rig.Set("slow", "")
	ctx, halt := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer halt()
	commenced := false
	res, err := fx.servitor().Invoke(ctx, Petition{Rite: "advance", Commence: func(Result) { commenced = true }})
	if err == nil || res.Outcome != nil || commenced || len(fx.chronicled()) != 0 {
		t.Errorf("%+v, %v, commenced %v", res.Outcome, err, commenced)
	}
}

// What cannot be foreseen is told, and the slowest alone is waited for.
func TestConsent_ForesightTellsWhatItCouldNotForesee(t *testing.T) {
	fx, rig := enlisted(t)
	verse := `{"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}`
	fx.rite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [`+strings.Join([]string{verse, verse, verse, verse}, ",")+`]}`)
	rig.Set("slow", "")
	rig.Set("lost", "")
	start := time.Now()
	res, err := asking(fx, "advance", &master{}, Petition{Foresee: true})
	if err != nil || len(res.Unforeseen) != 4 || res.Unforeseen[0] != "verse 1: rig: the preset is lost" {
		t.Errorf("%q, %v", res.Unforeseen, err)
	}
	if took := time.Since(start); took > 1600*time.Millisecond {
		t.Errorf("four foresights of 0.5s took %v", took)
	}
}

// Foresight tells what would be asked, and asks nothing.
func TestConsent_ForesightTellsTheQuestions(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("show", recalls(""))
	rig.Set("unsaved", "")
	m := &master{}
	res, err := asking(fx, "show", m, Petition{Foresee: true})
	if err != nil || m.asked != nil || len(res.Questions) != 1 || res.Questions[0].Words != discards {
		t.Errorf("%+v, %v, asked %+v", res.Questions, err, m.asked)
	}
	if res, _ := asking(fx, "show", m, Petition{Foresee: true, Consented: true}); res.Questions != nil {
		t.Errorf("with consent: %+v", res.Questions)
	}
	if got := enacts(rig); got != nil {
		t.Errorf("bidden %q", got)
	}
}

// Halted while the question waits, nothing is touched.
func TestConsent_AHaltWhileAskedTouchesNothing(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("show", recalls(""))
	rig.Set("unsaved", "")
	ctx, halt := context.WithCancel(context.Background())
	_, err := fx.servitor().Invoke(ctx, Petition{Rite: "show", Aspect: "live", Interrogate: func(context.Context, []invocation.Question) (bool, error) {
		halt()
		return true, nil
	}})
	if err == nil || !strings.Contains(err.Error(), "nothing was touched") || enacts(rig) != nil {
		t.Errorf("%v", err)
	}
}
