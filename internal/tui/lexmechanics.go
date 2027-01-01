package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica"
)

// lexmechanicsScreen shows the lexmechanics enlisted: whether each is still
// the one that enlisted, its machine-spirits, and what they show now. It
// enlists them anew, and others by the name of their program.
type lexmechanicsScreen struct {
	enlisted []*lexmechanica.Enlisted
	laments  []error
	at       int
	offset   int
	shows    map[string]*answer // by lexmechanic and machine-spirit
	form     *form              // while another is being enlisted
	back     screen
}

// openLexmechanics shows them, and asks each machine-spirit without facets
// what it shows.
func (m *model) openLexmechanics() tea.Cmd {
	s := &lexmechanicsScreen{}
	s.read(m)
	m.screen = s
	if len(s.enlisted) == 0 && len(s.laments) == 0 {
		return s.enlist(m)
	}
	return nil
}

func (s *lexmechanicsScreen) read(m *model) {
	s.enlisted, s.laments = lexmechanica.Enlistments(os.LookupEnv)
	s.at = max(0, min(s.at, len(s.enlisted)-1))
	s.shows = map[string]*answer{}
	send := m.send
	for _, e := range s.enlisted {
		if e.Proven() != nil {
			continue
		}
		for _, sp := range e.Spirits() {
			if !sp.Reads || len(sp.Facets) > 0 {
				continue
			}
			key := e.Name() + "/" + sp.Name
			waiting := &answer{}
			s.shows[key] = waiting
			go func() {
				a := answer{done: true}
				a.shows, a.err = e.Shows(context.Background(), []string{sp.Name})
				send(answeredMsg{to: waiting, answer: a})
			}()
		}
	}
}

// enlist asks for the program of another lexmechanic.
func (s *lexmechanicsScreen) enlist(m *model) tea.Cmd {
	s.form = newForm(m.t)
	s.form.addText("program", "Program", "", "quad-cortex", "The name or path of a lexmechanic. It is awakened and bidden "+
		"\"lex enlist\", so name only one you trust.", func(v string) error {
		if v = strings.TrimSpace(v); v == "" {
			return fmt.Errorf("name its program")
		}
		if _, err := exec.LookPath(v); err != nil {
			return fmt.Errorf("no program %q is to be found upon the PATH", v)
		}
		return nil
	})
	s.form.setWidth(min(70, m.width-12))
	return s.form.start()
}

func (s *lexmechanicsScreen) fullscreen() bool { return false }

func (s *lexmechanicsScreen) update(m *model, msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case answeredMsg:
		msg.settles(s.shows)
		return s, nil
	case enlistedMsg:
		if msg.err != nil {
			return s, m.notify(toastErr, msg.name+" could not be enlisted: "+msg.err.Error())
		}
		s.read(m)
		return s, m.notify(toastOK, "The lexmechanic "+msg.name+" is enlisted.")
	}
	if s.form != nil {
		res, cmd := s.form.update(msg)
		switch res {
		case formCancel:
			s.form = nil
			if len(s.enlisted) == 0 && len(s.laments) == 0 {
				return s.back, nil
			}
		case formSubmit:
			program, send := strings.TrimSpace(s.form.get("program")), m.send
			s.form = nil
			path, err := exec.LookPath(program)
			if err != nil {
				return s, m.notify(toastErr, err.Error())
			}
			go func() { send(enlistedMsg{name: program, err: lexmechanica.Enlist(context.Background(), path, "")}) }()
			return s, m.notify(toastInfo, program+" is bidden enlist…")
		}
		return s, cmd
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	switch k.String() {
	case "esc", "q", "L":
		return s.back, nil
	case "tab", "right", "l":
		if n := len(s.enlisted); n > 0 {
			s.at, s.offset = (s.at+1)%n, 0
		}
	case "shift+tab", "left", "h":
		if n := len(s.enlisted); n > 0 {
			s.at, s.offset = (s.at+n-1)%n, 0
		}
	case "down", "j":
		s.offset++
	case "up", "k":
		s.offset = max(0, s.offset-1)
	case "r":
		s.read(m)
	case "a":
		return s, s.enlist(m)
	case "e":
		if len(s.enlisted) > 0 {
			e, send := s.enlisted[s.at], m.send
			go func() { send(enlistedMsg{name: e.Name(), err: e.EnlistAnew(context.Background())}) }()
			return s, m.notify(toastInfo, e.Name()+" is bidden enlist anew…")
		}
	}
	return s, nil
}

func (s *lexmechanicsScreen) view(m *model) string {
	t, w := m.t, min(100, m.width-8)
	if s.form != nil {
		return t.modal("Enlist a lexmechanic", s.form.view(), m.width-4)
	}
	var tabs []string
	for i, e := range s.enlisted {
		name := t.dim.Render(" " + e.Name() + " ")
		if i == s.at {
			name = t.selected.Render(" " + e.Name() + " ")
		}
		tabs = append(tabs, name)
	}
	head := []string{strings.Join(tabs, " ")}
	for _, l := range s.laments {
		head = append(head, wrap([]string{t.danger.Render("✖ " + l.Error())}, w)...)
	}
	var body []string
	if len(s.enlisted) > 0 {
		body = s.lore(t, s.enlisted[s.at], w)
	}
	room := max(4, m.height-10-len(head))
	s.offset = min(s.offset, max(0, len(body)-room))
	shown := body[s.offset:min(len(body), s.offset+room)]
	if len(body) > room {
		shown = append(slices.Clone(shown), t.dim.Render(fmt.Sprintf("%d–%d / %d", s.offset+1, s.offset+len(shown), len(body))))
	}
	return t.modal("Lexmechanics", strings.Join(append(append(head, ""), shown...), "\n"), m.width-4)
}

// lore tells of e: where it stands, and each machine-spirit with its facets,
// what it may show, and what it shows now.
func (s *lexmechanicsScreen) lore(t *theme, e *lexmechanica.Enlisted, w int) []string {
	standing := t.ok.Render("✔ the binary is the one enlisted")
	if err := e.Proven(); err != nil {
		standing = t.danger.Render("✖ its binary is no longer the one enlisted, so it is never awakened · e enlists it anew")
	}
	out := []string{t.text.Render(e.Summary())}
	if v := e.Version(); v != "" {
		out[0] += t.dim.Render("  " + truncate(v, 30))
	}
	out = append(out, t.dim.Render(truncateLeft(shortPath(e.Binary.Path), w)), standing, "")
	for _, sp := range e.Spirits() {
		var fell []string
		line := t.accent.Render("✣ ") + t.bold.Render(sp.Name)
		for _, f := range sp.Facets {
			line += t.text.Render(" <" + strings.ToLower(f.Name) + ">")
		}
		if a := s.shows[e.Name()+"/"+sp.Name]; a != nil {
			switch {
			case !a.done:
				line += t.dim.Render("  …")
			case a.err != nil:
				fell = wrap([]string{"It cannot be read: " + a.err.Error()}, w-4)
			default:
				line += t.ok.Render(fmt.Sprintf("  %q now", a.shows))
			}
		}
		out = append(out, line)
		told := sp.Summary
		if may := omensOf(sp); may != "" {
			told += " · " + may
		}
		for _, l := range wrap([]string{told}, w-4) {
			out = append(out, "  "+t.dim.Render(l))
		}
		for _, l := range fell {
			out = append(out, "  "+t.warn.Render(l))
		}
	}
	return out
}

// omensOf tells what sp may show, and which incantations it answers to.
func omensOf(sp lexmechanica.Spirit) string {
	var told []string
	switch {
	case len(sp.Omen.Choices) > 0:
		told = append(told, strings.Join(sp.Omen.Choices, " "))
	case !sp.Sets:
		told = append(told, "only read")
	case lexmechanica.Asked(sp.Omen) != "":
		told = append(told, lexmechanica.Asked(sp.Omen))
	}
	for _, in := range sp.Incantations {
		if in.Name != "enact" {
			told = append(told, "» "+in.Name)
		}
	}
	return strings.Join(told, " · ")
}

func (s *lexmechanicsScreen) hints(m *model) [][2]string {
	if s.form != nil {
		return [][2]string{{"enter", "enlist it"}, {"esc", "withdraw"}}
	}
	return [][2]string{{"tab", "the next"}, {"j/k", "scroll"}, {"a", "enlist another"}, {"e", "enlist anew"}, {"r", "read again"}, {"esc", "withdraw"}}
}
