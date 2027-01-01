package invocation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// A lexmechanic may ask for its master's consent before a deed that has a
// price. The servitor asks beforehand: once the pre-flight has passed and
// before anything is touched, every command about to be bidden that can be
// foreseen is foreseen, and the questions are put to the master together,
// each once. What was consented to is then bidden with consent, and nothing
// else. A question that arises only amid the liturgy is asked there; refused,
// its deed falls and the invocation is reverted.

// Question is what a lexmechanic asks its master before it goes on.
type Question struct {
	Words string
	// Askers name what asks it, as the tidings name them: one question may
	// be asked by several.
	Askers []string
}

// Interrogator puts questions to the master, all at once, and tells whether
// they consent to all. An error tells why nobody answered, which is no
// consent.
type Interrogator func(ctx context.Context, questions []Question) (bool, error)

// Consents are what the master consents to during one invocation. They
// outlive a pre-flight, for an invocation may be prepared more than once.
type Consents struct {
	all    bool // consented to everything beforehand
	ask    Interrogator
	agreed map[plea]bool
}

// plea is one question as one asker asks it. The same words of another asker
// may stand for another price, so they are another plea.
type plea struct{ lexmechanic, asker, words string }

// NewConsents readies the consents of one invocation: all tells that the
// master consented to everything as they invoked it, and ask puts to them
// what they did not; nil asks nobody.
func NewConsents(all bool, ask Interrogator) *Consents {
	return &Consents{all: all, ask: ask, agreed: map[plea]bool{}}
}

// put asks the master the pleas they did not consent to yet, each question
// once with all who ask it, and remembers what they consented to.
func (c *Consents) put(ctx context.Context, pleas []plea) error {
	var open []plea
	for _, p := range pleas {
		if c == nil || !c.agreed[p] {
			open = append(open, p)
		}
	}
	if len(open) == 0 {
		return nil
	}
	u := &Unconsented{Questions: merged(open)}
	if c == nil || c.ask == nil {
		u.Unasked = errors.New("nobody was there to ask")
		return u
	}
	consented, err := c.ask(ctx, u.Questions)
	switch {
	case ctx.Err() != nil:
		return errHalted
	case err != nil:
		u.Unasked = err
		return u
	case !consented:
		return u
	}
	for _, p := range open {
		c.agreed[p] = true
	}
	return nil
}

// merged are the questions of pleas, each once with all who ask it.
func merged(pleas []plea) (qs []Question) {
	for _, p := range pleas {
		i := slices.IndexFunc(qs, func(q Question) bool { return q.Words == p.words })
		if i < 0 {
			qs, i = append(qs, Question{Words: p.words}), len(qs)
		}
		if !slices.Contains(qs[i].Askers, p.asker) {
			qs[i].Askers = append(qs[i].Askers, p.asker)
		}
	}
	return qs
}

// Unconsented is the lament of an invocation whose master withheld their
// consent, or could not be asked for it.
type Unconsented struct {
	Questions []Question
	// Unasked tells why the master gave no answer; nil when they refused.
	Unasked error
}

func (u *Unconsented) Error() string {
	var words []string
	for _, q := range u.Questions {
		words = append(words, q.Words)
	}
	asked := strings.Join(words, " ")
	if u.Unasked == nil {
		return "its master withheld their consent: " + asked
	}
	return fmt.Sprintf("it needs its master's consent, and got no answer, for %v: %s — speak it with --consent, or write "+
		"\"consent\": true beside the lexmechanic in the rite, should it never need asking", u.Unasked, asked)
}

func (u *Unconsented) Unwrap() error { return u.Unasked }

// order is a command bidden of a lexmechanic as it is spoken plainly, with
// consent, and foreseen; foreseen is nil when it cannot be foreseen.
type order struct {
	plain, consented, foreseen []string
	// granted tells that it is spoken with consent at once: the scripture
	// consents beforehand, or the master consented to everything.
	granted bool
}

func (o *order) argv() []string {
	if o.granted {
		return o.consented
	}
	return o.plain
}

// asker is a step that bids a lexmechanic.
type asker interface {
	performer
	// petition is the lexmechanic bidden, its order, and the voice it is
	// spoken with; nil when the step speaks words of its own.
	petition() (*bidden, voice)
}

// foreseeing is how long a lexmechanic may labour over what it foresees.
const foreseeing = librarium.BiddenPatience

// Questions foresees every command about to be bidden whose consent is not
// given yet, and returns what the lexmechanics ask, each question once with
// all who ask it, and of each that could not be foreseen why. Nothing is
// changed. A command that cannot be foreseen now asks when its turn comes, if
// at all.
func (inv *Invocation) Questions(ctx context.Context) (qs []Question, unforeseen []string) {
	pleas, unforeseen := inv.pleas(ctx)
	return merged(pleas), unforeseen
}

// pleas foresees the commands together, so that the slowest alone is waited
// for.
func (inv *Invocation) pleas(ctx context.Context) (pleas []plea, unforeseen []string) {
	type foreseen struct {
		plea plea
		why  string
	}
	told := make([]foreseen, len(inv.steps))
	var wg sync.WaitGroup
	for i, step := range inv.steps {
		a, ok := unwrapped[asker](step)
		if !ok {
			continue
		}
		b, v := a.petition()
		if b == nil || b.order.granted || b.order.foreseen == nil {
			continue
		}
		v.argv, v.patience = b.order.foreseen, min(v.patience, foreseeing)
		name := asking(step.verse())
		wg.Go(func() {
			if err := b.Proven(); err != nil {
				told[i].why = name + ": " + err.Error()
				return
			}
			said, answer, mark, err := b.awaken(ctx, v)
			switch {
			case mark == markNeedsConsent:
				told[i].plea = plea{b.name, name, answer}
			case err != nil:
				if last := plain(lastLine(said)); last != "" {
					told[i].why = name + ": " + last
				} else {
					told[i].why = name + ": " + err.Error()
				}
			}
		})
	}
	wg.Wait()
	for _, t := range told {
		if t.plea.words != "" {
			pleas = append(pleas, t.plea)
		}
		if t.why != "" {
			unforeseen = append(unforeseen, t.why)
		}
	}
	return pleas, unforeseen
}

func lastLine(said string) string {
	said = strings.TrimSpace(said)
	return said[strings.LastIndex(said, "\n")+1:]
}

// asking names who asks: the subject, the observance, or the verse. A subject
// and an observance may share one name, so it tells which of them it is.
func asking(v Verse) string {
	switch {
	case v.Subject != "":
		return "subject " + v.Subject
	case v.Observance != "":
		return "observance " + v.Observance
	}
	return fmt.Sprintf("verse %d", v.Number)
}

// Consent asks the master, before anything is touched, for the consents the
// invocation will need, and remembers them: what asked still asks at its turn,
// and is then answered without asking them again, unless it asks for something
// else by then. The error is *Unconsented when they are withheld.
func (inv *Invocation) Consent(ctx context.Context) error {
	pleas, _ := inv.pleas(ctx)
	if ctx.Err() != nil && len(inv.steps) > 0 && inv.foresees() {
		return errHalted
	}
	return inv.opts.Consents.put(ctx, pleas)
}

// foresees reports whether anything was to be foreseen.
func (inv *Invocation) foresees() bool {
	return slices.ContainsFunc(inv.steps, func(step performer) bool {
		a, ok := unwrapped[asker](step)
		if !ok {
			return false
		}
		b, _ := a.petition()
		return b != nil && !b.order.granted && b.order.foreseen != nil
	})
}

// unwrapped finds the T within step.
func unwrapped[T any](step performer) (T, bool) {
	for {
		if t, ok := step.(T); ok {
			return t, true
		}
		w, ok := step.(interface{ wrapped() performer })
		if !ok {
			var none T
			return none, false
		}
		step = w.wrapped()
	}
}

// plain is words on one line, without anything a terminal or a window would
// read as a command of its own: another program wrote them.
func plain(words string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), strings.ContainsRune("\u115f\u1160\u2800\u3164\uffa0", r):
			return ' ' // the last look like nothing, yet are letters or signs
		}
		return r
	}, words)), " ")
}

// awaken speaks v to the lexmechanic, and returns what it uttered, the first
// line it answered, and its death-mark: 0 for triumph, -1 when it was never
// awakened or did not end by itself.
func (b *bidden) awaken(ctx context.Context, v voice) (said, answer string, mark int, err error) {
	var heard echo
	said, err = Utter(ctx, Utterance{Argv: v.argv, Dir: v.dir, Env: v.env, Patience: v.patience, Answer: &heard})
	answer, _, _ = strings.Cut(strings.TrimSpace(string(heard.b)), "\n")
	if answer = plain(answer); answer == "" {
		answer = "It told not what for."
	}
	var dm *DeathMark
	switch {
	case err == nil:
	case errors.As(err, &dm):
		mark = dm.Mark
	default:
		mark = -1
	}
	return said, answer, mark, err
}
