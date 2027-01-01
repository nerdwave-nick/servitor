package invocation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// bidden is a lexmechanic made ready by the pre-flight: its enlistment,
// and the words of the scripture that follow its name, rendered.
type bidden struct {
	*lexmechanica.Enlisted
	name   string
	spirit []string
	order  order // what it is bidden to do; its reversion is another
	p      *Consents
	asking string // who asks, should it ask amid the liturgy
}

// bidding examines what a lexmechanic is bidden to do: its words are
// rendered, and it must be enlisted, its binary still the one enlisted.
func (p *preflight) bidding(b *librarium.Bidding) (*bidden, bool) {
	out, ok := &bidden{name: b.Lexmechanic, p: p.opts.Consents, asking: asking(p.verse(0, ""))}, true
	out.order.granted = b.Consent || p.opts.Consents != nil && p.opts.Consents.all
	for i, w := range b.Spirit {
		word, rendered := p.render(fmt.Sprintf("spirit/%d", i), w)
		out.spirit, ok = append(out.spirit, word), ok && rendered
	}
	var err error
	if out.Enlisted, err = lexmechanica.Summon(p.opts.Env, b.Lexmechanic); err == nil {
		err = out.Proven()
	}
	if err != nil {
		p.denounce("lexmechanic", "%v", err)
		return nil, false
	}
	return out, ok
}

// ordered composes the order in every manner it may be spoken; compose has
// vouched for it once already.
func (b *bidden) ordered(compose func(lexmechanica.Manner) ([]string, error)) (err error) {
	for _, m := range []struct {
		in   lexmechanica.Manner
		argv *[]string
	}{{lexmechanica.Plainly, &b.order.plain}, {lexmechanica.Consented, &b.order.consented}, {lexmechanica.Foreseen, &b.order.foreseen}} {
		if *m.argv, err = compose(m.in); err != nil {
			return err
		}
	}
	return nil
}

// enacting is the command that brings the machine-spirit into omen, which
// is denounced where it is written when the lexmechanic does not know it.
func (p *preflight) enacting(b *bidden, ms *librarium.MachineSpirit, omen string) ([]string, bool) {
	err := b.ordered(func(in lexmechanica.Manner) ([]string, error) { return b.Enact(b.spirit, omen, in) })
	var unknown *lexmechanica.UnknownOmen
	switch {
	case errors.As(err, &unknown) && !ms.Omens.IsZero():
		p.denounce(mapField(p, "omens", ms.Omens), "%v", err)
	case err != nil:
		p.denounce("spirit", "%v", err)
	}
	return b.order.argv(), err == nil
}

// incantationBidden is the command of an incantation a lexmechanic is
// bidden.
func (p *preflight) incantationBidden(s *librarium.Incantation) performer {
	b, ok := p.bidding(s.Bidding)
	sp, okUtterance := p.utterance(s.Utterance)
	if !ok || !okUtterance {
		return nil
	}
	if err := b.ordered(func(in lexmechanica.Manner) ([]string, error) { return b.Incantation(b.spirit, in) }); err != nil {
		p.denounce("spirit", "%v", err)
		return nil
	}
	if sp.Reversion != "" && !p.speakable(sp.Tongue) {
		return nil
	}
	sp.Argv, sp.Lexmechanic = b.order.argv(), b.name
	sp.Words = strings.Join(append([]string{b.name}, b.spirit...), " ")
	step := p.spoken(s.Kind(), sp).(*speaker)
	step.bidden = b
	return step
}

// The death-marks by which a lexmechanic tells more than that it fell.
const (
	markMisspoken    = 2
	markUnconfirmed  = 3
	markNeedsConsent = 4
)

// bid bids the lexmechanic carry out its order, spoken with the hall, the
// environment and the patience of v. Its binary must still be the one it
// enlisted with. Should it ask for consent, the master is asked, unless they
// consented to the same question already, and it is bidden again with their
// consent. touched is false when it is certain that nothing was changed.
func (b *bidden) bid(ctx context.Context, v voice) (said string, touched bool, err error) {
	v.argv = b.order.argv()
	said, touched, question, err := b.command(ctx, v)
	if question == "" || b.order.granted {
		return said, touched, err
	}
	if b.p == nil || !b.p.agreed[question] {
		if err := b.p.put(ctx, []Question{{Words: question, Askers: []string{b.asking}}}); err != nil {
			if errors.Is(err, errHalted) {
				return said, false, err
			}
			return said, false, fmt.Errorf("the lexmechanic %q changed nothing, for %w", b.name, err)
		}
	}
	b.order.granted = true
	v.argv = b.order.argv()
	said, touched, _, err = b.command(ctx, v)
	return said, touched, err
}

// command speaks v to the lexmechanic, and tells how it fell in the words of
// its contract; question is what it asks when it needs consent.
func (b *bidden) command(ctx context.Context, v voice) (said string, touched bool, question string, err error) {
	if err := b.Proven(); err != nil {
		return "", false, "", err
	}
	said, answer, mark, err := b.awaken(ctx, v)
	var unawakened *Unawakened
	switch {
	case errors.As(err, &unawakened):
		return said, false, "", err
	case mark == markMisspoken:
		return said, false, "", err
	case mark == markNeedsConsent:
		if answer == "" {
			answer = "it told not what for."
		}
		return said, false, answer, fmt.Errorf("the lexmechanic %q asks for its master's consent, and changed nothing: %s",
			b.name, answer)
	case mark == markUnconfirmed:
		return said, true, "", fmt.Errorf("the lexmechanic %q cannot tell whether its work was done", b.name)
	}
	return said, true, "", err
}
