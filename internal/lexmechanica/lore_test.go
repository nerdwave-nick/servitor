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

func TestLore_TellsWhatALexmechanicKnows(t *testing.T) {
	rig := lexmechanicatest.New(t)
	e := summoned(t, rig)
	if e.Name() != "rig" || e.Summary() != "A rig" || len(e.Spirits()) != 7 {
		t.Fatalf("%q %q, %d spirits", e.Name(), e.Summary(), len(e.Spirits()))
	}
	mute, _ := e.Spirit("mute")
	if !mute.Reads || !mute.Sets || len(mute.Facets) != 1 || mute.Facets[0].Name != "ROW" || !slices.Equal(mute.Omen.Choices, []string{"on", "off"}) {
		t.Errorf("mute %+v", mute)
	}
	preset, _ := e.Spirit("preset")
	if next, ok := preset.Incantation("next"); !ok || next.Summary != "The next preset" || len(next.Operands) != 0 {
		t.Errorf("preset next %+v", next)
	}
	if enact, ok := preset.Incantation("enact"); !ok || len(enact.Operands) != 1 || lexmechanica.Asked(enact.Operands[0].Value) != "a number at least 0, in steps of 1" {
		t.Errorf("preset enact %+v", enact)
	}
	if dirty, _ := e.Spirit("dirty"); dirty.Sets || !dirty.Reads || dirty.Incantations != nil {
		t.Errorf("dirty %+v", dirty)
	}
	if heard := rig.Heard(); heard != nil {
		t.Errorf("its lore awakened it: %q", heard)
	}
}

func TestLore_ALexmechanicIsAskedLive(t *testing.T) {
	rig := lexmechanicatest.New(t)
	e := summoned(t, rig)
	got, err := e.Offers(t.Context(), []string{"block", "enact"})
	if want := []lexmechanica.Candidate{{Word: "2B/8", Lore: "reverb"}, {Word: "1A/3", Lore: "the drive"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("offers %+v, %v", got, err)
	}
	if shows, err := e.Shows(t.Context(), []string{"block", "2B/8"}); err != nil || shows != "wet" {
		t.Errorf("shows %q, %v", shows, err)
	}
	if _, err := e.Shows(t.Context(), []string{"pulse"}); err == nil {
		t.Error("what cannot be read was read")
	}
	rig.Alter()
	rig.Heard()
	if _, err := e.Offers(t.Context(), []string{"block", "enact"}); err == nil || !strings.Contains(err.Error(), "was altered since it enlisted") {
		t.Errorf("altered: %v", err)
	}
	if heard := rig.Heard(); heard != nil {
		t.Errorf("an altered binary was asked %q", heard)
	}
	// Its master may bid it enlist anew.
	if err := e.EnlistAnew(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := summoned(t, rig).Proven(); err != nil {
		t.Errorf("enlisted anew: %v", err)
	}
}

func TestEnlistments_TellsOfEveryLexmechanic(t *testing.T) {
	rig := lexmechanicatest.New(t)
	hall := filepath.Join(rig.State, "lexmechanics")
	for name, words := range map[string]string{"broken.json": "{", "notes.txt": "x", ".hidden.json": "{"} {
		if err := os.WriteFile(filepath.Join(hall, name), []byte(words), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, laments := lexmechanica.Enlistments(env(rig))
	if len(got) != 1 || got[0].Name() != "rig" || len(laments) != 1 || !strings.Contains(laments[0].Error(), `"broken"`) {
		t.Errorf("%d enlisted, %v", len(got), laments)
	}
	if got, laments := lexmechanica.Enlistments(func(string) (string, bool) { return "/nowhere", true }); got != nil || laments != nil {
		t.Errorf("nowhere: %v, %v", got, laments)
	}
}
