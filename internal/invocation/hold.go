package invocation

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// The whole target holds at the end of a triumph, or nothing was done. Once
// every step is performed, every subject is read once more (hold). After a
// fall the steps are reverted in strict reverse order, each to what it
// showed just before its turn; then every machine-spirit is read once more,
// and what still differs from before the invocation is restored (restore):
// what another subject or observance swayed, and what the reversions swayed
// among themselves. What can be neither read nor restored is told so.

// heard reports whether the auspex gave an answer at all, be it an omen no
// aspect declares; a mute one may be a device out of reach.
func (r Reading) heard() bool { return r.Heard || r.Omen != "" || len(r.Aspects) > 0 }

// alike reports whether two readings of one auspex show the same.
func alike(a, b Reading) bool {
	if a.Omen != "" || b.Omen != "" {
		return a.Omen == b.Omen
	}
	return slices.Equal(a.Aspects, b.Aspects)
}

// seen reads the subject as it was read before the invocation: by its scan
// where it has one, while a proof is given by its trials.
func (s *spiritStep) seen(ctx context.Context) Reading {
	if s.opts.Seer != nil {
		return s.opts.Seer(ctx, s.index)
	}
	return s.opts.Reader(ctx, s.index)
}

// legible reports whether the invoker itself can read the subject.
func (s *spiritStep) legible() bool { return !s.unread && !privileged(s.ms) && s.opts.Reader != nil }

// privileged reports whether only the exalted servitor may read ms.
func privileged(ms *librarium.MachineSpirit) bool { return ms.Auspex != nil && ms.Auspex.Exalted }

// readAll reads the legible machine-spirits together, each by read; the
// readings of the others are zero.
func (inv *Invocation) readAll(read func(*spiritStep) Reading) []Reading {
	out := make([]Reading, len(inv.spirits))
	var wg sync.WaitGroup
	for i, s := range inv.spirits {
		if s.legible() {
			wg.Go(func() { out[i] = read(s) })
		}
	}
	wg.Wait()
	return out
}

// hold proves, once every step is performed, that every subject still bears
// its omen, and tells of the first written that does not. One that cannot
// be read any more was proven when it was set, and is no fall: a rite may
// well end by letting go of its device. Where it did not, the subject is noted
// as unseen.
func (inv *Invocation) hold(ctx context.Context) (Verse, error) {
	if len(inv.steps) == 0 {
		return Verse{}, nil
	}
	type drift struct {
		index int
		v     Verse
		err   error
	}
	var drifted []drift
	last, _ := inv.steps[len(inv.steps)-1].(*spiritStep) // proven just now
	readings := inv.readAll(func(s *spiritStep) Reading {
		switch {
		case s == last:
			return s.last
		case s.begun:
			return s.opts.Reader(ctx, s.index)
		}
		return s.seen(ctx)
	})
	if ctx.Err() != nil {
		return inv.steps[len(inv.steps)-1].verse(), errHalted
	}
	for i, s := range inv.spirits {
		if !s.legible() || s == last {
			continue
		}
		got := readings[i]
		s.last = got
		if !got.heard() && !inv.letGo(i) {
			inv.unseen = append(inv.unseen, s.v.Subject)
		}
		if !got.heard() || slices.Contains(got.Aspects, inv.opts.Aspect) {
			continue
		}
		shown := "no omen it declares"
		if got.Omen != "" {
			shown = fmt.Sprintf("the omen %q", got.Omen)
		}
		drifted = append(drifted, drift{s.index, s.v, fmt.Errorf("the subject %q showed the omen %q, yet shows %s now "+
			"that all is set: another subject or observance of the rite, or another hand, changed it", s.v.Subject, s.omen, shown)})
	}
	for _, b := range inv.builtIns {
		if why := inv.drifted(b); why != nil {
			drifted = append(drifted, drift{b.index, b.verse(), fmt.Errorf("the subject %q bore the omen of the aspect %q, yet "+
				"bears it no more now that all is set: %w", b.verse().Subject, b.aspect, why)})
		}
	}
	if len(drifted) == 0 {
		return Verse{}, nil
	}
	first := slices.MinFunc(drifted, func(a, b drift) int { return cmp.Compare(a.index, b.index) })
	return first.v, first.err
}

// letGo reports whether the rite itself may have let go of the machine-spirit
// i once it was set: a recessional it names was spoken since, or an observance
// that bids the same lexmechanic.
func (inv *Invocation) letGo(i int) bool {
	s := inv.spirits[i]
	recessional := inv.rite.Subjects[s.index].Recessional
	from := slices.IndexFunc(inv.steps, func(step performer) bool { return step == performer(s) }) + 1
	return slices.ContainsFunc(inv.steps[from:], func(step performer) bool {
		name := step.verse().Observance
		if name == "" {
			return false
		}
		sp, ok := unwrapped[*speaker](step)
		return slices.Contains(recessional, name) || ok && s.bidden != nil && sp.bidden != nil && sp.bidden.name == s.bidden.name
	})
}

// restore reads every machine-spirit once more after the steps were
// reverted, and restores whatever still differs from before the invocation,
// each after those that sway it. It tells of them in out, whose verdict it
// makes anew.
func (inv *Invocation) restore(out *Outcome) {
	ctx := context.Background()
	readings := inv.readAll(func(s *spiritStep) Reading { return s.seen(ctx) })
	restored := 0
	for _, i := range arranged(len(inv.spirits), func(i, j int) bool { return inv.spirits[i].sways(inv.spirits[j]) }) {
		s := inv.spirits[i]
		if !s.legible() || !s.before.heard() && !s.begun {
			continue // what it showed before is not known, so nothing tells a change
		}
		now := readings[i]
		if restored > 0 {
			now = s.seen(ctx) // one restored before it may sway it
		}
		whole, err := s.whole(ctx, now)
		switch {
		case whole:
			if out.fell(s.v) { // its own reversion fell, yet another brought it back
				out.told(Reversion{Verse: s.v, Output: s.unsaid})
			}
		case err != nil:
			out.told(Reversion{Verse: s.v, Heresy: err})
		case s.restorable():
			out.told(Reversion{Verse: s.v, Heresy: s.reinstate(ctx), Output: s.unsaid})
			restored++
		}
	}
	if restored > 1 { // the last restored may have undone the first
		for i, now := range inv.readAll(func(s *spiritStep) Reading { return s.seen(ctx) }) {
			s := inv.spirits[i]
			if !s.legible() || !now.heard() || !s.restorable() || out.fell(s.v) {
				continue
			}
			if whole, _ := s.whole(ctx, now); !whole {
				out.told(Reversion{Verse: s.v, Heresy: fmt.Errorf("the subject %q was restored, yet the restoration of another "+
					"undid it", s.v.Subject)})
			}
		}
	}
	for _, b := range inv.builtIns {
		if why := inv.forsaken(b); why != nil {
			out.told(Reversion{Verse: b.verse(), Heresy: fmt.Errorf("the subject %q no longer stands as it stood before, and "+
				"this invocation never set it, so what it held was not kept and cannot be restored: %w", b.verse().Subject, why)})
		}
	}
	out.Verdict = Reverted
	if slices.ContainsFunc(out.Reversions, func(r Reversion) bool { return r.Heresy != nil }) {
		out.Verdict = Faltered
	}
}

// whole reports whether the subject, now read to show now, shows what it
// showed before the invocation; an error tells why that can be neither told
// nor mended.
func (s *spiritStep) whole(ctx context.Context, now Reading) (bool, error) {
	if !now.heard() {
		if s.begun { // its own reversion told all there is to tell
			return false, nil
		}
		s.last = Reading{}
		return false, fmt.Errorf("the subject %q can be read no more, so none can tell whether it still shows what it "+
			"showed before", s.v.Subject)
	}
	s.last = now
	if s.begun && s.tried() {
		// Its trials prove what it was restored to, whatever its scan prints.
		got := s.opts.Reader(ctx, s.index)
		if slices.ContainsFunc(s.before.Aspects, func(a string) bool { return slices.Contains(got.Aspects, a) }) {
			s.last = got
			return true, nil
		}
		return false, nil
	}
	if alike(now, s.before) {
		return true, nil
	}
	if !s.begun && !s.restorable() {
		return false, fmt.Errorf("the subject %q no longer shows the omen %q it showed before, and no enact words are written "+
			"for an omen no aspect declares", s.v.Subject, s.before.Omen)
	}
	return false, nil
}

// tried reports whether the subject has both a scan that reads it and trials
// that prove it.
func (s *spiritStep) tried() bool {
	return s.ms.Auspex != nil && s.ms.Auspex.Scan != "" && !s.ms.Auspex.Trials.IsZero()
}

// fell reports whether the reversion of v fell.
func (o *Outcome) fell(v Verse) bool {
	return slices.ContainsFunc(o.Reversions, func(r Reversion) bool { return r.Subject == v.Subject && r.Heresy != nil })
}

// told keeps the last word on each subject: one restored anew replaces what
// its own reversion told.
func (o *Outcome) told(r Reversion) {
	i := slices.IndexFunc(o.Reversions, func(was Reversion) bool { return was.Subject != "" && was.Subject == r.Subject })
	if i < 0 {
		o.Reversions = append(o.Reversions, r)
		return
	}
	o.Reversions[i] = r
}

// restorable reports whether what the subject showed before is known, and
// can be commanded: a lexmechanic can enact any omen it shows, other enact
// words only those declared.
func (s *spiritStep) restorable() bool {
	return len(s.before.Aspects) > 0 || s.bidden != nil && s.before.Omen != ""
}

// reinstate enacts what the subject showed before the invocation, and proves
// that it shows it again.
func (s *spiritStep) reinstate(ctx context.Context) error {
	if s.at != "" {
		return fmt.Errorf("the subject %q no longer shows what it showed before, and the exalted servitor restores only "+
			"what it set itself", s.v.Subject)
	}
	omen := s.before.Omen
	if omen == "" {
		aspect := s.before.Aspects[0]
		if slices.Contains(s.before.Aspects, s.opts.Former) {
			aspect = s.opts.Former
		}
		var err error
		if omen, err = s.omenOf(aspect); err != nil {
			return err
		}
	}
	if err := s.reenact(omen); err != nil {
		return err
	}
	if whole, _ := s.whole(ctx, s.seen(ctx)); !whole {
		shown := s.last.Omen
		s.last = Reading{}
		return fmt.Errorf("the subject %q shows the omen %q once restored; it showed %q before", s.v.Subject, shown, omen)
	}
	return nil
}
