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
// well end by letting go of its device.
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
		if b.drifted() {
			drifted = append(drifted, drift{b.index, b.verse(), fmt.Errorf("the subject %q bore the omen of the aspect %q, yet "+
				"bears it no more now that all is set: another subject or observance of the rite, or another hand, "+
				"altered it", b.verse().Subject, b.aspect)})
		}
	}
	if len(drifted) == 0 {
		return Verse{}, nil
	}
	first := slices.MinFunc(drifted, func(a, b drift) int { return cmp.Compare(a.index, b.index) })
	return first.v, first.err
}

// restore reads every machine-spirit once more after the steps were
// reverted, and restores whatever still differs from before the invocation,
// each after those that sway it. It tells of them in out, whose verdict it
// makes anew.
func (inv *Invocation) restore(out *Outcome) {
	ctx := context.Background()
	readings := inv.readAll(func(s *spiritStep) Reading { return s.seen(ctx) })
	restored := false
	for i, s := range inv.spirits { // in the order of their sway
		if !s.legible() {
			continue
		}
		now := readings[i]
		if restored {
			now = s.seen(ctx) // one restored before it may sway it
		}
		if !now.heard() {
			if !s.begun {
				s.last = Reading{}
			}
			continue
		}
		s.last = now
		if alike(now, s.before) || !s.restorable() {
			continue
		}
		err := s.reinstate(ctx)
		restored = true
		out.told(Reversion{Verse: s.v, Heresy: err, Output: s.unsaid})
	}
	for _, b := range inv.builtIns {
		if b.idle && b.drifted() {
			out.told(Reversion{Verse: b.verse(), Heresy: fmt.Errorf("the subject %q was altered though this invocation never "+
				"set it, so what it held before was not kept and cannot be restored", b.verse().Subject)})
		}
	}
	out.Verdict = Reverted
	if slices.ContainsFunc(out.Reversions, func(r Reversion) bool { return r.Heresy != nil }) {
		out.Verdict = Faltered
	}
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
	if s.last = s.seen(ctx); !alike(s.last, s.before) {
		shown := s.last.Omen
		s.last = Reading{}
		return fmt.Errorf("the subject %q shows the omen %q once restored; it showed %q before", s.v.Subject, shown, omen)
	}
	return nil
}
