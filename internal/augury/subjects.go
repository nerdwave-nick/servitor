package augury

import (
	"context"
	"slices"
	"sync"

	"github.com/nerdwave-nick/servitor/internal/invocation"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// readSubjects reads the omen of every subject of a rite of aspects, in
// written order. A sanctum's marker names one aspect; a
// transcription and a tether fit every aspect whose omen they match; a
// machine-spirit fits what its auspex reads. The auspexes of every subject
// labour at once, unless forgone; an exalted auspex is never spoken, and
// a machine-spirit without an auspex cannot be read. A subject that fits
// no aspect yields no omen.
func (a *Augury) readSubjects(ctx context.Context, s *seer, opts Options) {
	omens := make([]*Omen, len(s.rite.Subjects))
	a.Readings = make([]invocation.Reading, len(s.rite.Subjects))
	var spirits []int // the subjects whose auspex is to be heard
	for i, sub := range s.rite.Subjects {
		var seen []sighting
		switch m := sub.Matter.(type) {
		case *librarium.Sanctum:
			aspect, taint, ok := s.sanctum(m)
			if ok {
				seen = []sighting{{aspect: aspect}}
			}
			if taint != nil {
				a.Taint = append(a.Taint, Taint{Subject: sub.Name, Vessel: *taint})
			}
		case *librarium.MachineSpirit:
			switch {
			case opts.unread(m):
				a.Readings[i].Unread = true
			case m.Auspex != nil && m.Auspex.Exalted:
				if omens[i] = s.remembered(sub, opts); omens[i] != nil {
					o := omens[i]
					a.Readings[i] = invocation.Reading{Omen: o.Read, Aspects: o.Aspects, At: o.ReadAt, Stale: true}
				}
			default:
				spirits = append(spirits, i)
			}
		default:
			seen = s.builtIn(sub)
		}
		if len(seen) > 0 {
			omens[i] = subjectOmen(sub, readSpirit{}, aspectsOf(seen))
			a.Readings[i].Aspects = aspectsOf(seen)
		}
	}
	a.hearSpirits(ctx, s, opts, spirits, omens)
	for _, o := range omens {
		if o != nil {
			a.Omens = append(a.Omens, *o)
		}
	}
}

// builtIn returns every aspect a transcription or tether subject fits.
func (s *seer) builtIn(sub librarium.Subject) []sighting {
	switch m := sub.Matter.(type) {
	case *librarium.Transcription:
		return s.transcribed(m)
	case *librarium.Tether:
		return s.bound(m)
	}
	return nil
}

// invoked lets the seer render the omens of the aspect an invocation reads
// a state rite for with the invocation's own inscriptions.
func (s *seer) invoked(opts Options) {
	s.target, s.inscriptions = opts.Target, opts.Inscriptions
}

// ReadSubject reads the subject at index i of the rite r anew, as an
// augury reads it, while it is invoked into opts.Target: what an invocation
// proves a subject it set or restored by. A machine-spirit whose auspex
// holds trials is proven by them, even beside a scan, which only reads.
// An exalted auspex is never spoken here, nor a forgone one; a sanctum
// reads only the aspect its marker records.
func ReadSubject(ctx context.Context, r *librarium.Rite, i int, opts Options) invocation.Reading {
	return readSubject(ctx, r, i, opts, true)
}

// SeeSubject reads the subject at index i of the rite r as an augury reads it:
// as ReadSubject does, save that a machine-spirit that has a scan is read by
// it, never by its trials.
func SeeSubject(ctx context.Context, r *librarium.Rite, i int, opts Options) invocation.Reading {
	return readSubject(ctx, r, i, opts, false)
}

func readSubject(ctx context.Context, r *librarium.Rite, i int, opts Options, proving bool) invocation.Reading {
	slate, _ := ReadSlate(opts.env(), r.Name)
	s := newSeer(r, slate)
	s.invoked(opts)
	sub := r.Subjects[i]
	switch m := sub.Matter.(type) {
	case *librarium.Sanctum:
		if aspect, _, ok := s.sanctum(m); ok {
			return invocation.Reading{Aspects: []string{aspect}}
		}
	case *librarium.MachineSpirit:
		if !opts.unread(m) && (m.Auspex == nil || !m.Auspex.Exalted) && !opts.ForgoAuspex {
			read := s.spirit(sub, opts, proving).hear(ctx, opts.Places)
			return read.reading()
		}
	default:
		return invocation.Reading{Aspects: aspectsOf(s.builtIn(sub))}
	}
	return invocation.Reading{}
}

// Fitting is the reading of the machine-spirit at index i of the rite r
// showing the omens shown, as the auspex of an invocation into
// opts.Target would read them: every aspect whose omen, rendered as such
// an auspex renders it, is among them, and the omen read when it is one.
// It reads what the exalted servitor told of a privileged auspex, which
// names declared omens alone.
func Fitting(r *librarium.Rite, i int, opts Options, shown []string) invocation.Reading {
	sub := r.Subjects[i]
	if ms, ok := sub.Matter.(*librarium.MachineSpirit); !ok || ms.Auspex == nil || len(shown) == 0 {
		return invocation.Reading{}
	}
	slate, _ := ReadSlate(opts.env(), r.Name)
	s := newSeer(r, slate)
	s.invoked(opts)
	read := s.spirit(sub, opts, false).fits(shown)
	return read.reading()
}

// hearSpirits awakens the auspexes of the machine-spirits at the indices
// spirits together, and keeps the omen of each that fits an aspect at its
// index of omens. The heed tells of them alone: none, forgone, mute when
// any fitted no aspect, else heeded.
func (a *Augury) hearSpirits(ctx context.Context, s *seer, opts Options, spirits []int, omens []*Omen) {
	switch {
	case len(spirits) == 0:
		return
	case opts.ForgoAuspex:
		a.Auspex = Forgone
		for _, i := range spirits {
			omens[i] = s.remembered(s.rite.Subjects[i], opts)
		}
		return
	}
	readings := make([]readSpirit, len(spirits))
	var wg sync.WaitGroup
	for n, i := range spirits {
		hearing := s.spirit(s.rite.Subjects[i], opts, false) // prepared here: the seer is not shared
		wg.Go(func() { readings[n] = hearing.hear(ctx, opts.Places) })
	}
	wg.Wait()
	a.Auspex = Heeded
	for n, i := range spirits {
		a.Readings[i] = readings[n].reading()
		if len(readings[n].aspects) == 0 {
			a.Auspex = Mute
			continue
		}
		omens[i] = subjectOmen(s.rite.Subjects[i], readings[n], readings[n].aspects)
	}
}

func subjectOmen(sub librarium.Subject, r readSpirit, aspects []string) *Omen {
	o := &Omen{Subject: sub.Name, Designation: sub.Designation(), Read: r.omen, Aspects: aspects}
	if len(aspects) == 1 {
		o.Aspect = aspects[0]
	}
	return o
}

func aspectsOf(seen []sighting) []string {
	aspects := make([]string, len(seen))
	for i, s := range seen {
		aspects[i] = s.aspect
	}
	return aspects
}

// remembered is the omen the data-slate recorded for the machine-spirit
// sub, marked stale, where its live omen is not heard; nil when none may
// serve: during an invocation, which trusts no record (a foresight, which
// performs nothing, does), when it was recorded in another boot, or when
// it is no longer a declared omen of sub. A stale omen fits aspects as a
// live one does.
func (s *seer) remembered(sub librarium.Subject, opts Options) *Omen {
	if s.target != "" && !opts.Foreseen || s.slate == nil {
		return nil
	}
	rec, ok := s.slate.Omens[sub.Name]
	if !ok || s.slate.Boot == "" || s.slate.Boot != s.boot() {
		return nil
	}
	read := s.spirit(sub, opts, false).fits([]string{rec.Omen})
	if len(read.aspects) == 0 {
		return nil
	}
	o := subjectOmen(sub, read, read.aspects)
	o.Stale, o.ReadAt = true, rec.At
	return o
}

// boot is the boot of the machine, read once.
func (s *seer) boot() string {
	if s.booted == nil {
		b := Boot()
		s.booted = &b
	}
	return *s.booted
}

// intersect names the aspect and standing of a rite of aspects: its fitting
// aspects are those every omen fits. None corrupts it; one names its
// aspect, desecrated when the data-slate recorded another; several name
// the data-slate's aspect when it is among them, else none, the rite
// desecrated when the data-slate recorded another and dormant when it
// recorded none. Without omen the data-slate names the aspect; taint and a
// faltered last invocation weigh upon the standing (weigh). Stale
// omens alone never desecrate the rite: when its live omens would not, the
// rite is judged by them alone.
func (a *Augury) intersect(slate *Slate) {
	recorded := ""
	if slate != nil {
		recorded = slate.Aspect
	}
	a.agree(a.Omens, recorded)
	if a.Desecrated && a.Stale() {
		var live Augury
		live.agree(slices.DeleteFunc(slices.Clone(a.Omens), func(o Omen) bool { return o.Stale }), recorded)
		if !live.Desecrated {
			a.Fitting, a.Aspect, a.Standing, a.Desecrated, a.Former =
				live.Fitting, live.Aspect, live.Standing, false, ""
		}
	}
	a.weigh(slate)
}

// agree names the fitting aspects, the aspect and the standing omens agree
// on by intersection, recorded being the data-slate's aspect.
func (a *Augury) agree(omens []Omen, recorded string) {
	a.Fitting = []string{}
	if len(omens) == 0 {
		a.Aspect, a.Standing = recorded, Performed
		if recorded == "" {
			a.Standing = Dormant
		}
		return
	}
	fitting := omens[0].Aspects
	for _, o := range omens[1:] {
		fitting = slices.DeleteFunc(slices.Clone(fitting), func(aspect string) bool {
			return !slices.Contains(o.Aspects, aspect)
		})
	}
	switch {
	case len(fitting) == 0:
		a.Standing = Corrupted
	case len(fitting) == 1, !slices.Contains(fitting, recorded):
		a.Fitting, a.Standing = fitting, Dormant
		if len(fitting) == 1 {
			a.Aspect, a.Standing = fitting[0], Performed
		}
		if recorded != "" && recorded != a.Aspect {
			a.Desecrated, a.Former, a.Standing = true, recorded, Desecrated
		}
	default:
		a.Fitting, a.Aspect, a.Standing = fitting, recorded, Performed
	}
}
