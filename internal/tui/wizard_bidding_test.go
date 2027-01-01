package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// withRig is a harness whose servitor knows the lexmechanic rig.
func withRig(t *testing.T) (*harness, *lexmechanicatest.Rig) {
	t.Helper()
	h, rig := newHarness(t), lexmechanicatest.New(t)
	t.Setenv("SERVITOR_STATE", rig.State)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 60})
	return h, rig
}

// answers delivers what the lexmechanic is still to say.
func (h *harness) answers() {
	h.t.Helper()
	w := h.m.screen.(*wizard)
	for range 20 {
		waiting := false
		for _, a := range w.bid.asked {
			waiting = waiting || !a.done
		}
		if !waiting {
			return
		}
		h.next()
	}
	h.t.Fatal("the lexmechanic is asked without end")
}

// onRite begins a rite of the aspects live and idle, and turns to its
// subjects.
func (h *harness) onRite(name string) {
	h.keys("n")
	h.typeText(name)
	h.focusOn("aspects")
	h.keys("ctrl+u")
	h.typeText("live, idle")
	h.keys("ctrl+s")
	h.mustShow("The subjects of the rite " + name)
}

// A subject is written by choosing alone: what the rig knows is offered,
// narrowed as it is typed, and marked with what it shows now.
func TestWizard_ASubjectOfALexmechanicIsWrittenByChoosing(t *testing.T) {
	h, rig := withRig(t)
	h.onRite("stage")
	h.keys("a")
	h.mustShow("5 ✣ lexmechanic", "bid a program that knows its own device")
	h.keys("5")
	h.mustShow("New subject", "✣ lexmechanic", "A rig", "Machine-spirit")
	h.keys("enter") // rig, the only one enlisted
	h.mustShow("The scene", "The mute of a row", "The preset")
	h.mustNotShow("Whether anything is unsaved") // it can only be read
	h.typeText("mu")
	h.mustNotShow("The preset")
	h.keys("enter")
	h.mustShow("Row of mute", "1A", "2B")
	h.keys("down", "enter") // 2B
	h.answers()
	h.mustShow("Consent beforehand", `It shows "off" now.`)
	h.keys("ctrl+s")
	h.mustShow("Name of the subject", "mute-2B", "It bids rig mute 2B")
	h.mustNotShow("Exalted subject")
	h.keys("ctrl+s")
	h.mustShow(`Omen of aspect "live"`, "shown now")
	h.typeText("on")
	h.keys("enter", "up", "enter", "ctrl+s") // the last offered is off
	h.mustShow("The subjects of the rite stage", "mute-2B", "rig mute 2B")

	// Another, found by what is said of it, its words offered by the rig.
	h.keys("a", "5", "enter")
	h.typeText("wet")
	h.keys("down", "enter")
	h.answers()
	h.mustShow("Cell of block", "2B/8", "reverb", "1A/3", "the drive")
	h.typeText("1a")
	h.keys("enter")
	h.answers()
	h.mustShow(`It shows "dry" now.`)
	h.keys("space") // consent beforehand
	h.keys("ctrl+s")
	h.mustShow("block-1A-3")
	h.keys("ctrl+s")
	h.answers()
	h.mustShow("What rig block 1A/3 shall show", "dry", "wet")
	h.typeText("we")
	h.keys("enter", "down", "enter", "ctrl+s")
	h.keys("tab", "tab")
	h.mustShow("is pure", `"lexmechanic": "rig"`)
	h.keys("enter")
	h.mustShow("The rite stage is consecrated")

	r := h.loadRite("stage")
	mute, block := r.Subjects[0].Matter.(*librarium.MachineSpirit), r.Subjects[1].Matter.(*librarium.MachineSpirit)
	if mute.Bidding.String() != "rig mute 2B" || mute.Bidding.Consent || block.Bidding.String() != "rig block 1A/3" || !block.Bidding.Consent {
		t.Errorf("bidden %v %v", mute.Bidding, block.Bidding)
	}
	for aspect, want := range map[string]string{"live": "on", "idle": "off"} {
		if got, _ := mute.Omens.For(aspect); got != want {
			t.Errorf("omen of %s: %q", aspect, got)
		}
	}
	if slices.ContainsFunc(rig.Heard(), func(s string) bool { return strings.Contains(s, " enact") && !strings.HasPrefix(s, "__complete") }) {
		t.Error("the wizard enacted something")
	}
}

// What is wrong is told at its field, and nothing wrong goes onward.
func TestWizard_WhatALexmechanicDoesNotKnowIsRefusedAtOnce(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("zzz")
	h.keys("enter")
	h.mustShow(`it knows no machine-spirit "zzz"`)
	h.keys("ctrl+u")
	h.typeText("level")
	h.keys("enter", "ctrl+s", "ctrl+s")
	h.mustShow("A number from -1 to 1")
	h.typeText("3")
	h.keys("enter")
	h.mustShow("lies beyond its bounds (from -1 to 1)")
	h.keys("ctrl+u")
	h.typeText("0.25") // typed as it is, though 0.5 is offered as shown now
	h.keys("enter")
	h.mustNotShow("lies beyond")
	if got := h.m.screen.(*wizard).form.get("omen:live"); got != "0.25" {
		t.Errorf("the number became %q", got)
	}
}

// An edict bids an incantation, or an enact with what it takes.
func TestWizard_AnEdictBidsIncantations(t *testing.T) {
	h, _ := withRig(t)
	h.keys("n")
	h.typeText("advance")
	h.keys("tab", "tab", "space", "ctrl+s", "a", "3", "enter")
	h.mustShow("New verse", "✣ lexmechanic", "Machine-spirit")
	h.typeText("preset")
	h.keys("enter")
	h.mustShow("Incantation", "next", "The next preset", "enact")
	h.typeText("nex")
	h.keys("enter", "ctrl+s")
	h.mustShow("rig preset next")
	h.keys("a", "3", "enter")
	h.typeText("mute")
	h.keys("enter")
	h.typeText("en")
	h.keys("enter")
	h.typeText("1A")
	h.keys("enter")
	h.answers()
	h.mustShow("Omen of mute", "shown now")
	h.typeText("on")
	h.keys("enter", "tab", "space", "ctrl+s") // further rites
	h.mustShow("Patience")
	h.keys("ctrl+s")
	h.mustShow("Reversion")
	h.typeText("echo undone")
	h.keys("ctrl+s", "tab")
	h.mustShow("is pure")
	h.keys("enter")
	r := h.loadRite("advance")
	for i, want := range []string{"rig preset next", "rig mute enact 1A on"} {
		if in := r.Liturgy[i].(*librarium.Incantation); in.Bidding.String() != want {
			t.Errorf("verse %d bids %v", i+1, in.Bidding)
		}
	}
	if in := r.Liturgy[1].(*librarium.Incantation); in.Reversion.IsZero() {
		t.Error("the reversion is lost")
	}
}

// Turning to another choice and back loses nothing written.
func TestWizard_TurningBackLosesNothing(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("mute")
	h.keys("enter")
	h.typeText("2B")
	h.keys("shift+tab", "ctrl+u")
	h.typeText("scene")
	h.mustNotShow("Row of mute")
	h.keys("ctrl+u")
	h.typeText("mute")
	h.mustShow("Row of mute")
	if got := h.m.screen.(*wizard).form.get("op:0"); got != "2B" {
		t.Errorf("the row became %q", got)
	}
}

// A lexmechanic whose binary was renewed is not asked, and enlists anew at a
// key.
func TestWizard_ARenewedLexmechanicIsEnlistedAnew(t *testing.T) {
	h, rig := withRig(t)
	h.onRite("stage")
	rig.Alter()
	h.keys("a", "5", "enter")
	h.mustShow("no longer the one enlisted", "ctrl+r")
	h.typeText("block")
	h.keys("enter")
	if heard := rig.Heard(); heard != nil {
		t.Errorf("an altered binary was asked %q", heard)
	}
	h.keys("ctrl+r")
	h.mustShow("ctrl+r once more awakens it")
	h.keys("x", "backspace", "ctrl+r") // another key between: asked anew
	if heard := rig.Heard(); heard != nil {
		t.Errorf("one key awakened it: %q", heard)
	}
	h.keys("ctrl+r")
	if _, ok := h.next().(enlistedMsg); !ok {
		t.Fatal("it did not enlist")
	}
	h.mustShow("The lexmechanic rig is enlisted anew")
	h.mustNotShow("no longer the one enlisted")
	h.answers()
	h.mustShow("2B/8", "reverb")
}

func TestWizard_WithoutALexmechanicTheWayIsTold(t *testing.T) {
	h := newHarness(t)
	h.onRite("stage")
	h.keys("a", "5")
	h.mustShow("No lexmechanic is enlisted yet")
}

// A rite that bids a lexmechanic not enlisted here is amended nonetheless.
func TestWizard_AnUnknownLexmechanicIsKeptAsWritten(t *testing.T) {
	h := newHarness(t)
	h.writeRite("far", `{"pattern": "Mark II", "aspects": ["a", "b"], "subjects": [
	  {"name": "x", "designation": "machine-spirit", "lexmechanic": "distant", "spirit": ["dial", "3", "x"], "omens": {"a": "1", "b": "2"}}]}`)
	before := *h.loadRite("far")
	h.keys("r", "/")
	h.typeText("far")
	h.keys("enter", "e")
	var seen strings.Builder
	h.throughSubject("The subjects of the rite", &seen)
	h.keys("enter")
	h.mustShow("It is not enlisted", "Spirit, one word per line", "dial")
	h.throughSubject("The subjects of the rite", &seen)
	h.keys("tab", "tab", "enter")
	if after := h.loadRite("far"); !after.Equal(&before) {
		t.Errorf("altered:\n%+v\n%+v", after, before)
	}
}

// Omens alike for most aspects are written once, and read back so.
func TestWizard_AspectsLeftEmptyBearTheOmenOfEveryOther(t *testing.T) {
	h, _ := withRig(t)
	h.keys("n")
	h.typeText("many")
	h.focusOn("aspects")
	h.keys("ctrl+u")
	h.typeText("a, b, c")
	h.keys("ctrl+s", "a", "5", "enter")
	h.typeText("scene")
	h.keys("enter", "ctrl+s", "ctrl+s")
	h.typeText("B")
	h.keys("ctrl+s")
	h.mustShow("choose its omen, or write one for every other aspect")
	h.focusOn("omen:*")
	h.typeText("A")
	h.keys("ctrl+s", "tab", "tab")
	h.mustShow("is pure", `"*": "A"`)
	h.keys("enter")
	first := *h.loadRite("many")
	if got := first.Subjects[0].Matter.(*librarium.MachineSpirit).Omens.Entries(); len(got) != 2 {
		t.Errorf("omens %v", got)
	}
	h.keys("r", "/")
	h.typeText("many")
	h.keys("enter", "e")
	var seen strings.Builder
	h.throughSubject("The subjects of the rite", &seen)
	h.keys("enter")
	h.throughSubject("The subjects of the rite", &seen)
	h.keys("tab", "tab", "enter")
	if again := h.loadRite("many"); !again.Equal(&first) {
		t.Error("amending altered it")
	}
}

func TestSuggest_RanksTheWordBeforeWhatIsSaidOfIt(t *testing.T) {
	fl := &field{kind: fieldSuggest, offers: []offer{{"premute", ""}, {"scene", "the mute of a scene"}, {"mute", "a row"}, {"muted", ""}, {"m-u-t-e", ""}, {"gate", ""}}}
	fl.input.SetValue("mute")
	var got []string
	for _, o := range fl.matches() {
		got = append(got, o.word)
	}
	if want := []string{"mute", "muted", "premute", "scene", "m-u-t-e"}; !slices.Equal(got, want) {
		t.Errorf("matches %q, want %q", got, want)
	}
	// A number is never taken for a longer one, nor doubted beside others.
	num := &field{kind: fieldSuggest, loose: true, offers: []offer{{"-90", "lowest"}, {"0", "highest"}, {"-60", ""}}}
	for _, typed := range []string{"-6", "-9", "-63", "0.5"} {
		num.input.SetValue(typed)
		if num.typed(); num.at != -1 || num.doubt() != nil {
			t.Errorf("%s: chosen %d, doubt %v", typed, num.at, num.doubt())
		}
	}
	for _, typed := range []string{"loud", "inf", "0x10"} {
		num.input.SetValue(typed)
		if num.typed(); num.doubt() == nil {
			t.Errorf("%s among numbers was not doubted", typed)
		}
	}
	// What is only said of an offer never takes the place of what was typed.
	fl.offers = []offer{{"scene", "the mute of a scene"}}
	if fl.typed(); fl.at != -1 {
		t.Error("an offer was chosen for what is said of it")
	}
	fl.walk(1)
	if o, ok := fl.chosen(); !ok || o.word != "scene" {
		t.Errorf("walked to %v", o)
	}
}

// An observance of a rite bids an incantation, spoken to the aspects it names.
func TestWizard_AnObservanceBidsAnIncantation(t *testing.T) {
	h, _ := withRig(t)
	h.onRite("stage")
	h.keys("a", "5", "enter")
	h.typeText("scene")
	h.keys("enter", "ctrl+s", "ctrl+s")
	h.typeText("A")
	h.keys("enter")
	h.typeText("B")
	h.keys("ctrl+s", "tab")
	h.mustShow("The observances of the rite stage")
	h.keys("a")
	h.mustShow("✣ lexmechanic")
	h.keys("3", "enter")
	h.typeText("preset")
	h.keys("enter")
	h.typeText("nex")
	h.keys("enter")
	for range 6 {
		if w := h.m.screen.(*wizard); w.form == nil {
			break
		}
		h.keys("ctrl+s")
	}
	h.mustShow("rig preset next")
	h.keys("tab")
	h.mustShow("is pure")
	h.keys("enter")
	r := h.loadRite("stage")
	if len(r.Observances) != 1 || r.Observances[0].Speech.(*librarium.Incantation).Bidding.String() != "rig preset next" {
		t.Errorf("observances %+v", r.Observances)
	}
}
