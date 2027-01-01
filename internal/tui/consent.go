package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
// A hangup ends the wait: nobody is left to answer, and the rite is held.
func (m *model) interrogate(hungUp <-chan struct{}) invocation.Interrogator {
	send, gone := m.send, m.gone
	return func(ctx context.Context, qs []invocation.Question) (bool, error) {
		answer := make(chan bool, 1)
		send(consentMsg{questions: qs, answer: answer})
		select {
		case consented := <-answer:
			return consented, nil
		case <-ctx.Done():
			return false, ctx.Err()
		case <-hungUp:
			return false, errors.New("its terminal hung up")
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
	offset  int
	// read is when the last of it was first shown, in a viewscreen large
	// enough; zero until then.
	read time.Time
}

// glance is how long all that is asked must have been shown before a key
// consents: one pressed just before the question rose was meant for another
// screen, and the viewscreen is painted a little after it is drawn.
const glance = 500 * time.Millisecond

func (s *consentScreen) fullscreen() bool { return false }

func (s *consentScreen) update(m *model, msg tea.Msg) (screen, tea.Cmd) {
	k, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		_, cmd := s.running.update(m, msg)
		return s, cmd
	}
	switch k.String() {
	case "y":
		if s.read.IsZero() {
			return s, m.notify(toastErr, "Read all that is asked first: scroll down, or enlarge the viewscreen.")
		}
		if time.Since(s.read) < m.glance {
			return s, nil
		}
		s.answer <- true
	case "down", "j":
		s.offset++
		return s, nil
	case "up", "k":
		s.offset = max(0, s.offset-1)
		return s, nil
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
	head := []string{t.text.Render("The "+riteNoun(s.running.edict)+" ") + t.accent.Bold(true).Render(s.running.rite) +
		t.text.Render(" awaits your consent:"), ""}
	var b []string
	for _, q := range s.questions {
		for _, line := range wrap([]string{q.Words}, w-2) {
			b = append(b, "  "+t.warn.Render(line))
		}
		for _, line := range wrap([]string{"asked by " + strings.Join(q.Askers, ", ")}, w-2) {
			b = append(b, "  "+t.dim.Render(line))
		}
	}
	room := max(2, m.height-12)
	s.offset = min(s.offset, max(0, len(b)-room))
	end := min(len(b), s.offset+room)
	if s.read.IsZero() && end == len(b) && m.legible() {
		s.read = time.Now()
	}
	shown := slices.Clone(b[s.offset:end])
	if len(b) > room {
		shown = append(shown, t.dim.Render(fmt.Sprintf("  %d–%d / %d", s.offset+1, end, len(b))))
	}
	shown = append(append(head, shown...), "", t.dim.Render("Press y to consent, n or esc to refuse."))
	return t.modal("Consent", strings.Join(shown, "\n"), m.width-4)
}

func (s *consentScreen) hints(m *model) [][2]string {
	return [][2]string{{"y", "consent"}, {"n", "refuse"}, {"j/k", "scroll"}, {"ctrl+c", "halt the " + riteNoun(s.running.edict)}}
}
