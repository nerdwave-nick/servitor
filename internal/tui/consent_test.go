package tui

import (
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/invocation"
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

// A hangup leaves nobody to answer: the rite is refused, and not held.
func TestConsent_AHangupWhileAskedRefuses(t *testing.T) {
	signal.Reset(syscall.SIGHUP)
	h, rig := withRecall(t)
	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	msg, ok := h.next().(invokedMsg)
	if !ok || !msg.hungUp || msg.err == nil || rig.Get("preset") != "2" {
		t.Errorf("%+v; preset %s", msg, rig.Get("preset"))
	}
}

// Consent is heeded only once all that is asked was shown.
func TestConsent_NothingUnreadIsConsentedTo(t *testing.T) {
	h, rig := withRecall(t)
	h.send(tea.WindowSizeMsg{Width: 40, Height: 10})
	h.m.screen.(*consentScreen).read = time.Time{}
	h.keys("y")
	if _, asked := h.m.screen.(*consentScreen); !asked || rig.Get("preset") != "2" {
		t.Fatal("y was heeded though nothing could be read")
	}
	s := h.m.screen.(*consentScreen)
	for range 12 {
		s.questions = append(s.questions, invocation.Question{Words: "And another thing.", Askers: []string{"x"}})
	}
	h.send(tea.WindowSizeMsg{Width: 100, Height: 24})
	h.keys("y")
	h.mustShow("awaits your consent", "Read all that is asked first")
	for range 30 {
		h.keys("j")
	}
	h.keys("y")
	h.await()
	if rig.Get("preset") != "3" {
		t.Errorf("preset %s", rig.Get("preset"))
	}
}

// A key pressed before the question could be seen consents to nothing.
func TestConsent_AKeyPressedTooSoonIsNotHeeded(t *testing.T) {
	h, rig := withRecall(t)
	h.m.glance = time.Hour
	h.keys("y")
	if _, asked := h.m.screen.(*consentScreen); !asked || rig.Get("preset") != "2" {
		t.Fatal("y was heeded at once")
	}
	h.m.glance = 0
	h.keys("y")
	h.await()
	if rig.Get("preset") != "3" {
		t.Errorf("preset %s", rig.Get("preset"))
	}
}

// Foreseeing what takes its time holds nothing up, and is turned back from.
func TestForesee_ASlowLexmechanicHoldsNothingUp(t *testing.T) {
	h, rig := newHarness(t), lexmechanicatest.New(t)
	t.Setenv("SERVITOR_STATE", rig.State)
	rig.Set("slow", "")
	h.writeRite("advance", `{"pattern": "Mark II", "edict": true, "liturgy": [
	  {"designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "next"]}]}`)
	h.keys("r", "/")
	h.typeText("advance")
	h.keys("enter", "enter")
	h.hasty = true
	h.keys("p")
	h.mustShow("It is being foreseen")
	h.keys("esc")
	h.mustShow("Press enter once more to proclaim it")
	h.next() // what was foreseen in vain is not shown
	h.mustShow("Press enter once more to proclaim it")
}

func TestConsent_CtrlCWhileAskedHalts(t *testing.T) {
	h, rig := withRecall(t)
	h.keys("ctrl+c")
	h.await()
	if h.m.isRunning() || rig.Get("preset") != "2" || strings.Contains(h.screen(), "awaits your consent") {
		t.Errorf("preset %s:\n%s", rig.Get("preset"), h.screen())
	}
}
