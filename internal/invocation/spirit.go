package invocation

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica"
	"github.com/nerdwave-nick/servitor/internal/librarium"
	"github.com/nerdwave-nick/servitor/internal/placeholder"
)

// envOmen is the variable enact words hear the omen they set as.
const envOmen = "SERVITOR_OMEN"

// spirit examines a machine-spirit subject: the omen of the aspect invoked,
// the enact words that set it, and what it was read to show. It is
// unchanged when it was read to show that omen; one without an auspex, or
// whose auspex was mute, is changing. The step of an unchanged one is
// returned too, for another subject may sway it, and it is proven once all
// is set. It returns no foresight for a subject found heretical.
func (p *preflight) spirit(i int, ms *librarium.MachineSpirit) (*Foresight, performer) {
	omen, okOmen := p.omen(ms)
	sp, okUtterance := p.utterance(librarium.Utterance{Tongue: ms.Tongue, Patience: ms.Patience})
	unread := ms.Auspex == nil
	var b *bidden
	if ms.Bidding != nil {
		var ok bool
		if b, ok = p.bidding(ms.Bidding); !ok || !okOmen || !okUtterance {
			return nil, nil
		}
		if sp.Argv, ok = p.enacting(b, ms, omen); !ok {
			return nil, nil
		}
		sp.Lexmechanic, sp.Words = b.name, strings.Join(append([]string{b.name}, sp.Argv[1:]...), " ")
		scan, err := b.Scan(b.spirit)
		unread = err == nil && scan == nil
	} else {
		words, okWords := p.enact(ms, omen, okOmen)
		if !okOmen || !okUtterance || !okWords || !p.speakable(sp.Tongue) || (p.exalted && !p.exaltedTongue(sp.Tongue)) {
			return nil, nil
		}
		sp.Words, sp.Argv = words, []string{sp.Tongue, "-c", words}
	}
	read := p.reading()
	if ms.Auspex != nil && ms.Auspex.Exalted {
		p.unread = append(p.unread, p.subject)
	}
	plan := &SubjectPlan{Read: read.Omen, Target: omen, Unread: unread}
	if plan.Privileged = ms.Auspex != nil && ms.Auspex.Exalted && !read.Exalted; plan.Privileged {
		plan.Stale = read.Stale && read.Omen != ""
		if plan.Stale {
			plan.ReadAt = read.At
		}
	}
	plan.Mute = !plan.Unread && !plan.Privileged && len(read.Aspects) == 0
	plan.Changing = plan.Unread || !slices.Contains(read.Aspects, p.opts.Aspect)
	f := &Foresight{Verse: p.verse(0, ""), Plan: plan}
	if plan.Changing {
		f.Speech = &sp
	}
	step := &spiritStep{v: f.Verse, index: i, ms: ms, rite: p.rite, opts: p.opts, values: p.values, speech: sp,
		omen: omen, read: read, before: read, last: read, unread: unread, bidden: b}
	if p.exalted {
		step.at = p.pointer("exalted")
	}
	return f, step
}

// omen renders the omen the invoked aspect demands of the machine-spirit:
// the aspect's own name when it declares no omens.
func (p *preflight) omen(ms *librarium.MachineSpirit) (string, bool) {
	if ms.Omens.IsZero() {
		return p.opts.Aspect, true
	}
	text, has := ms.Omens.For(p.opts.Aspect)
	field := mapField(p, "omens", ms.Omens)
	if !has {
		p.denounce(field, "no omen is written for the aspect %q, and no \"*\" serves in its stead", p.opts.Aspect)
		return "", false
	}
	omen, ok := p.render(field, text)
	return strings.TrimSpace(omen), ok
}

// enact renders the enact words that set omen, which hear it as {{omen}}.
func (p *preflight) enact(ms *librarium.MachineSpirit, omen string, known bool) (string, bool) {
	if !known {
		return "", false
	}
	key, has := ms.Enact.Key(omen)
	text, _ := ms.Enact.For(omen)
	if !has {
		p.denounce("enact", "no enact words are written for the omen %q, and no \"*\" serves in their stead", omen)
		return "", false
	}
	words, err := enactScope(p.rite).Render(text, withOmen(p.values, omen))
	if err != nil {
		p.denounce("enact/"+key, "%s", firstHeresy(err))
		return "", false
	}
	return words, true
}

func enactScope(r *librarium.Rite) placeholder.Scope {
	scope := r.Scope()
	scope.Omen = true
	return scope
}

func withOmen(v placeholder.Values, omen string) placeholder.Values {
	v.Omen = omen
	return v
}

// spiritStep is a changing machine-spirit made ready by the pre-flight. An
// exalted one is set and restored by the exalted servitor, which speaks
// the words of the sanction, and proven by the invoker's own reading.
type spiritStep struct {
	at     string  // the JSON pointer of its "exalted"; "" when it is common
	x      Exalter // lent when it is exalted
	v      Verse
	index  int // of the subject among the rite's
	ms     *librarium.MachineSpirit
	rite   *librarium.Rite
	opts   Options
	values placeholder.Values
	speech Speech  // the enact words that set omen
	omen   string  // the omen commanded
	read   Reading // what it was read to show before it was set, which its reversion restores
	unread bool    // it cannot be read, so it is never proven
	bidden *bidden // the lexmechanic that reads and sets it; nil when words of its own do
	begun  bool
	before Reading // what it was read to show before the invocation
	last   Reading // what it was last read to show: zero when it was set and not proven
	said   string  // what perform uttered
	unsaid string  // what revert uttered
}

func (s *spiritStep) verse() Verse { return s.v }

func (s *spiritStep) foresee() Foresight {
	sp := s.speech
	return Foresight{Verse: s.v, Speech: &sp}
}

func (s *spiritStep) petition() (*bidden, voice) { return s.bidden, s.voice(nil, s.omen) }

func (s *spiritStep) uttered() (said, unsaid string) { return s.said, s.unsaid }
func (s *spiritStep) lend(x Exalter)                 { s.x = x }
func (s *spiritStep) exaltedAt() string              { return s.at }

// voice speaks argv as the enact words of omen are spoken: in the rite's
// hall, with the environment of the rite's commands and the omen.
func (s *spiritStep) voice(argv []string, omen string) voice {
	env := unomened(environ(s.rite.Dir(), false, s.values, s.rite.InscriptionKeys()))
	return voice{argv: argv, dir: s.rite.Dir(), env: append(env, envOmen+"="+omen), patience: s.speech.Patience}
}

// perform speaks the enact words, or bids the exalted servitor speak them,
// then proves the subject shows the omen commanded; a machine-spirit
// without an auspex is never proven.
func (s *spiritStep) perform(ctx context.Context) error {
	if done, err := s.weighed(ctx); done || err != nil {
		return err
	}
	s.begun, s.last = true, Reading{}
	var err error
	if s.at != "" {
		if s.x == nil {
			return errNoExalter
		}
		_, restore, unknown := s.restoration()
		if unknown != nil {
			restore = ""
		}
		var performed bool
		s.said, performed, err = s.x.Enact(s.v, restore)
		s.begun = performed || err == nil
	} else if s.bidden != nil {
		s.said, s.begun, err = s.bidden.bid(ctx, s.voice(s.speech.Argv, s.omen))
	} else {
		s.said, err = s.voice(s.speech.Argv, s.omen).speak(ctx)
	}
	if !s.begun {
		s.last = s.read
	}
	if err != nil {
		return err
	}
	return s.prove(ctx, s.opts.Aspect, s.omen)
}

// weighed reads a lexmechanic's machine-spirit when its turn comes, for what
// was performed since the invocation began may have swayed it, or awakened
// its device. It is done when it shows its omen already. One still mute
// could be neither proven nor restored, so it is left untouched. Else what it
// shows now is what its own reversion restores.
func (s *spiritStep) weighed(ctx context.Context) (done bool, err error) {
	if s.bidden == nil || !s.legible() {
		return false, nil
	}
	got := s.seen(ctx)
	switch {
	case ctx.Err() != nil:
		return false, errHalted
	case !got.heard():
		why := got.Lament
		if why == "" {
			why = "it told no omen, and nothing of why"
		}
		return false, fmt.Errorf("the lexmechanic %q cannot read the subject %q, which was left untouched: %s",
			s.bidden.name, s.v.Subject, why)
	}
	s.read, s.last = got, got
	return slices.Contains(got.Aspects, s.opts.Aspect), nil
}

// prove reads the subject anew: it must fit aspect, whose omen is omen, or
// show omen itself when it is the omen of no aspect ("").
// The reading is kept as the last only when it does.
func (s *spiritStep) prove(ctx context.Context, aspect, omen string) error {
	s.last = Reading{}
	if s.unread {
		return nil
	}
	if s.opts.Reader == nil {
		return fmt.Errorf("the subject %q cannot be read anew to prove it shows the omen %q", s.v.Subject, omen)
	}
	got := s.opts.Reader(ctx, s.index)
	if slices.Contains(got.Aspects, aspect) || aspect == "" && got.Omen == omen {
		s.last = got
		return nil
	}
	found := "no omen"
	if got.Omen != "" {
		found = fmt.Sprintf("the omen %q", got.Omen)
	}
	return fmt.Errorf("the subject %q shows %s; %q was commanded", s.v.Subject, found, omen)
}

// revert enacts the omen the subject was read to show before it was set,
// or, when it was not read to show one, the omen of the former aspect, and
// proves it. With neither it cannot be restored.
func (s *spiritStep) revert() (bool, error) {
	if !s.begun {
		return false, nil
	}
	s.last = Reading{}
	aspect, omen, err := s.restoration()
	if s.at != "" {
		return true, s.restore(aspect, omen, err)
	}
	if err != nil {
		return true, err
	}
	if err := s.reenact(omen); err != nil {
		return true, err
	}
	return true, s.prove(context.Background(), aspect, omen)
}

// reenact enacts omen to undo what was done.
func (s *spiritStep) reenact(omen string) (err error) {
	fell := func(err error) error {
		if err != nil {
			return fmt.Errorf("the restoration of the omen %q fell: %w", omen, err)
		}
		return nil
	}
	if s.bidden != nil {
		// The master bade the rite stand or fall as one, which is consent to
		// whatever undoing it costs: nobody is asked amid a reversion.
		argv, err := s.bidden.Enact(s.bidden.spirit, omen, lexmechanica.Consented)
		if err != nil {
			return fmt.Errorf("the omen %q cannot be restored: %w", omen, err)
		}
		s.unsaid, _, _, err = s.bidden.command(context.Background(), s.voice(argv, omen))
		return fell(err)
	}
	text, _ := s.ms.Enact.For(omen)
	words, err := enactScope(s.rite).Render(text, withOmen(s.values, omen))
	if err != nil {
		return fmt.Errorf("the enact words that restore the omen %q cannot be illuminated: %s", omen, firstHeresy(err))
	}
	s.unsaid, err = s.voice([]string{s.speech.Tongue, "-c", words}, omen).speak(context.Background())
	return fell(err)
}

// restore bids the exalted servitor restore the exalted machine-spirit to
// omen, whose aspect is aspect, and proves it; it hears the bidding even
// when no omen is known (unknown), so that it reverts in its turn.
func (s *spiritStep) restore(aspect, omen string, unknown error) error {
	if unknown != nil {
		omen = ""
	}
	heard, _, err := s.x.Restore(s.v, omen)
	s.unsaid = heard
	switch {
	case unknown != nil:
		return unknown
	case err != nil:
		return fmt.Errorf("the restoration of the omen %q fell: %w", omen, err)
	}
	return s.prove(context.Background(), aspect, omen)
}

// restoration is the aspect whose omen restores the subject, and that omen.
// A lexmechanic can enact whatever omen it shows, so its subject is restored
// to what it was read to show even when that is the omen of no aspect ("").
func (s *spiritStep) restoration() (aspect, omen string, err error) {
	if s.bidden != nil && s.read.Omen != "" && len(s.read.Aspects) == 0 {
		return "", s.read.Omen, nil
	}
	if s.read.Omen != "" && len(s.read.Aspects) > 0 {
		return s.read.Aspects[0], s.read.Omen, nil
	}
	former := s.opts.Former
	if former == "" {
		return "", "", fmt.Errorf("the subject %q cannot be restored: it showed no omen before it was set, and "+
			"the former aspect is unknown, so no omen is known to enact", s.v.Subject)
	}
	omen, err = s.omenOf(former)
	return former, omen, err
}

// omenOf is the omen of aspect, rendered as an invocation into it was.
func (s *spiritStep) omenOf(aspect string) (string, error) {
	if s.ms.Omens.IsZero() {
		return aspect, nil
	}
	v := placeholder.Values{Aspect: aspect, Rite: s.rite.Name, Inscriptions: s.opts.Recorded}
	if aspect == s.opts.Aspect {
		v = s.values
	}
	text, _ := s.ms.Omens.For(aspect)
	omen, err := s.rite.Scope().Render(text, v)
	if err != nil {
		return "", fmt.Errorf("the omen of the former aspect %q cannot be illuminated: %s", aspect, firstHeresy(err))
	}
	return strings.TrimSpace(omen), nil
}
