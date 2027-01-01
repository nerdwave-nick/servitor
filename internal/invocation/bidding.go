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
}

// bidding examines what a lexmechanic is bidden to do: its words are
// rendered, and it must be enlisted, its binary still the one enlisted.
func (p *preflight) bidding(b *librarium.Bidding) (*bidden, bool) {
	out, ok := &bidden{name: b.Lexmechanic}, true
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

// enacting is the command that brings the machine-spirit into omen, which
// is denounced where it is written when the lexmechanic does not know it.
func (p *preflight) enacting(b *bidden, ms *librarium.MachineSpirit, omen string) ([]string, bool) {
	argv, err := b.Enact(b.spirit, omen, false)
	var unknown *lexmechanica.UnknownOmen
	switch {
	case errors.As(err, &unknown) && !ms.Omens.IsZero():
		p.denounce(mapField(p, "omens", ms.Omens), "%v", err)
	case err != nil:
		p.denounce("spirit", "%v", err)
	}
	return argv, err == nil
}

// incantationBidden is the command of an incantation a lexmechanic is
// bidden.
func (p *preflight) incantationBidden(s *librarium.Incantation) performer {
	b, ok := p.bidding(s.Bidding)
	sp, okUtterance := p.utterance(s.Utterance)
	if !ok || !okUtterance {
		return nil
	}
	argv, err := b.Incantation(b.spirit, false)
	if err != nil {
		p.denounce("spirit", "%v", err)
		return nil
	}
	if sp.Reversion != "" && !p.speakable(sp.Tongue) {
		return nil
	}
	sp.Argv, sp.Lexmechanic = argv, b.name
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

// bid awakens the lexmechanic, whose binary must still be the one it
// enlisted with, with the command v holds, and tells how it fell in the
// words of its contract. touched is false when it is certain that nothing was
// changed.
func (b *bidden) bid(ctx context.Context, v voice) (said string, touched bool, err error) {
	if err := b.Proven(); err != nil {
		return "", false, err
	}
	var answer echo
	said, err = Utter(ctx, Utterance{Argv: v.argv, Dir: v.dir, Env: v.env, Patience: v.patience, Answer: &answer})
	var unawakened *Unawakened
	if errors.As(err, &unawakened) {
		return said, false, err
	}
	var mark *DeathMark
	if !errors.As(err, &mark) {
		return said, true, err
	}
	switch mark.Mark {
	case markMisspoken:
		return said, false, err
	case markNeedsConsent:
		question, _, _ := strings.Cut(strings.TrimSpace(string(answer.b)), "\n")
		return said, false, fmt.Errorf("the lexmechanic %q asks for its master's consent, and changed nothing: %s", b.name, question)
	case markUnconfirmed:
		return said, true, fmt.Errorf("the lexmechanic %q cannot tell whether its work was done", b.name)
	}
	return said, true, err
}
