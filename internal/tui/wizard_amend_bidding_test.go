package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// onSubject opens the first subject of the rite name, written in scripture,
// for amendment.
func (h *harness) onSubject(name, scripture string) {
	h.t.Helper()
	h.writeRite(name, scripture)
	h.keys("r", "/")
	h.typeText(name)
	h.keys("enter", "e")
	var seen strings.Builder
	h.throughSubject("The subjects of the rite", &seen)
	h.keys("enter")
}

// sealed seals the rite from the list of its subjects.
func (h *harness) sealed(name string) *librarium.Rite {
	h.t.Helper()
	h.keys("tab", "tab")
	h.mustShow("is pure")
	h.keys("enter")
	return h.loadRite(name)
}

func subject(name, lex, spirit, omens string) string {
	return `{"pattern": "Mark II", "aspects": ["a", "b"], "subjects": [
	  {"name": "` + name + `", "designation": "machine-spirit", "lexmechanic": "` + lex + `", "spirit": ` + spirit + `, "omens": ` + omens + `}]}`
}

// Passing by a field, by whichever key, never rewrites what it held, though
// the lexmechanic offers words much like it.
func TestWizard_PassingByRewritesNothing(t *testing.T) {
	for _, key := range []string{"tab", "enter"} {
		h, _ := withRig(t)
		h.onSubject("wet", subject("x", "rig", `["block", "2B"]`, `{"a": "we", "b": "dr"}`))
		before := *h.loadRite("wet")
		h.answers()
		for range 4 {
			h.keys(key)
			h.answers()
		}
		h.keys("ctrl+s", "ctrl+s")
		h.answers()
		h.keys(key, key, "ctrl+s")
		if after := h.sealed("wet"); !after.Equal(&before) {
			t.Errorf("%s rewrote it:\n%+v\n%+v", key, after, before)
		}
	}
}

// What is typed stands, when it is spelled so or chosen so.
func TestWizard_AWordTypedIsNotReplacedByOneLikeIt(t *testing.T) {
	for _, tc := range []struct {
		cells, typed string
		keys         []string
		want         string
	}{
		{"lead\nLead", "Lead", []string{"enter"}, "Lead"},
		{"bass-2", "bass", []string{"down", "enter"}, "bass"}, // "as typed"
		{"bass-2", "bass", []string{"enter"}, "bass-2"},
		{"bass-2", "2", []string{"enter", "enter"}, "2"}, // told once that it is not offered
		{"1A/3", "1a", []string{"enter"}, "1A/3"},
		{"1A/3\n1A/4", "1a", []string{"down", "tab"}, "1A/4"},
	} {
		h, rig := withRig(t)
		rig.Set("cells", tc.cells)
		h.onRite("stage")
		h.keys("a", "5", "enter")
		h.typeText("block")
		h.keys("enter")
		h.answers()
		h.typeText(tc.typed)
		h.keys(tc.keys...)
		if got := h.m.screen.(*wizard).form.get("op:0"); got != tc.want {
			t.Errorf("%q of %q by %q became %q, want %q", tc.typed, tc.cells, tc.keys, got, tc.want)
		}
	}
}

// ctrl+s takes what was walked to, and does not seal unasked what the
// lexmechanic does not offer.
func TestWizard_SealingAPageTakesWhatWasChosen(t *testing.T) {
	h, _ := withRig(t)
	h.onSubject("scenes", subject("scene", "rig", `["scene"]`, `{"a": "A", "b": "C"}`))
	h.keys("ctrl+s", "ctrl+s")
	h.answers()
	h.keys("down", "ctrl+s")
	if got, _ := h.sealed("scenes").Subjects[0].Matter.(*librarium.MachineSpirit).Omens.For("a"); got != "B" {
		t.Errorf("a shows %q", got)
	}

	h, _ = withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.keys("down", "down", "down", "down", "ctrl+s") // block, which asks for a cell
	h.mustShow("Cell of block")
	h.keys("tab")
	h.answers()
	for h.m.screen.(*wizard).form.fields[h.m.screen.(*wizard).form.focus].key != "op:0" {
		h.keys("tab")
	}
	h.typeText("1a")
	h.keys("ctrl+s")
	h.mustShow(`it offers no "1a"`)
	h.keys("ctrl+s")
	h.mustShow("It bids rig block 1a")
}

// What is written where the scripture held nothing is an amendment.
func TestWizard_WhatWasLackingIsWritten(t *testing.T) {
	h, _ := withRig(t)
	h.onSubject("short", subject("x", "rig", `["mute"]`, `{"a": "on", "b": "off"}`))
	h.mustShow("no longer fits what is enlisted")
	h.focusOn("op:0")
	h.typeText("2B")
	h.mustNotShow("no longer fits")
	h.keys("ctrl+s")
	h.mustShow("It bids rig mute 2B")
	h.keys("ctrl+s", "ctrl+s")
	if got := h.sealed("short").Subjects[0].Matter.(*librarium.MachineSpirit).Bidding.String(); got != "rig mute 2B" {
		t.Errorf("it bids %s", got)
	}
}

// Enlisted elsewhere while the page stands, its words are told apart anew.
func TestWizard_EnlistedWhileThePageStands(t *testing.T) {
	h, rig := withRig(t)
	file := filepath.Join(rig.State, "lexmechanics", "rig.json")
	if err := os.Rename(file, file+".away"); err != nil {
		t.Fatal(err)
	}
	h.onSubject("late", subject("x", "rig", `["mute", "2B"]`, `{"a": "on", "b": "off"}`))
	h.mustShow("It is not enlisted")
	if err := os.Rename(file+".away", file); err != nil {
		t.Fatal(err)
	}
	h.keys("ctrl+r")
	h.mustShow("Row of mute")
	h.mustNotShow("Further words")
	h.focusOn("op:0")
	h.keys("ctrl+u")
	h.typeText("1A")
	h.keys("ctrl+s")
	h.mustShow("It bids rig mute 1A")
	h.mustNotShow("1A 2B")
}

// The device that came back tells more than it did.
func TestWizard_WhatWasToldInPartIsAskedAgain(t *testing.T) {
	h, rig := withRig(t)
	rig.Set("cells", "drive\tan alias")
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("block")
	h.keys("enter")
	h.answers()
	h.mustShow("drive")
	h.typeText("1a")
	rig.Set("cells", "drive\tan alias\n1B/1\treverb")
	h.keys("ctrl+r")
	h.answers()
	h.keys("ctrl+s")
	h.mustShow(`it offers no "1a"`) // it is still known to be typed
	h.keys("ctrl+u")
	h.mustShow("1B/1", "reverb")
}

// An operand in brackets may be left out.
func TestWizard_AnOptionalWordMayBeLeftOut(t *testing.T) {
	h, _ := withRig(t)
	h.keys("n")
	h.typeText("advance")
	h.keys("tab", "tab", "space", "ctrl+s")
	for _, n := range []string{"", "3"} {
		h.keys("a", "3", "enter")
		h.typeText("preset")
		h.keys("enter")
		h.typeText("skip")
		h.keys("enter")
		h.mustShow("Optional. A number at least 1")
		h.typeText(n)
		h.keys("ctrl+s")
	}
	h.mustShow("rig preset skip", "rig preset skip 3")
	h.keys("enter") // amended, it is found fit
	h.mustNotShow("no longer fits")
}

// Left out, it must not let a word after it take its place.
func TestWizard_AWordTakesNoOthersPlace(t *testing.T) {
	h, _ := withRig(t)
	h.keys("n")
	h.typeText("advance")
	h.keys("tab", "tab", "space", "ctrl+s", "a", "3", "enter")
	h.typeText("preset")
	h.keys("enter")
	h.typeText("mark")
	h.keys("enter")
	h.focusOn("more")
	h.typeText("lead")
	h.keys("ctrl+s")
	h.mustShow("it must be spoken before the word that follows it")
	h.typeText("2")
	h.keys("ctrl+s")
	h.mustShow("rig preset mark 2 lead")
}

// The omens of another machine-spirit are judged, and told at once.
func TestWizard_OmensOfAnotherSpiritAreJudged(t *testing.T) {
	h, _ := withRig(t)
	h.onSubject("turn", subject("x", "rig", `["mute", "2B"]`, `{"a": "on", "b": "off"}`))
	h.focusOn("spirit")
	h.keys("ctrl+u")
	h.typeText("scene")
	h.keys("enter", "ctrl+s", "ctrl+s")
	h.mustShow("It does not fit what is bidden")
	h.keys("ctrl+s")
	h.mustShow(`Omen of aspect "a"`, `it cannot be "on"`)
}

// Each lexmechanic is asked for itself.
func TestWizard_AnotherLexmechanicIsAskedAnew(t *testing.T) {
	h, rig := withRig(t)
	rig.Rename("rog")
	h.onRite("stage")
	h.keys("a", "5")
	h.typeText("rig")
	h.keys("enter")
	h.typeText("block")
	h.keys("enter")
	h.answers()
	h.mustShow("reverb")
	rig.Heard()
	rig.Set("cells", "4D/1\tthe other")
	h.keys("shift+tab", "shift+tab", "ctrl+u")
	h.typeText("rog")
	h.keys("enter")
	h.typeText("block")
	h.keys("enter")
	h.answers()
	h.mustShow("4D/1", "the other")
	h.mustNotShow("reverb")
}

// An answer that comes once its page was closed is shown nowhere.
func TestWizard_ALateAnswerIsNotHeeded(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	w := h.m.screen.(*wizard)
	old := &answer{}
	w.bid.asked["x"] = old
	h.keys("esc", "a", "5", "enter")
	h.typeText("block")
	h.keys("enter")
	h.send(answeredMsg{to: old, answer: answer{done: true, shows: "late"}})
	for _, a := range w.bid.asked {
		if a.shows == "late" {
			t.Error("a late answer was heeded")
		}
	}
}

// A lexmechanic that is not enlisted is written in full, also when it takes
// the place of one that is.
func TestWizard_AnUnenlistedLexmechanicIsWrittenInFull(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "ctrl+u")
	h.typeText("distant")
	h.mustShow("It is not enlisted", "Spirit, one word per line", `speak "distant lex enlist"`)
	h.keys("ctrl+s")
	h.mustShow("name at least a machine-spirit")
	h.typeText("dial")
	h.keys("ctrl+s")
	h.mustShow("It bids distant dial")
}

// A name held within an enlisted one is not taken for it.
func TestWizard_ANameWithinAnotherIsItsOwn(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "ctrl+u")
	h.typeText("ig")
	h.keys("enter")
	if got := h.m.screen.(*wizard).form.get("lexmechanic"); got != "ig" {
		t.Errorf("it became %q", got)
	}
}

// Words that no line can show are kept as they were written.
func TestWizard_WordsNoLineCanShowAreKept(t *testing.T) {
	for _, scripture := range []string{
		subject("x", "distant", `["say", "two\\nlines", " x "]`, `{"a": "on", "b": "off"}`),
		subject("x", "rig", `["block", " 2B/8 "]`, `{"a": " wet ", "*": " {{aspect}} "}`),
	} {
		h, _ := withRig(t)
		h.onSubject("odd", scripture)
		before := *h.loadRite("odd")
		h.answers()
		h.keys("ctrl+s")
		h.focusOn("purpose")
		h.typeText("Kept")
		for range 3 {
			if h.m.screen.(*wizard).form != nil {
				h.keys("ctrl+s")
			}
		}
		after := h.sealed("odd")
		a, b := after.Subjects[0], before.Subjects[0]
		if a.Purpose != "Kept" || !slices.Equal(a.Matter.(*librarium.MachineSpirit).Bidding.Spirit, b.Matter.(*librarium.MachineSpirit).Bidding.Spirit) ||
			!slices.Equal(a.Matter.(*librarium.MachineSpirit).Omens.Entries(), b.Matter.(*librarium.MachineSpirit).Omens.Entries()) {
			t.Errorf("altered:\n%+v\n%+v", a.Matter, b.Matter)
		}
	}
}

// A subject the lexmechanic knows no longer may be amended otherwise.
func TestWizard_WhatIsKnownNoLongerIsKept(t *testing.T) {
	for _, spirit := range []string{`["gone", "3"]`, `["dirty"]`, `["scene", "2"]`, `["mute", "9Z"]`} {
		h, _ := withRig(t)
		h.onSubject("old", subject("x", "rig", spirit, `{"a": "1", "b": "2"}`))
		before := h.loadRite("old").Subjects[0].Matter.(*librarium.MachineSpirit)
		h.mustShow("no longer fits what is enlisted")
		h.keys("ctrl+s")
		h.focusOn("purpose")
		h.typeText("Kept")
		h.keys("ctrl+s", "ctrl+s")
		h.mustShow("The subjects of the rite")
		after := h.m.screen.(*wizard).d.toRite("x").Subjects[0]
		h.keys("tab", "tab")
		h.mustShow("Heresy detected") // the seal tells what is to be amended
		if got := after.Matter.(*librarium.MachineSpirit); after.Purpose != "Kept" || !slices.Equal(got.Bidding.Spirit, before.Bidding.Spirit) ||
			!slices.Equal(got.Omens.Entries(), before.Omens.Entries()) {
			t.Errorf("%s became %v %v", spirit, got.Bidding, got.Omens.Entries())
		}
	}
}

// What could not be told is asked again at a key.
func TestWizard_WhatFellIsAskedAgain(t *testing.T) {
	h, rig := withRig(t)
	rig.Set("lost", "")
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("block")
	h.keys("enter")
	h.answers()
	h.mustShow("could not be asked: rig: no device", "ctrl+r asks again")
	if err := os.Remove(filepath.Join(rig.Hall, "lost")); err != nil {
		t.Fatal(err)
	}
	h.keys("ctrl+r")
	h.answers()
	h.mustShow("2B/8", "reverb")
}

// Enlisted anew while another page is shown, it is asked there.
func TestWizard_EnlistedAnewOnAnotherPage(t *testing.T) {
	h, rig := withRig(t)
	h.onSubject("wet", subject("x", "rig", `["block", "2B/8"]`, `{"a": "wet", "b": "dry"}`))
	rig.Alter()
	h.keys("ctrl+r", "ctrl+r", "ctrl+s", "ctrl+s")
	h.mustShow(`Omen of aspect "a"`)
	for {
		if _, ok := h.next().(enlistedMsg); ok {
			break
		}
	}
	h.mustShow("is enlisted anew")
	h.answers()
	h.mustShow("shown now")
	if err := h.m.screen.(*wizard).lexmechanic().Proven(); err != nil {
		t.Error(err)
	}
}

// The name proposed follows what is bidden until it is amended.
func TestWizard_TheNameProposedFollows(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("mute")
	h.keys("enter", "enter", "ctrl+s")
	h.mustShow("mute-1A")
	h.keys("esc")
	h.focusOn("spirit")
	h.keys("ctrl+u")
	h.typeText("scene")
	h.keys("enter", "ctrl+s")
	if got := h.m.screen.(*wizard).form.get("name"); got != "scene" {
		t.Errorf("proposed %q", got)
	}
	h.keys("ctrl+u")
	h.typeText("mine")
	h.keys("ctrl+s", "esc", "esc")
	h.focusOn("spirit")
	h.keys("ctrl+u")
	h.typeText("level")
	h.keys("enter", "ctrl+s")
	if got := h.m.screen.(*wizard).form.get("name"); got != "mine" {
		t.Errorf("the name became %q", got)
	}
}

// Not every key typed awakens the lexmechanic.
func TestWizard_NothingIsAskedOfAWordHalfWritten(t *testing.T) {
	h, rig := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("block")
	h.keys("enter")
	h.answers()
	rig.Heard()
	h.typeText("1A/")
	if heard := rig.Heard(); heard != nil {
		t.Errorf("asked %q", heard)
	}
}

// What is being written is seen in every viewscreen the cogitator draws upon.
func TestWizard_TheFieldWrittenIsSeenInASmallViewscreen(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 16}, {50, 12}} {
		h, _ := withRig(t)
		h.onRite("stage")
		h.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		h.keys("a", "5", "enter")
		h.mustShow("▸ Machine-spirit", "▸ scene")
		h.keys("down", "enter")
		h.mustShow("▸ Row of mute", "▸ 1A")
	}
}

func TestLexmechanics_WhatCannotBeReadIsTold(t *testing.T) {
	h, rig := withRig(t)
	if err := os.WriteFile(filepath.Join(rig.State, "lexmechanics", "rig.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.keys("L")
	h.mustShow("the enlistment of the lexmechanic \"rig\"", "bid it enlist anew")
	h.keys("esc")
	h.onRite("stage")
	h.keys("a", "5")
	h.mustShow("the enlistment of the lexmechanic \"rig\"")
}
