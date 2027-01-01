package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

func (h *harness) told() {
	h.t.Helper()
	for range 20 {
		waiting := false
		for _, a := range h.m.screen.(*lexmechanicsScreen).shows {
			waiting = waiting || !a.done
		}
		if !waiting {
			return
		}
		h.next()
	}
}

func TestLexmechanics_ShowWhatTheyKnowAndShow(t *testing.T) {
	h, rig := withRig(t)
	h.keys("L")
	h.told()
	h.mustShow("Lexmechanics", "rig", "the binary is the one enlisted", `scene  "A" now`, "A B C", "mute <row>", `preset  "2" now`,
		"a number at least 0, in steps of 1 · » next", "only read")
	rig.Alter()
	h.keys("r")
	h.mustShow("no longer the one enlisted")
	h.keys("e")
	h.next()
	h.told()
	h.mustShow("The lexmechanic rig is enlisted", "the binary is the one enlisted")
	h.keys("esc")
	h.mustNotShow("the binary is the one enlisted")
}

func TestLexmechanics_AnotherIsEnlistedByItsProgram(t *testing.T) {
	h, rig := newHarness(t), lexmechanicatest.New(t)
	// Its enlistment lies elsewhere: this servitor knows none yet, but its
	// program stands upon the PATH and enlists itself where it is told.
	state := t.TempDir()
	t.Setenv("SERVITOR_STATE", state)
	hall := t.TempDir()
	t.Setenv("PATH", hall+string(os.PathListSeparator)+os.Getenv("PATH"))
	stub := "#!/bin/sh\n[ \"$1 $2 $3\" = 'lex enlist --state' ] && mkdir -p $4/lexmechanics && cp " +
		filepath.Join(rig.State, "lexmechanics", "rig.json") + " $4/lexmechanics/\n"
	if err := os.WriteFile(filepath.Join(hall, "rig"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	h.keys("L")
	h.mustShow("Enlist a lexmechanic", "only one you trust")
	h.typeText("nosuch")
	h.keys("enter")
	h.mustShow(`no program "nosuch" is to be found`)
	h.keys("ctrl+u")
	h.typeText("rig")
	h.keys("enter")
	h.next()
	h.told()
	h.mustShow("The lexmechanic rig is enlisted", "scene")
}
