package rituals

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nerdwave-nick/servitor/internal/invocation"
)

// kept is a machine-spirit kept in the scripture name of the hall, set by
// words that may do more.
func kept(hall, name, more string) string {
	return `{"name": "` + name + `", "designation": "machine-spirit", "auspex": {"scan": "cat ` + hall + `/` + name + `"},
	  "enact": {"*": "echo {{omen}} > ` + hall + `/` + name + more + `"}}`
}

func quarrel(observance string, subjects ...string) string {
	return `{"pattern": "Mark II", "aspects": ["one", "two"],
	  "observances": [{"name": "after", "designation": "incantation", "words": "` + observance + `"}],
	  "subjects": [` + strings.Join(subjects, ",") + `]}`
}

func reversions(o *invocation.Outcome) map[string]bool {
	told := map[string]bool{}
	for _, r := range o.Reversions {
		told[r.Subject+r.Observance] = r.Heresy == nil
	}
	return told
}

// Everything an observance undid is restored, not only the first found.
func TestHold_EverySubjectUndoneIsRestored(t *testing.T) {
	fx := newFixture(t)
	for _, n := range []string{"a", "b"} {
		fx.vessel(n, "one\n")
	}
	fx.vessel("c", "two\n")
	c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
	fx.rite("quarrel", quarrel("echo two | tee "+fx.data+"/a "+fx.data+"/b", kept(fx.data, "a", ""), kept(fx.data, "b", ""), c))
	res, err := invoke(t, fx, "quarrel", "one", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || res.Outcome.Fell.Subject != "a" {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	for n, want := range map[string]string{"a": "one\n", "b": "one\n", "c": "two\n"} {
		if got := fx.read(filepath.Join(fx.data, n)); got != want {
			t.Errorf("%s shows %q, want %q", n, got, want)
		}
		if k := res.Outcome.Known[n].Omen; k != strings.TrimSpace(want) {
			t.Errorf("%s is known to show %q, want %q", n, k, want)
		}
	}
}

// A restoration that sways another subject is followed by that one's.
func TestHold_WhatARestorationSwaysIsRestoredToo(t *testing.T) {
	fx, rig := enlisted(t)
	rig.Set("brings", "")
	rig.Set("mute-2B", "on")
	fx.vessel("c", "two\n")
	c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
	fx.rite("quarrel", quarrel("echo C > "+rig.Hall+"/scene",
		`{"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"one": "on", "two": "off"}}`,
		`{"name": "scene", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"], "omens": {"one": "A", "two": "B"}}`, c))
	res, err := invoke(t, fx, "quarrel", "one", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || rig.Get("scene") != "A" || rig.Get("mute-2B") != "on" {
		t.Errorf("%+v, %v; scene %s, mute %s", res.Outcome, err, rig.Get("scene"), rig.Get("mute-2B"))
	}
}

// An incantation that sways subjects, and its reversion, leave nothing
// changed after a fall.
func TestHold_WhatAnIncantationSwayedIsRestored(t *testing.T) {
	fx, rig := enlisted(t)
	rig.Set("brings", "")
	rig.Set("mute-1A", "on") // idle
	fx.rite("onward", `{"pattern": "Mark II", "aspects": ["one", "two"], "observances": [
	    {"name": "next", "designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"],
	     "reversion": "`+rig.Binary+` preset enact 2"},
	    {"name": "fall", "designation": "incantation", "words": "exit 1"}],
	  "subjects": [
	    {"name": "idle", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "1A"], "omens": {"one": "on", "two": "off"}},
	    {"name": "set", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"one": "on", "two": "off"},
	     "introit": ["next"], "recessional": ["fall"]}]}`)
	res, err := invoke(t, fx, "onward", "one", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if p, a, b := rig.Get("preset"), rig.Get("mute-1A"), rig.Get("mute-2B"); p != "2" || a != "on" || b != "off" {
		t.Errorf("preset %s, mutes %s %s; want 2, on, off", p, a, b)
	}
}

// What another scene held is given back in that scene: each reversion is
// spoken where its subject was set, before what sways it is restored.
func TestSway_AReversionUndoesEachWhereItWasSet(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("show", strings.Replace(show("true"), `"recessional": ["last"]`, `"purpose": "p"`, 1))
	fx.rite("show", `{"pattern": "Mark II", "aspects": ["live", "idle"],
	  "observances": [{"name": "fall", "designation": "incantation", "words": "exit 1"}],
	  "subjects": [
	    {"name": "scene", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["scene"], "omens": {"live": "B", "idle": "A"}},
	    {"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}, "recessional": ["fall"]}]}`)
	if res, err := invoke(t, fx, "show", "live", false); err != nil || res.Outcome.Verdict != invocation.Reverted {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if got := enacts(rig); !slices.Equal(got, []string{"scene enact B", "mute enact 2B on", "mute enact 2B off", "scene enact A"}) {
		t.Errorf("bidden %q", got)
	}
}

// A subject that could be read only once another was set is given back what
// it showed then, and is no fault of the restoration afterwards.
func TestSway_ASubjectOfAnotherPresetIsNotMourned(t *testing.T) {
	fx, rig := enlisted(t)
	os.Remove(filepath.Join(rig.Hall, "mute-2B"))
	rig.Set("lends", "") // preset 5 alone has the row 2B
	fx.rite("show", strings.Replace(show("true"), `"recessional": ["last"]`, `"purpose": "p"`, 1))
	fx.rite("show", `{"pattern": "Mark II", "aspects": ["live", "idle"],
	  "observances": [{"name": "fall", "designation": "incantation", "words": "exit 1"}],
	  "subjects": [
	    {"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}, "recessional": ["fall"]},
	    {"name": "preset", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["preset"], "omens": {"live": "5", "idle": "2"}}]}`)
	res, err := invoke(t, fx, "show", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || rig.Get("preset") != "2" {
		t.Errorf("%+v, %v; preset %s", res.Outcome, err, rig.Get("preset"))
	}
	if got := enacts(rig); !slices.Equal(got, []string{"preset enact 5", "mute enact 2B on", "mute enact 2B off", "preset enact 2"}) {
		t.Errorf("bidden %q", got)
	}
}

// A swayed subject that shows its omen when its turn comes is not set.
func TestSway_WhatIsRightAtItsTurnIsNotSet(t *testing.T) {
	fx, rig := enlisted(t)
	rig.Set("scene", "B")
	fx.rite("show", show("true"))
	res, err := invoke(t, fx, "show", "live", false)
	if err != nil || res.Outcome.Verdict != invocation.Triumph || !slices.Equal(res.Outcome.Changed, []string{"preset", "microphone"}) {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if got := enacts(rig); !slices.Equal(got, []string{"preset enact 5", "mute enact 2B on"}) {
		t.Errorf("bidden %q", got)
	}
}

// A rite may end by letting go of its device: what cannot be read any more
// was proven when it was set.
func TestHold_ASubjectOutOfReachAtTheEndIsNoFall(t *testing.T) {
	fx, rig := enlisted(t)
	fx.rite("leave", `{"pattern": "Mark II", "aspects": ["away", "here"], "subjects": [
	  {"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"away": "on", "here": "off"}},
	  {"name": "device", "designation": "machine-spirit", "auspex": {"scan": "cat `+fx.data+`/device || true"}, "enact": {"*": "echo {{omen}} > `+fx.data+`/device; mv `+rig.Hall+`/mute-2B `+fx.data+`/"}}]}`)
	res, err := invoke(t, fx, "leave", "away", false)
	if err != nil || res.Outcome.Verdict != invocation.Triumph {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if k, ok := res.Outcome.Known["microphone"]; ok {
		t.Errorf("what cannot be read is known to show %q", k.Omen)
	}
}

// Trials that hold for both omens name none; the subject is restored to the
// aspect it fitted nonetheless.
func TestHold_ASubjectOfSeveralOmensIsRestored(t *testing.T) {
	fx := newFixture(t)
	fx.vessel("a", "both\n")
	fx.vessel("c", "two\n")
	c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
	fx.rite("quarrel", quarrel("echo two > "+fx.data+"/a",
		`{"name": "a", "designation": "machine-spirit", "auspex": {"trials": {"one": "grep -q 'one\\|both' `+fx.data+`/a", "two": "grep -q 'two\\|both' `+fx.data+`/a"}},
		  "enact": {"*": "echo both > `+fx.data+`/a"}}`, c))
	res, err := invoke(t, fx, "quarrel", "one", false)
	if err != nil || res.Outcome.Verdict != invocation.Reverted || !reversions(res.Outcome)["a"] || fx.read(filepath.Join(fx.data, "a")) != "both\n" {
		t.Errorf("%+v, %v; a shows %q", res.Outcome, err, fx.read(filepath.Join(fx.data, "a")))
	}
}

// A vessel another step overwrote is a fall: one this invocation wrote is
// restored, and one it never wrote is told to be beyond restoring.
func TestHold_AVesselOverwrittenIsAFall(t *testing.T) {
	for _, tc := range []struct {
		before  string
		verdict invocation.Verdict
		zeal    string
	}{{"two", invocation.Reverted, "true"}, {"one", invocation.Faltered, "true"}, {"two", invocation.Reverted, "false"}, {"one", invocation.Faltered, "false"}} {
		before, verdict := tc.before, tc.verdict
		fx := newFixture(t)
		v := fx.vessel("v.conf", before)
		fx.vessel("c", "two\n")
		c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
		fx.rite("quarrel", quarrel("echo drift > "+v, `{"name": "v", "designation": "transcription", "vessel": "`+v+`", "omens": {"*": "{{aspect}}"}, "zeal": `+tc.zeal+`}`, c))
		res, err := invoke(t, fx, "quarrel", "one", false)
		if err != nil || res.Outcome.Verdict != verdict || res.Outcome.Fell.Subject != "v" {
			t.Errorf("v held %s: %+v, %v", before, res.Outcome, err)
		}
		if got := fx.read(v); verdict == invocation.Reverted && got != before {
			t.Errorf("v holds %q, want %q", got, before)
		}
	}
}

// The machine-spirits are read together at the end.
func TestHold_ReadsTogether(t *testing.T) {
	fx := newFixture(t)
	var subjects []string
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		fx.vessel(n, "one\n")
		subjects = append(subjects, strings.Replace(kept(fx.data, n, ""), "cat ", "sleep 0.3; cat ", 1))
	}
	fx.vessel("z", "two\n")
	fx.rite("many", quarrel("true", append(subjects, kept(fx.data, "z", ""))...))
	start := time.Now()
	if res, err := invoke(t, fx, "many", "one", false); err != nil || res.Outcome.Verdict != invocation.Triumph {
		t.Fatalf("%+v, %v", res.Outcome, err)
	}
	if took := time.Since(start); took > 1400*time.Millisecond {
		t.Errorf("six readings of 0.3s, before and after, took %v", took)
	}
}

// A transcription and a sanctum kept in its vessel work together, as ever.
func TestHold_ASanctumInATranscribedVesselIsNoQuarrel(t *testing.T) {
	fx := newFixture(t)
	v := filepath.Join(fx.data, "v.conf")
	fx.rite("base", `{"pattern": "Mark II", "aspects": ["one", "two"], "subjects": [
	  {"name": "base", "designation": "transcription", "vessel": "`+v+`", "omens": {"*": "base {{aspect}}\n"}, "zeal": true},
	  {"name": "part", "designation": "sanctum", "vessel": "`+v+`", "omens": {"*": "part {{aspect}}"}}]}`)
	for _, aspect := range []string{"one", "two"} {
		if res, err := invoke(t, fx, "base", aspect, false); err != nil || res.Outcome.Verdict != invocation.Triumph {
			t.Errorf("%s: %+v, %v", aspect, res.Outcome, err)
		}
	}
	if got := fx.read(v); !strings.Contains(got, "base two") || !strings.Contains(got, "part two") {
		t.Errorf("the vessel holds %q", got)
	}
}

// What can't be known or mended after a fall is told, never hidden.
func TestHold_WhatCannotBeMendedIsTold(t *testing.T) {
	for name, tc := range map[string]struct{ harm, want string }{
		"read no more":    {"rm $A", "can be read no more"},
		"undeclared omen": {"echo three > $A", "no enact words are written"},
	} {
		fx := newFixture(t)
		a := fx.vessel("a", "one\n")
		if name == "undeclared omen" {
			fx.vessel("a", "odd\n")
		}
		fx.vessel("c", "two\n")
		c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
		fx.rite("quarrel", quarrel(strings.ReplaceAll(tc.harm, "$A", a)+"; exit 1", c, kept(fx.data, "a", "")))
		res, err := invoke(t, fx, "quarrel", "one", false)
		if err != nil || res.Outcome.Verdict != invocation.Faltered {
			t.Errorf("%s: %+v, %v", name, res.Outcome, err)
			continue
		}
		i := slices.IndexFunc(res.Outcome.Reversions, func(r invocation.Reversion) bool { return r.Subject == "a" })
		if i < 0 || !strings.Contains(res.Outcome.Reversions[i].Heresy.Error(), tc.want) {
			t.Errorf("%s: %+v", name, res.Outcome.Reversions)
		}
	}
	// A changing vessel whose turn never came.
	fx := newFixture(t)
	v := fx.vessel("v.conf", "two")
	fx.vessel("c", "two\n")
	c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
	fx.rite("quarrel", quarrel("echo harm > "+v+"; exit 1", c, `{"name": "v", "designation": "transcription", "vessel": "`+v+`", "omens": {"*": "{{aspect}}"}, "zeal": true}`))
	if res, err := invoke(t, fx, "quarrel", "one", false); err != nil || res.Outcome.Verdict != invocation.Faltered {
		t.Errorf("a vessel whose turn never came: %+v, %v", res.Outcome, err)
	}
}

// A restoration that undoes another is told.
func TestHold_RestorationsThatQuarrelAreTold(t *testing.T) {
	fx := newFixture(t)
	fx.vessel("a", "one\n")
	fx.vessel("b", "one\n")
	fx.vessel("c", "two\n")
	c := strings.Replace(kept(fx.data, "c", ""), `"enact"`, `"recessional": ["after"], "enact"`, 1)
	fx.rite("quarrel", quarrel("echo two | tee "+fx.data+"/a "+fx.data+"/b", kept(fx.data, "a", ""), kept(fx.data, "b", "; echo two > "+fx.data+"/a"), c))
	if res, err := invoke(t, fx, "quarrel", "one", false); err != nil || res.Outcome.Verdict != invocation.Faltered || reversions(res.Outcome)["a"] {
		t.Errorf("%+v, %v", res.Outcome, err)
	}
}

// A connection that opens and closes the way is an observance of what needs
// it, and serves both directions.
// A subject that falls silent is noted, unless the rite itself let go of it.
func TestHold_ASubjectReadNoMoreIsNoted(t *testing.T) {
	away := `{"designation": "incantation", "words": "rm HALL/mute-2B", "name": "cut"}`
	for name, tc := range map[string]struct {
		observances, mute, level string
		unseen                   []string
	}{
		"by another's observance": {away, ``, `, "recessional": ["cut"]`, []string{"mute"}},
		"by its own recessional":  {away, `, "recessional": ["cut"]`, ``, nil},
		"by its lexmechanic": {away + `, {"name": "pulse", "designation": "incantation", "lexmechanic": "rig", "spirit": ["pulse", "enact", "x"]}`,
			``, `, "recessional": ["cut", "pulse"]`, nil},
		"not at all": {away, ``, ``, nil},
	} {
		t.Run(name, func(t *testing.T) {
			fx, rig := enlisted(t)
			fx.rite("desk", `{"pattern": "Mark II", "aspects": ["live", "idle"], "observances": [`+strings.ReplaceAll(tc.observances, "HALL", rig.Hall)+`],
			  "subjects": [
			    {"name": "mute", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}`+tc.mute+`},
			    {"name": "level", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["level"], "omens": {"live": "1", "idle": "0"}`+tc.level+`}]}`)
			res, err := invoke(t, fx, "desk", "live", false)
			if err != nil || res.Outcome.Verdict != invocation.Triumph || !slices.Equal(res.Outcome.Unseen, tc.unseen) {
				t.Errorf("%+v, %v; want unseen %q", res.Outcome, err, tc.unseen)
			}
		})
	}
}

func TestHold_AConnectionAsObservancesServesBothAspects(t *testing.T) {
	fx, rig := enlisted(t)
	way := "test ! -e " + rig.Hall + "/away-2B || mv " + rig.Hall + "/away-2B " + rig.Hall + "/mute-2B"
	fx.rite("desk", `{"pattern": "Mark II", "aspects": ["away", "here"], "observances": [
	    {"name": "open", "designation": "incantation", "words": "`+way+`"},
	    {"name": "close", "designation": "incantation", "to": ["away"], "words": "mv `+rig.Hall+`/mute-2B `+rig.Hall+`/away-2B"}],
	  "subjects": [{"name": "microphone", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"],
	    "omens": {"away": "on", "here": "off"}, "introit": ["open"], "recessional": ["close"]}]}`)
	for _, step := range [][3]string{{"away", "away-2B", "on"}, {"away", "away-2B", "on"}, {"here", "mute-2B", "off"}, {"away", "away-2B", "on"}} {
		res, err := invoke(t, fx, "desk", step[0], false)
		if err != nil || res.Outcome.Verdict != invocation.Triumph || rig.Get(step[1]) != step[2] {
			t.Errorf("into %s: %+v, %v", step[0], res.Outcome, err)
		}
	}
}
