package tui

import (
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

// withRecall is a harness about to invoke a rite that recalls a preset while
// something is unsaved.
func withRecall(t *testing.T) (*harness, *lexmechanicatest.Rig) {
	t.Helper()
	h, rig := newHarness(t), lexmechanicatest.New(t)
	t.Setenv("SERVITOR_STATE", rig.State)
	rig.Set("unsaved", "")
	h.writeRite("recall", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}]}`)
	h.keys("r", "j")
	h.keys("enter", "p")
	h.mustShow("consent will be asked for verse 1: Recalling discards what was never saved.")
	h.keys("esc", "enter")
	for {
		if _, asked := h.next().(consentMsg); asked {
			break
		}
	}
	h.mustShow("The edict recall awaits your consent:", "Recalling discards what was never saved.", "asked by verse 1", "Press y to consent")
	if rig.Get("preset") != "2" {
		t.Fatal("the preset was recalled before consent")
	}
	return h, rig
}

func TestConsent_YConsentsInTheCogitator(t *testing.T) {
	h, rig := withRecall(t)
	h.keys("enter", "space", "j") // none of them answers
	h.mustShow("awaits your consent")
	h.keys("y")
	h.mustShow("Proclamation of the edict recall")
	h.await()
	h.mustShow("The edict recall is proclaimed")
	if rig.Get("preset") != "3" {
		t.Errorf("preset %s", rig.Get("preset"))
	}
}

func TestConsent_NAndEscRefuseInTheCogitator(t *testing.T) {
	for _, key := range []string{"n", "esc"} {
		h, rig := withRecall(t)
		h.keys(key)
		h.await()
		h.mustShow("You withheld your consent; nothing was touched.")
		if rig.Get("preset") != "2" {
			t.Errorf("%s: preset %s", key, rig.Get("preset"))
		}
	}
}

func TestConsent_CtrlCWhileAskedHalts(t *testing.T) {
	h, rig := withRecall(t)
	h.keys("ctrl+c")
	h.await()
	if h.m.isRunning() || rig.Get("preset") != "2" || strings.Contains(h.screen(), "awaits your consent") {
		t.Errorf("preset %s:\n%s", rig.Get("preset"), h.screen())
	}
}
