package rituals

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica"
	"github.com/nerdwave-nick/servitor/internal/librarium"
	"github.com/nerdwave-nick/servitor/internal/placeholder"
)

// biddings examines everything the rite bids a lexmechanic against the
// lexicon it enlisted with, awakening none: a lexmechanic not enlisted, or
// whose binary is no longer the one enlisted, is an impurity of this
// machine, while a machine-spirit, facet, omen or incantation it does not
// know is heresy.
func (e *examiner) biddings(env librarium.Environment) {
	for i, s := range e.rite.Subjects {
		if ms, ok := s.Matter.(*librarium.MachineSpirit); ok && ms.Bidding != nil {
			e.subjectBidding(env, i, ms)
		}
	}
	for i, o := range e.rite.Observances {
		if in, ok := o.Speech.(*librarium.Incantation); ok && in.Bidding != nil {
			e.incantationBidding(env, fmt.Sprintf("/observances/%d", i), in.Bidding)
		}
	}
	for i, step := range e.rite.Liturgy {
		if in, ok := step.(*librarium.Incantation); ok && in.Bidding != nil {
			e.incantationBidding(env, fmt.Sprintf("/liturgy/%d", i), in.Bidding)
		}
	}
}

// summon reads the enlistment of the lexmechanic bidden at ptr; nil when it
// cannot be judged by it.
func (e *examiner) summon(env librarium.Environment, ptr string, b *librarium.Bidding) *lexmechanica.Enlisted {
	l, err := lexmechanica.Summon(env, b.Lexmechanic)
	if err != nil {
		if e.once("lexmechanic " + b.Lexmechanic) {
			e.note(librarium.Impurity, ptr+"/lexmechanic", "%v", err)
		}
		return nil
	}
	if err := l.Proven(); err != nil && e.once("lexmechanic "+b.Lexmechanic) {
		e.note(librarium.Impurity, ptr+"/lexmechanic", "%v", err)
	}
	return l
}

// rendered is the spirit of b for aspect; ok is false when a word of it
// cannot be rendered without an invocation.
func (e *examiner) rendered(aspect string, b *librarium.Bidding) (spirit []string, ok bool) {
	for _, w := range b.Spirit {
		word, ok := e.decreed(aspect, w)
		if !ok {
			return nil, false
		}
		spirit = append(spirit, word)
	}
	return spirit, true
}

// ungiven stands for an inscription no decree gives: a word that holds it is
// known only once the rite is invoked.
const ungiven = "\x00"

// decreed renders text for aspect with the decrees of that aspect; ok is
// false when it cannot be rendered, or speaks an inscription that only an
// invocation gives.
func (e *examiner) decreed(aspect, text string) (string, bool) {
	inscriptions := map[string]string{}
	for _, in := range e.rite.Inscriptions {
		inscriptions[in.Key] = ungiven
		if v, ok := in.Decrees.For(aspect); ok && v != "" {
			inscriptions[in.Key] = v
		}
	}
	out, err := e.rite.Scope().Render(text, placeholder.Values{Aspect: aspect, Rite: e.rite.Name, Inscriptions: inscriptions})
	return strings.TrimSpace(out), err == nil && !strings.Contains(out, ungiven)
}

func (e *examiner) subjectBidding(env librarium.Environment, i int, ms *librarium.MachineSpirit) {
	l := e.summon(env, fmt.Sprintf("/subjects/%d", i), ms.Bidding)
	if l == nil {
		return
	}
	for _, aspect := range e.aspects() {
		spirit, ok := e.rendered(aspect, ms.Bidding)
		if !ok {
			continue
		}
		omen, ptr := aspect, subjectAt(i, "spirit")
		if !ms.Omens.IsZero() {
			text, _ := ms.Omens.For(aspect)
			if omen, ok = e.decreed(aspect, text); !ok {
				continue
			}
			ptr = mapPointer(subjectAt(i, "omens"), ms.Omens, aspect)
		}
		_, err := l.Enact(spirit, omen, false)
		var unknown *lexmechanica.UnknownOmen
		if err != nil && !errors.As(err, &unknown) {
			ptr = subjectAt(i, "spirit")
		}
		if err != nil && e.once(ptr+err.Error()) {
			e.note(librarium.Heresy, ptr, "%v", err)
		}
	}
}

func (e *examiner) incantationBidding(env librarium.Environment, ptr string, b *librarium.Bidding) {
	l := e.summon(env, ptr, b)
	if l == nil {
		return
	}
	for _, aspect := range e.aspects() {
		spirit, ok := e.rendered(aspect, b)
		if !ok {
			continue
		}
		if _, err := l.Incantation(spirit, false); err != nil && e.once(ptr+err.Error()) {
			e.note(librarium.Heresy, ptr+"/spirit", "%v", err)
		}
	}
}
