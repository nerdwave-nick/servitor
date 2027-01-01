package invocation

import (
	"slices"
)

// A rite of aspects declares the omens its subjects shall show, and they
// shall all show them at its end, in whatever order they are written. Yet
// one machine-spirit of a lexmechanic may sway another: recalling a preset
// brings its own mutes. The lexicon tells which sway which, never in a
// circle, so a subject is set after every subject that sways it, else in
// written order; and one found in its omen is weighed anew when its turn
// comes, should a changing subject sway it.

// sways reports whether setting s may change the omen o shows.
func (s *spiritStep) sways(o *spiritStep) bool {
	return s.bidden != nil && o.bidden != nil && s.bidden.name == o.bidden.name &&
		s.bidden.Sways(s.bidden.spirit[0], o.bidden.spirit[0])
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

// arrange keeps every subject examined that can be proven once all is set,
// sets those a changing one sways among the changing, and orders the changing
// by their sway. The steps of those that stay unchanged are struck: they sway
// nothing, and keep their place.
func (inv *Invocation) arrange(subjects []examined) (order []int) {
	spirit := func(i int) *spiritStep {
		s, _ := subjects[i].step.(*spiritStep)
		return s
	}
	// Sway passes on, so whatever is set by sway sways nothing that the one
	// that sways it does not sway itself.
	sways := func(i, j int) bool {
		a, b := spirit(i), spirit(j)
		return a != nil && b != nil && subjects[i].foresight.Plan.Changing && a.sways(b)
	}
	swayed := map[int]string{}
	for j := range subjects {
		for i := range subjects {
			if sways(i, j) && !subjects[j].foresight.Plan.Changing && swayed[j] == "" {
				swayed[j] = spirit(i).v.Subject
			}
		}
	}
	for j, by := range swayed {
		sp := spirit(j).speech
		subjects[j].foresight.Plan.Changing, subjects[j].foresight.Plan.Swayed, subjects[j].foresight.Speech = true, by, &sp
	}
	order = arranged(len(subjects), sways)
	for _, i := range order {
		f := subjects[i].foresight
		switch step := subjects[i].step.(type) {
		case *builtInSubject:
			inv.builtIns = append(inv.builtIns, step)
		case *spiritStep:
			inv.spirits = append(inv.spirits, step)
		}
		if f != nil && !f.Plan.Changing {
			subjects[i].step = nil
		}
	}
	return order
}

// unordained denounces an order the exalted servitor would refuse: it
// performs what is exalted in written order alone, which the sway of a
// lexmechanic may not turn about.
func (inv *Invocation) unordained(p *preflight, order []int, subjects []examined, ready map[string]performer) {
	exalted := func(order []int) (items []Verse) {
		steps, _ := inv.ordained(order, subjects, ready)
		for _, step := range steps {
			if exaltedOf(step) != nil {
				items = append(items, step.verse())
			}
		}
		return items
	}
	written := make([]int, len(order))
	for i := range written {
		written[i] = i
	}
	if slices.Equal(exalted(order), exalted(written)) {
		return
	}
	for i := range subjects {
		swayed, ok := subjects[i].step.(*spiritStep)
		if !ok {
			continue
		}
		for j := i + 1; j < len(subjects); j++ {
			if by, ok := subjects[j].step.(*spiritStep); ok && by.sways(swayed) {
				p.index, p.subject = i, swayed.v.Subject
				p.denounce("spirit", "the subject %q is swayed by the subject %q and must be set after it, yet is written "+
					"before it, and this rite performs exalted deeds, which the exalted servitor performs in written "+
					"order alone — write %q before %q", swayed.v.Subject, by.v.Subject, by.v.Subject, swayed.v.Subject)
				p.subject = ""
				return
			}
		}
	}
	p.index, p.subject = 0, subjects[order[0]].foresight.Subject
	p.denounce("name", "the sway among the subjects turns exalted deeds of this rite about, which the exalted servitor "+
		"performs in written order alone — write each subject after those that sway it")
	p.subject = ""
}
