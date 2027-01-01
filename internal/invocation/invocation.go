// Package invocation performs a rite of aspects into one aspect, or
// proclaims an edict, which bears none. A rite of aspects is performed by
// its subjects (see subjects.go): only those that do not already show the
// omen of the aspect are set, each proven by a reading afresh, and its
// observances are spoken in place around them (see observances.go). An
// edict performs its liturgy, verse by verse.
//
// Prepare runs the pre-flight: it renders every placeholder, reads every
// tome afresh, and examines every vessel and tether, without changing
// anything. It plans the subjects, observances or verses one after another
// against a shadow of the machine, so each sees what those before it will
// have done. Foresee tells what the invocation would do; Perform does it in
// written order, and when step k falls it reverts steps k … 1 in reverse
// order and reports every reversion.
//
// Relative vessels, tethers, anchors and tomes resolve against the
// directory of the rite's scripture (librarium.Rite.ResolvePath).
//
// Subjects, observances and verses join the same ordered loop through the
// performer interface. Incantations, litanies and enact words are spoken by
// real processes (see speak.go); the vox-casts the rite bears as a key of
// its own, and failures, are proclaimed to the Options' Herald (see
// herald.go): progress after each subject set or verse performed, success
// at the end.
package invocation

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/nerdwave-nick/servitor/internal/librarium"
	"github.com/nerdwave-nick/servitor/internal/placeholder"
)

// Options are what one invocation is performed with. The caller resolves
// them; the invocation reads no settings, runes or data-slates itself.
type Options struct {
	Aspect string // the aspect to invoke; "" for an edict
	Former string // the aspect before; "" when unknown, and for an edict
	// Edict tells that the invocation proclaims an edict, which bears no
	// aspect: the data-slate and the chronicle record it so. It must agree
	// with the rite's own mark (librarium.Rite.Edict).
	Edict        bool
	Inscriptions map[string]string // the inscriptions of this invocation, already resolved
	// Recorded are the inscriptions on the data-slate, with which earlier
	// invocations illuminated their scripture; a transcription recognises
	// its own vessel by them too.
	Recorded map[string]string
	// Orders are the settings resolved; they give incantations and litanies
	// the tongue and patience their step and rite do not name. Zero orders
	// speak bash with librarium.DefaultPatience.
	Orders librarium.Orders
	// Env is the environment that places the enlistments of lexmechanics;
	// nil is the servitor's own.
	Env librarium.Environment
	// Consents are what the master consents to; nil consents to nothing, and
	// asks nobody.
	Consents *Consents
	// Herald hears the vox-casts and the failure of the performance; nil
	// hears nothing.
	Herald Herald
	// Readings are what every subject of a rite of aspects
	// was read to show before the invocation, in written order; a subject
	// beyond them, or a machine-spirit without an auspex, was not read.
	Readings []Reading
	// Reader reads one subject of the rite of aspects anew (its index in the
	// rite's subjects) once it is set, to prove it; nil proves no
	// machine-spirit, and each then falls.
	Reader Reader
	// Seer reads one machine-spirit as the Readings were read, by its scan
	// where it has one, while the Reader proves it by its trials; nil is the
	// Reader.
	Seer Reader
}

// Reading is what one subject of a rite of aspects was read to show.
type Reading struct {
	// Omen is the one omen a machine-spirit was read to show: what its scan
	// printed, even when that is no omen declared, or the one omen whose
	// trial succeeded; "" when none, or several.
	Omen string
	// Aspects are the aspects whose omen it shows, in the order of the
	// rite's; none when it is mute, or was not read.
	Aspects []string
	// Heard tells that the auspex gave an answer, be it an omen no aspect
	// declares; a mute one gave none.
	Heard bool
	// Unread marks a machine-spirit that cannot be read at all.
	Unread bool
	// Lament is what a lexmechanic told of why it could not read the subject;
	// "" when it read it, or told nothing.
	Lament string
	// At is when it was read; zero when the reader did not tell.
	At time.Time
	// Exalted marks a reading the exalted servitor made, the invoker
	// being unable to read the subject itself.
	Exalted bool
	// Stale marks the omen the data-slate recorded for a subject whose
	// privileged auspex was not heard: only a foresight reads one.
	Stale bool
}

// Reader reads the subject at index i of a rite of aspects's subjects anew,
// while it is invoked.
type Reader func(ctx context.Context, i int) Reading

// Verse names one step of the liturgy: its place, its kind and what its own
// key holds, rendered and resolved.
type Verse struct {
	Number int // counted from one
	Kind   librarium.Kind
	Target string
	// Exalted tells that the step is exalted: performed by the exalted
	// servitor alone, from the sanction of its master.
	Exalted bool
	// Subject names the subject of a rite of aspects the
	// verse sets; Number is then zero. A built-in subject keeps its Kind
	// and Target, a machine-spirit bears neither.
	Subject string
	// Observance names the observance of a rite of aspects
	// the verse speaks; Number is then zero, and Kind and Target are those
	// of its speech.
	Observance string
}

// performer is a step made ready by the pre-flight.
type performer interface {
	// verse names the step.
	verse() Verse
	// foresee tells what the step will do, as planned in the pre-flight.
	foresee() Foresight
	// perform does the step, capturing what it changes.
	perform(ctx context.Context) error
	// revert undoes what perform changed; reverted is false when there
	// was nothing to undo.
	revert() (reverted bool, err error)
}

// Invocation is a rite made ready to be performed into one aspect.
type Invocation struct {
	rite      *librarium.Rite
	opts      Options
	steps     []performer
	foresight []Foresight
	heresies  Heresies
	performed bool
	spirits   []*spiritStep     // every machine-spirit, in the order of their sway
	builtIns  []*builtInSubject // every other subject
	unseen    []string          // the subjects that could be read no more at the end (see hold)
	unread    []string          // the subjects the exalted servitor reads (see Unread)
}

// Prepare runs the pre-flight of rite r for opts. The returned invocation
// can always be foreseen; when the error (of type Heresies) is not nil it
// cannot be performed. r must not be heretical.
func Prepare(r *librarium.Rite, opts Options) (*Invocation, error) {
	inv := &Invocation{rite: r, opts: opts}
	if h := unfit(r, opts); h != nil {
		inv.heresies = Heresies{*h}
		return inv, inv.heresies
	}
	p := &preflight{rite: r, opts: opts, world: newShadow(), values: values(r, opts, opts.Inscriptions)}
	p.heresies = unmet(r, opts.Aspect, opts.Inscriptions)
	if !r.Edict {
		inv.subjects(p)
	}
	for i, s := range r.Liturgy { // an edict's alone
		p.index, p.exalted = i, librarium.IsExalted(s)
		if step := p.prepare(s); step != nil {
			if p.exalted {
				step = &exaltedStep{planned: step, at: p.pointer("exalted")}
			}
			inv.steps = append(inv.steps, step)
			inv.foresight = append(inv.foresight, step.foresee())
		}
	}
	inv.heresies = p.heresies
	if len(inv.heresies) > 0 {
		return inv, inv.heresies
	}
	return inv, nil
}

// unfit denounces options that do not fit r: an aspect r does not know, or
// any aspect at all for an edict, which is proclaimed by its name alone.
func unfit(r *librarium.Rite, opts Options) *Heresy {
	h := func(ptr, message string) *Heresy {
		return &Heresy{Finding: librarium.Finding{
			Severity: librarium.Heresy, Scripture: r.Path, Rite: r.Name, Position: r.Locate(ptr), Message: message,
		}}
	}
	switch {
	case r.Edict && (!opts.Edict || opts.Aspect != "" || opts.Former != ""):
		return h("/edict", fmt.Sprintf("the edict %q bears no aspect and is proclaimed whole, by its name alone; "+
			"no aspect may be invoked upon it", r.Name))
	case !r.Edict && (opts.Edict || !r.HasAspect(opts.Aspect)):
		return h("/aspects", fmt.Sprintf("the rite %q knows no aspect %q; it may be invoked only into %s",
			r.Name, opts.Aspect, quoteAll(r.Aspects)))
	}
	return nil
}

// values are the placeholder values of an invocation of r.
func values(r *librarium.Rite, opts Options, inscriptions map[string]string) placeholder.Values {
	return placeholder.Values{Aspect: opts.Aspect, Former: opts.Former, Rite: r.Name, Inscriptions: maps.Clone(inscriptions)}
}

// Foresee tells what every step that passed the pre-flight would do, in
// written order. Nothing is touched.
func (inv *Invocation) Foresee() []Foresight { return append([]Foresight{}, inv.foresight...) }

// Heresies returns what the pre-flight found.
func (inv *Invocation) Heresies() Heresies { return append(Heresies{}, inv.heresies...) }

// ErrPerformed is returned when an invocation is performed a second time.
var ErrPerformed = errors.New("this invocation has already been performed; prepare it anew")

// Perform performs the steps in written order. When step k falls, steps
// k … 1 are reverted in reverse order — the fallen step too, since it may
// have done part of its work — and a failing reversion does not stop the
// others. The error is not nil, and nothing is performed, when the
// pre-flight found heresy or the invocation was performed before.
func (inv *Invocation) Perform() (Outcome, error) { return inv.PerformContext(context.Background()) }

// PerformContext is Perform, halted when ctx is done: the incantation or
// litany being spoken is slain with its whole process group and falls, no
// further step is begun, and the steps performed are reverted as after any
// fall. Reversions are never halted; each labours within its own patience.
// An invocation holding exalted verses is refused (see PerformExalted).
func (inv *Invocation) PerformContext(ctx context.Context) (Outcome, error) {
	return inv.PerformExalted(ctx, nil)
}

// utterer is a performer whose commands utter words worth keeping.
type utterer interface {
	uttered() (said, unsaid string) // what perform and revert uttered
}

func uttered(step performer) (said, unsaid string) {
	if u, ok := step.(utterer); ok {
		return u.uttered()
	}
	return "", ""
}

// performAll performs steps in order, telling c (which may be nil) of
// every step performed and of the fall, and then finishes the work of the
// exalted servitor (finish, nil without one). A finish unheard after a
// triumph is a fall at the last exalted step: every step is reverted. Only
// then is the triumph told.
//
// When every step was performed, hold proves once more that the whole holds
// (see hold): a subject that no longer shows its omen is a fall like any
// other. After a fall, once the steps are reverted, restore restores what
// still differs (see restore). Both may be nil.
func performAll(ctx context.Context, steps []performer, c *crier, hold func(context.Context) (Verse, error),
	restore func(*Outcome), finish func() error) Outcome {
	out := Outcome{Verdict: Triumph}
	for k, step := range steps {
		begun := ctx.Err() == nil
		err := errHalted
		if begun {
			c.begin(step)
			err = step.perform(ctx)
		}
		said, _ := uttered(step)
		out.Deeds = append(out.Deeds, Deed{Verse: step.verse(), Output: said, Heresy: err})
		if err == nil {
			c.performed(step)
			continue
		}
		out.Fell = &Fall{Verse: step.verse(), Heresy: err, Output: said}
		from := k
		if !begun {
			from = k - 1 // a step never begun has nothing to revert
		}
		revertFrom(&out, steps, from, restore)
		c.fell(step.verse(), out)
		break
	}
	if out.Fell == nil && hold != nil {
		if v, err := hold(ctx); err != nil {
			out.Deeds = append(out.Deeds, Deed{Verse: v, Heresy: err})
			out.Fell = &Fall{Verse: v, Heresy: err}
			revertFrom(&out, steps, len(steps)-1, restore)
			c.fell(v, out)
		}
	}
	if finish != nil {
		err := finish()
		if last := lastExalted(steps); err != nil && out.Fell == nil && last >= 0 {
			out.Fell = &Fall{Verse: steps[last].verse(), Heresy: fmt.Errorf("the exalted servitor never heard "+
				"the finish, and reverts by itself what it performed: %w", err)}
			revertFrom(&out, steps, len(steps)-1, restore)
			c.fell(steps[last].verse(), out)
		}
	}
	c.triumphed(out)
	return out
}

// revertFrom reverts steps from … 0, in reverse order, into out, then
// restores what still differs, unless restore is nil: a failing reversion
// does not stop the others.
func revertFrom(out *Outcome, steps []performer, from int, restore func(*Outcome)) {
	out.Verdict = Reverted
	for j := from; j >= 0; j-- {
		step := steps[j]
		reverted, err := step.revert()
		if !reverted && err == nil {
			continue
		}
		_, unsaid := uttered(step)
		out.Reversions = append(out.Reversions, Reversion{Verse: step.verse(), Heresy: err, Output: unsaid})
		if err != nil {
			out.Verdict = Faltered
		}
	}
	if restore != nil {
		restore(out)
	}
}

func quoteAll(names []string) string {
	out := ""
	for i, n := range names {
		switch {
		case i == 0:
		case i == len(names)-1:
			out += " or "
		default:
			out += ", "
		}
		out += fmt.Sprintf("%q", n)
	}
	return out
}
