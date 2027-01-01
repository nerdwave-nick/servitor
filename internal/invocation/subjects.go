package invocation

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// A rite of aspects is invoked by its subjects, not by a
// liturgy. Every subject is examined in written order against the shadow of
// the machine, as a step would be, and planned by what it was read to show
// (Options.Readings): unchanged when it already shows the omen of the
// aspect invoked, else changing. Only changing subjects are performed, in
// written order, each set and then proven: read anew and found to show the
// omen commanded. A fall reverts every subject set, the fallen one too, in
// reverse order: a built-in restores what it captured before writing, a
// machine-spirit enacts the omen it was read to show, or that of the former
// aspect, and is proven again. The machine-spirits of a lexmechanic are set
// in the order its lexicon demands (see sway.go), and the whole is proven
// once all is set (see hold.go).

// subjects examines every subject of the rite of aspects, foreseeing each and
// making the changing ones ready to be performed, then every observance;
// the observances admitted are set around the changing subjects (see
// observances.go).
func (inv *Invocation) subjects(p *preflight) {
	subjects := make([]examined, len(p.rite.Subjects))
	for i, sub := range p.rite.Subjects {
		p.index, p.subject, p.exalted = i, sub.Name, sub.Exalted()
		e := &subjects[i]
		switch m := sub.Matter.(type) {
		case *librarium.Sanctum:
			e.foresight, e.step = p.builtIn(p.sanctum(m))
		case *librarium.Transcription:
			e.foresight, e.step = p.builtIn(p.transcription(m))
		case *librarium.Tether:
			e.foresight, e.step = p.builtIn(p.tether(m))
		case *librarium.MachineSpirit:
			e.foresight, e.step = p.spirit(i, m)
		}
	}
	p.subject, p.exalted = "", false
	inv.unread = p.unread
	order, ready := inv.arrange(subjects), p.observances()
	inv.ordain(order, subjects, ready)
	inv.unordained(p, order, subjects, ready)
}

// Unread names the subjects of a rite of aspects the invoker cannot read
// itself, in written order: those whose auspex is privileged, and the
// exalted sanctums, transcriptions and tethers hidden from it. The exalted
// servitor reads them in its stead, and their readings, marked Exalted,
// complete the plan when the invocation is prepared anew with them.
func (inv *Invocation) Unread() []string { return slices.Clone(inv.unread) }

// reading is what the subject examined was read to show before the
// invocation.
func (p *preflight) reading() Reading {
	if p.index < len(p.opts.Readings) {
		return p.opts.Readings[p.index]
	}
	return Reading{}
}

// builtIn plans a sanctum, transcription or tether subject by the change
// the pre-flight planned for it: it is changing when anything would change.
// An exalted one is set by the exalted servitor, whose own write proves
// it. The step of an unchanged one is returned too, to be proven once all is
// set. It returns no foresight for a subject found heretical.
func (p *preflight) builtIn(step performer) (*Foresight, performer) {
	if step == nil {
		return nil, nil
	}
	f := step.foresee()
	changing := f.Vessel != nil && f.Vessel.Changed() || f.Tether != nil && f.Tether.Changed()
	if hidden := f.Vessel != nil && f.Vessel.Hidden || f.Tether != nil && f.Tether.Hidden; hidden && p.exalted {
		// What the invoker cannot read, the exalted servitor decides.
		p.unread = append(p.unread, p.subject)
		if read := p.reading(); read.Exalted {
			changing = !slices.Contains(read.Aspects, p.opts.Aspect)
		}
	}
	f.Plan = &SubjectPlan{Changing: changing}
	b := &builtInSubject{performer: step, aspect: p.opts.Aspect, index: p.index, idle: !changing}
	hidden := f.Vessel != nil && f.Vessel.Hidden || f.Tether != nil && f.Tether.Hidden
	if !hidden && !(p.exalted && changing) {
		b.planned, _ = step.(settler)
	}
	if p.exalted {
		b.performer = &exaltedStep{planned: step, at: p.pointer("exalted")}
	}
	return &f, b
}

// settler is a step that can tell, once performed, whether it still has
// anything to change.
type settler interface {
	unsettled() (bool, error)
	// altered tells whether what stands there is no longer what the pre-flight
	// found, for a step that was never performed.
	altered() (bool, error)
	// place is the vessel or bound name it writes.
	place() string
}

// builtInSubject is a changing sanctum, transcription or tether subject: it
// is performed as the step it holds, then proven by planning it anew
// against the machine, which must find nothing left to change.
type builtInSubject struct {
	performer
	aspect  string
	index   int     // of the subject among the rite's
	planned settler // plans it anew; nil when the invoker may not read it, or the exalted servitor proves it
	idle    bool    // it bore its omen already, and is never set
	begun   bool
}

// drifted tells why the subject bears its omen no more, nil when it does. What
// could be planned before and cannot be now was altered too: overwritten by
// something the rite would not touch, or closed to it. A vessel transcribed
// whole that a sanctum of the rite is then kept in is judged by the sanctum.
func (inv *Invocation) drifted(s *builtInSubject) error {
	if s.planned == nil || s.verse().Kind == librarium.KindTranscription && inv.shares(s, librarium.KindSanctum) {
		return nil
	}
	unsettled, err := s.planned.unsettled()
	switch {
	case err != nil:
		return fmt.Errorf("another subject or observance of the rite, or another hand, altered it: %w", err)
	case unsettled:
		return errors.New("another subject or observance of the rite, or another hand, altered it")
	}
	return nil
}

// shares reports whether another built-in subject writes where s does; of
// kind k, or of any when k is zero.
func (inv *Invocation) shares(s *builtInSubject, k librarium.Kind) bool {
	return slices.ContainsFunc(inv.builtIns, func(o *builtInSubject) bool {
		return o != s && o.planned != nil && o.planned.place() == s.planned.place() && (k == 0 || o.verse().Kind == k)
	})
}

// forsaken tells why the subject, never performed, no longer stands as it
// stood before the invocation; nil when it does.
func (inv *Invocation) forsaken(s *builtInSubject) error {
	switch {
	case s.idle:
		return inv.drifted(s)
	case s.begun || s.planned == nil || inv.shares(s, 0):
		return nil
	}
	altered, err := s.planned.altered()
	if err == nil && !altered {
		return nil
	}
	return errors.New("another subject or observance of the rite, or another hand, altered it")
}

func (s *builtInSubject) wrapped() performer { return s.performer }

func (s *builtInSubject) perform(ctx context.Context) error {
	s.begun = true
	if err := s.performer.perform(ctx); err != nil {
		return err
	}
	st, ok := s.performer.(settler)
	if !ok {
		return nil
	}
	unsettled, err := st.unsettled()
	switch {
	case err != nil:
		return err
	case unsettled:
		return fmt.Errorf("the subject %q does not bear the omen of the aspect %q once set: other hands "+
			"altered it as it was written", s.verse().Subject, s.aspect)
	}
	return nil
}

// unsettled plans the vessel anew against the machine.
func (s *vesselStep) unsettled() (bool, error) {
	c, err := s.plan(disk{})
	return c.Changed(), err
}

func (s *vesselStep) altered() (bool, error) {
	c, err := s.plan(disk{})
	was := s.planned
	return c.Existed != was.Existed || c.Before != was.Before || c.Existed && c.BeforeSeal != was.BeforeSeal, err
}

func (s *vesselStep) place() string { return s.planned.Path }

func (t *tethered) altered() (bool, error) {
	c, _, err := t.plan(disk{})
	return c.From != t.planned.From || c.Displaced != t.planned.Displaced, err
}

func (t *tethered) place() string { return t.name }

// unsettled plans the bond anew against the machine.
func (t *tethered) unsettled() (bool, error) {
	c, _, err := t.plan(disk{})
	return c.Changed(), err
}

// changed names the subjects of deeds set and proven, in the order performed;
// never nil. Observances are no subjects, and a machine-spirit that showed
// its omen before and at its turn was not changed.
func (inv *Invocation) changed(deeds []Deed) []string {
	same := map[string]bool{}
	for _, s := range inv.spirits {
		same[s.v.Subject] = !s.begun && slices.Contains(s.before.Aspects, inv.opts.Aspect)
	}
	names := []string{}
	for _, d := range deeds {
		if d.Heresy == nil && d.Subject != "" && !same[d.Subject] {
			names = append(names, d.Subject)
		}
	}
	return names
}
