package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/invocation"
)

// consentMsg puts the questions of a running invocation to the master, which
// waits for the answer.
type consentMsg struct {
	questions []invocation.Question
	answer    chan<- bool
}

// interrogate asks by a dialog of the cogitator, whatever interrogator the
// settings name: the master is there.
func (m *model) interrogate() invocation.Interrogator {
	send, gone := m.send, m.gone
	return func(ctx context.Context, qs []invocation.Question) (bool, error) {
		answer := make(chan bool, 1)
		send(consentMsg{questions: qs, answer: answer})
		select {
		case consented := <-answer:
			return consented, nil
		case <-ctx.Done():
			return false, ctx.Err()
		case <-gone:
			return false, errors.New("the cogitator ended before it was answered")
		}
	}
}

// consentScreen asks for the consent a running invocation awaits. Only y
// consents; enter does nothing, lest one pressed too soon consent unread.
type consentScreen struct {
	consentMsg
	running *runningScreen
}

func (s *consentScreen) fullscreen() bool { return false }

func (s *consentScreen) update(m *model, msg tea.Msg) (screen, tea.Cmd) {
	k, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		_, cmd := s.running.update(m, msg)
		return s, cmd
	}
	switch k.String() {
	case "y":
		s.answer <- true
	case "n", "esc", "q":
		s.answer <- false
	case "ctrl+c":
		return s.running.update(m, msg)
	default:
		return s, nil
	}
	return s.running, nil
}

func (s *consentScreen) view(m *model) string {
	t, w := m.t, min(90, m.width-8)
	b := []string{t.text.Render("The "+riteNoun(s.running.edict)+" ") + t.accent.Bold(true).Render(s.running.rite) +
		t.text.Render(" awaits your consent:"), ""}
	for _, q := range s.questions {
		for _, line := range wrap([]string{q.Words}, w-2) {
			b = append(b, "  "+t.warn.Render(line))
		}
		b = append(b, "  "+t.dim.Render("asked by "+strings.Join(q.Askers, ", ")))
	}
	b = append(b, "", t.dim.Render("Press y to consent, n or esc to refuse."))
	return t.modal("Consent", strings.Join(b, "\n"), m.width-4)
}

func (s *consentScreen) hints(m *model) [][2]string {
	return [][2]string{{"y", "consent"}, {"n", "refuse"}, {"ctrl+c", "halt the " + riteNoun(s.running.edict)}}
}
