package invocation

import (
	"strconv"
	"strings"
)

// Verdict is how an invocation ended.
type Verdict string

const (
	// Triumph: every step was performed.
	Triumph Verdict = "triumph"
	// Reverted: a step fell and every reversion triumphed.
	Reverted Verdict = "reverted"
	// Faltered: a step fell and at least one reversion fell too.
	Faltered Verdict = "faltered"
)

// Outcome is how a performance ended: its verdict, every step attempted, the
// step that fell and every reversion.
type Outcome struct {
	Verdict Verdict
	// Deeds are the steps attempted, in the order performed; the last is the
	// fallen step when one fell.
	Deeds      []Deed
	Fell       *Fall       // nil when every step was performed
	Reversions []Reversion // in the order performed: from the fallen step back to the first
	// Changed names, for a rite of aspects alone, every
	// subject set and proven, in the order set: never nil for one, even
	// when nothing changed; nil for every other rite.
	Changed []string
	// Known are, for a rite of aspects alone, the omens its
	// subjects were known to show at the end of the performance, by
	// subject (see known): never nil for one; nil for every other rite.
	Known map[string]Reading
	// Unseen names, after a triumph of a rite of aspects, the subjects that
	// could be read no more once all was set, though the rite itself let go of
	// none of them: nobody can tell whether they still show their omen.
	Unseen []string
}

// UnseenWords tells of the unseen subjects; "" when every one was seen.
func (o *Outcome) UnseenWords() string {
	if len(o.Unseen) == 0 {
		return ""
	}
	named := make([]string, len(o.Unseen))
	for i, name := range o.Unseen {
		named[i] = strconv.Quote(name)
	}
	if len(named) == 1 {
		return "The subject " + named[0] + " could be read no more once all was done; none can tell whether it still shows its omen."
	}
	return "The subjects " + strings.Join(named, ", ") + " could be read no more once all was done; none can tell whether they still show their omens."
}

// Deed is one step as it was performed.
type Deed struct {
	Verse
	// Output is what an incantation or litany uttered, its standard output
	// and standard error interleaved; "" for every other step.
	Output string
	Heresy error // nil when the step was performed
}

// Fall is the step that failed and why.
type Fall struct {
	Verse
	Heresy error
	Output string // what the fallen incantation or litany uttered
}

// Reversion is the outcome of undoing one step; Heresy is nil when it
// triumphed.
type Reversion struct {
	Verse
	Heresy error
	Output string // what the reversion of an incantation or litany uttered
}
