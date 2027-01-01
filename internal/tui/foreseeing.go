package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/rituals"
)

// foreseeingScreen waits for the foresight of an invocation. A lexmechanic is
// asked what it would do, which may take its time; the master may turn back
// meanwhile.
type foreseeingScreen struct {
	title string
	back  screen
	halt  context.CancelFunc
}

// foreseenMsg tells what was foreseen, to the screen that waits for it.
type foreseenMsg struct {
	by  *foreseeingScreen
	res rituals.Result
	err error
}

// foresee foresees p, of which nothing is performed, and returns the screen
// that shows it, from which the master returns to back.
func (m *model) foresee(title string, p rituals.Petition, back screen) screen {
	ctx, halt := context.WithCancel(context.Background())
	s, send, servitor := &foreseeingScreen{title: title, back: back, halt: halt}, m.send, m.s
	p.Foresee = true
	go func() {
		res, err := servitor.Invoke(ctx, p)
		send(foreseenMsg{by: s, res: res, err: err})
	}()
	return s
}

func (s *foreseeingScreen) told(m *model, msg foreseenMsg) screen {
	s.halt()
	ts := newTextScreen(s.title, m.foresight(msg.res, msg.err))
	ts.back = s.back
	return ts
}

func (s *foreseeingScreen) fullscreen() bool { return false }

func (s *foreseeingScreen) update(_ *model, msg tea.Msg) (screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && (k.String() == "esc" || k.String() == "q") {
		s.halt()
		return s.back, nil
	}
	return s, nil
}

func (s *foreseeingScreen) view(m *model) string {
	return m.t.modal(s.title, m.t.dim.Render("It is being foreseen…"), m.width-4)
}

func (s *foreseeingScreen) hints(*model) [][2]string { return [][2]string{{"esc", "withdraw"}} }
