package invocation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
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
	agreed map[string]bool // by the words of the question
}

// NewConsents readies the consents of one invocation: all tells that the
// master consented to everything as they invoked it, and ask puts to them
// what they did not; nil asks nobody.
func NewConsents(all bool, ask Interrogator) *Consents {
	return &Consents{all: all, ask: ask, agreed: map[string]bool{}}
}

// put asks the master qs, and remembers what they consented to.
func (c *Consents) put(ctx context.Context, qs []Question) error {
	u := &Unconsented{Questions: qs}
	if c == nil || c.ask == nil {
		u.Unasked = errors.New("nobody was there to ask")
		return u
	}
	consented, err := c.ask(ctx, qs)
	switch {
	case ctx.Err() != nil:
		return errHalted
	case err != nil:
		u.Unasked = err
		return u
	case !consented:
		return u
	}
	for _, q := range qs {
		c.agreed[q.Words] = true
	}
	return nil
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
	// granted tells that it is spoken with consent: the scripture consents
	// beforehand, the master consented to everything, or to its question.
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
// all who ask it. Nothing is changed. A command that cannot be foreseen now
// asks when its turn comes, if at all.
func (inv *Invocation) Questions(ctx context.Context) []Question {
	qs, _ := inv.questions(ctx)
	return qs
}

func (inv *Invocation) questions(ctx context.Context) (qs []Question, of map[*order]string) {
	of = map[*order]string{}
	for _, step := range inv.steps {
		a, ok := unwrapped[asker](step)
		if !ok {
			continue
		}
		b, v := a.petition()
		if b == nil || b.order.granted || b.order.foreseen == nil || b.Proven() != nil {
			continue
		}
		v.argv, v.patience = b.order.foreseen, min(v.patience, foreseeing)
		_, question, mark, _ := b.awaken(ctx, v)
		if mark != markNeedsConsent {
			continue
		}
		of[&b.order] = question
		if inv.opts.Consents != nil && inv.opts.Consents.agreed[question] {
			continue
		}
		name := asking(step.verse())
		if i := slices.IndexFunc(qs, func(q Question) bool { return q.Words == question }); i >= 0 {
			qs[i].Askers = append(qs[i].Askers, name)
			continue
		}
		qs = append(qs, Question{Words: question, Askers: []string{name}})
	}
	return qs, of
}

// asking names who asks: the subject, the observance, or the verse.
func asking(v Verse) string {
	switch {
	case v.Subject != "":
		return v.Subject
	case v.Observance != "":
		return v.Observance
	}
	return fmt.Sprintf("verse %d", v.Number)
}

// Consent asks the master, before anything is touched, for the consents the
// invocation will need, and grants them to what asked. The error is
// *Unconsented when they are withheld.
func (inv *Invocation) Consent(ctx context.Context) error {
	qs, of := inv.questions(ctx)
	if len(qs) > 0 {
		if err := inv.opts.Consents.put(ctx, qs); err != nil {
			return err
		}
	}
	for o := range of {
		o.granted = true
	}
	return nil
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
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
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
	answer = plain(answer)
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
