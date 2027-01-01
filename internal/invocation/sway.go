package invocation

import (
	"context"
	"fmt"
	"slices"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// A rite of aspects declares the omens its subjects shall show, and they
// shall all show them at its end, in whatever order they are written. Yet
// one machine-spirit of a lexmechanic may sway another: recalling a preset
// brings its own mutes. The lexicon tells which sway which, never in a
// circle, so that
//
//   - a subject is set after every subject that sways it, else in written
//     order;
//   - a subject found in its omen is set nonetheless when a changing subject
//     sways it, for what it was read to show may no longer be so;
//   - a reversion restores them in the same order, and restores a swayed
//     subject even when its own turn never came;
//   - once all is set, every machine-spirit is proven once more.

// sways reports whether setting s may change the omen o shows.
func (s *spiritStep) sways(o *spiritStep) bool {
	return s.bidden != nil && o.bidden != nil && s.bidden.name == o.bidden.name &&
		s.bidden.Sways(s.bidden.spirit[0], o.bidden.spirit[0])
}

// swaysStep is sways of any two steps: only machine-spirits of lexmechanics
// sway.
func swaysStep(a, b performer) bool {
	s, ok := a.(*spiritStep)
	o, also := b.(*spiritStep)
	return ok && also && s.sways(o)
}

// arranged is the order 0 … n-1 in which every one follows those that come
// before it, and keeps its place otherwise.
func arranged(n int, before func(i, j int) bool) []int {
	order, placed := make([]int, 0, n), make([]bool, n)
	for len(order) < n {
		next := -1
		for j := 0; j < n && next < 0; j++ {
			ready := !placed[j]
			for i := 0; i < n && ready; i++ {
				ready = placed[i] || i == j || !before(i, j)
			}
			if ready {
				next = j
			}
		}
		if next < 0 { // a circle, which no lexicon may hold
			next = slices.Index(placed, false)
		}
		order, placed[next] = append(order, next), true
	}
	return order
}

// arrange orders the subjects examined, and sets those that a changing one
// sways among the changing. What remains unchanged is kept as idle.
func (inv *Invocation) arrange(subjects []examined) (order []int) {
	order = arranged(len(subjects), func(i, j int) bool { return swaysStep(subjects[i].step, subjects[j].step) })
	for at, i := range order {
		s, ok := subjects[i].step.(*spiritStep)
		if !ok || subjects[i].foresight.Plan.Changing {
			continue
		}
		f := subjects[i].foresight
		for _, j := range order[:at] {
			if by, ok := subjects[j].step.(*spiritStep); ok && by.sways(s) {
				f.Plan.Changing, f.Plan.Swayed = true, by.v.Subject
				sp := s.speech
				f.Speech = &sp
				break
			}
		}
		if !f.Plan.Changing {
			subjects[i].step = nil
			inv.idle = append(inv.idle, s)
		}
	}
	return order
}

// undone are the steps to revert when the step at from fell: those performed,
// in reverse order, and every subject swayed by one of them; each after the
// subjects that sway it.
func undone(steps []performer, idle []*spiritStep, from int) []performer {
	var out []performer
	for j := from; j >= 0; j-- {
		out = append(out, steps[j])
	}
	swayed := func(s *spiritStep) bool {
		return s.swayed || slices.ContainsFunc(steps[:from+1], func(p performer) bool {
			by, ok := p.(*spiritStep)
			return ok && by.begun && by.sways(s)
		})
	}
	later := slices.Clone(idle)
	for _, p := range steps[from+1:] {
		if s, ok := p.(*spiritStep); ok {
			later = append(later, s)
		}
	}
	for _, s := range later {
		if swayed(s) {
			s.swayed = true
			out = append(out, s)
		}
	}
	order := arranged(len(out), func(i, j int) bool { return swaysStep(out[i], out[j]) })
	arranged := make([]performer, len(out))
	for at, i := range order {
		arranged[at] = out[i]
	}
	return arranged
}

// hold proves, once every step is performed, that every machine-spirit still
// shows its omen, and returns the first that does not. The last one set was
// proven just now, and nothing is proven again when nothing was performed.
func (inv *Invocation) hold(ctx context.Context) (*spiritStep, error) {
	if inv.opts.Reader == nil || len(inv.steps) == 0 {
		return nil, nil
	}
	last, _ := inv.steps[len(inv.steps)-1].(*spiritStep)
	spirits := slices.Clone(inv.idle)
	for _, p := range inv.steps {
		if s, ok := p.(*spiritStep); ok && s != last {
			spirits = append(spirits, s)
		}
	}
	slices.SortStableFunc(spirits, func(a, b *spiritStep) int { return a.index - b.index })
	for _, s := range spirits {
		if s.unread || privileged(s.ms) {
			continue
		}
		got := inv.opts.Reader(ctx, s.index)
		switch {
		case ctx.Err() != nil:
			return s, errHalted
		case slices.Contains(got.Aspects, inv.opts.Aspect):
			continue
		}
		s.swayed = true
		shown := "no omen"
		if got.Omen != "" {
			shown = fmt.Sprintf("the omen %q", got.Omen)
		}
		return s, fmt.Errorf("the subject %q showed the omen %q, yet shows %s now that all is set: another subject or "+
			"observance of the rite, or another hand, changed it", s.v.Subject, s.omen, shown)
	}
	return nil, nil
}

// privileged reports whether only the exalted servitor may read ms.
func privileged(ms *librarium.MachineSpirit) bool { return ms.Auspex != nil && ms.Auspex.Exalted }
