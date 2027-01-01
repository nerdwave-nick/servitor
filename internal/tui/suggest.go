package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
)

// offer is a word a suggest field offers, and what is said of it.
type offer struct{ word, lore string }

// offersShown is how many offers stand beneath a suggest field at once.
const offersShown = 7

// asTyped is said of the offer that leaves a word as it was typed.
const asTyped = "as typed"

// addSuggest adds a line that offers words as it is written: those that
// match what is typed stand beneath it, ↑ and ↓ choose among them, and enter
// or tab takes the chosen one. What no offer matches may be written all the
// same, if validate lets it pass. What the field held is never replaced
// unless it was amended, or an offer was walked to.
func (f *form) addSuggest(key, label, value, placeholder, hint string, offers []offer, validate func(string) error) *field {
	in := textinput.New()
	in.Prompt = ""
	in.SetStyles(f.t.inputStyles())
	in.Placeholder = placeholder
	in.SetValue(value)
	fl := &field{key: key, label: label, hint: hint, kind: fieldSuggest, input: in, validate: validate, offers: offers}
	fl.was = fl.value()
	fl.settle()
	f.fields = append(f.fields, fl)
	return fl
}

// offering gives the field key its offers anew, keeping what is written, and
// the offer walked to.
func (f *form) offering(key string, offers []offer) {
	fl := f.field(key)
	if fl == nil || fl.kind != fieldSuggest || slices.Equal(fl.offers, offers) {
		return
	}
	chosen, had := fl.chosen()
	walked := fl.walked && had
	fl.offers = offers
	if fl.settle(); fl.amended() && !fl.taken {
		fl.typed()
	}
	if i := slices.Index(fl.matches(), chosen); walked && i >= 0 {
		fl.at, fl.walked = i, true
	}
}

// noting tells words beneath the field key, whether or not it is focused.
func (f *form) noting(key, note string) {
	for _, fl := range f.fields {
		if fl.key == key {
			fl.note = note
		}
	}
}

// How well an offer matches what is typed.
const (
	rankSpelled   = iota // letter for letter
	rankSame             // but for its capitals
	rankBegun            // the offer begins with it
	rankHeld             // the offer holds it
	rankSaid             // what is said of the offer holds it
	rankScattered        // the offer holds its letters, in their order
	rankNone
)

// matches are the offers that match what is typed, the best first. A word
// already taken offers every other one as well, beneath it. A loose field
// offers what was typed too, for the lexmechanic may know more than it offers.
func (fl *field) matches() []offer {
	typed := strings.TrimSpace(fl.input.Value())
	if typed == "" || fl.taken {
		return fl.offers
	}
	ranks := make([][]offer, rankNone+1)
	for _, o := range fl.offers {
		r := rank(o, typed)
		ranks[r] = append(ranks[r], o)
	}
	m := slices.Concat(ranks[:rankNone]...)
	if fl.loose && fl.amended() && len(m) > 0 && len(ranks[rankSpelled]) == 0 {
		m = append(m, offer{typed, asTyped})
	}
	return m
}

func rank(o offer, typed string) int {
	word, lower := strings.ToLower(o.word), strings.ToLower(typed)
	switch {
	case o.word == typed:
		return rankSpelled
	case word == lower:
		return rankSame
	case strings.HasPrefix(word, lower):
		return rankBegun
	case strings.Contains(word, lower):
		return rankHeld
	case strings.Contains(strings.ToLower(o.lore), lower):
		return rankSaid
	case scattered(word, lower):
		return rankScattered
	}
	return rankNone
}

// scattered reports whether the letters of typed stand in word in order.
func scattered(word, typed string) bool {
	rest := []rune(typed)
	for _, r := range word {
		if len(rest) > 0 && r == rest[0] {
			rest = rest[1:]
		}
	}
	return len(rest) == 0
}

// settle chooses the offer what is written spells, else the first while
// nothing is written; none of a free field, or while what is written is no
// offer.
func (fl *field) settle() {
	fl.at, fl.taken, fl.walked = 0, false, false
	if fl.free || fl.optional || fl.input.Value() != "" {
		fl.at = -1
	}
	for i, o := range fl.offers {
		if o.word == fl.input.Value() {
			fl.at, fl.taken = i, true
		}
	}
}

// typed chooses anew once what is written was amended: the best match, when
// it is the word itself that matches and not merely what is said of it. Of a
// loose field the word must begin with what was typed, and of a free one be
// it.
func (fl *field) typed() {
	fl.at, fl.taken, fl.walked = -1, false, false
	now, m := strings.TrimSpace(fl.input.Value()), fl.matches()
	if len(m) == 0 {
		return
	}
	worst := rankHeld
	switch {
	case now == "" && (fl.free || fl.optional):
		return
	case fl.free:
		worst = rankSpelled
	case fl.loose, fl.exacting:
		worst = rankBegun
	}
	if numeric(now) && numeric(m[0].word) {
		worst = rankSpelled // -6 is not the beginning of -60
	}
	if now == "" || rank(m[0], now) <= worst {
		fl.at = 0
	}
}

// numeric reports whether word is a number written in digits.
func numeric(word string) bool {
	_, err := strconv.ParseFloat(word, 64)
	return err == nil && !strings.ContainsFunc(word, func(r rune) bool { return (r < '0' || r > '9') && !strings.ContainsRune("+-.", r) })
}

// chosen is the offer enter would take; ok is false when none matches.
func (fl *field) chosen() (offer, bool) {
	m := fl.matches()
	if fl.at < 0 || fl.at >= len(m) {
		return offer{}, false
	}
	return m[fl.at], true
}

// take writes the chosen offer, if any matches.
func (fl *field) take() {
	o, ok := fl.chosen()
	switch {
	case !ok:
		return
	case o.lore == asTyped:
		fl.vouched = o.word
		fl.at, fl.walked = -1, false
		return
	}
	fl.input.SetValue(o.word)
	fl.input.CursorEnd()
	fl.err = ""
	fl.settle()
}

// leave takes the chosen offer as the key leaves the field: enter always
// does; any other only once the field was amended, or the offer walked to;
// and ctrl+s takes of a loose or free field only what was walked to, for what
// is typed there may stand.
func (fl *field) leave(key string) {
	if fl.kind != fieldSuggest {
		return
	}
	switch {
	case fl.walked, key == "enter", key == "tab" && fl.amended(), key == "ctrl+s" && fl.amended() && !fl.loose && !fl.free:
		fl.take()
	}
}

// doubt tells once of a word typed that the lexmechanic does not offer. It
// may know it all the same, so the next key lets it pass.
func (fl *field) doubt() error {
	now := strings.TrimSpace(fl.value())
	known := slices.ContainsFunc(fl.offers, func(o offer) bool { return !strings.Contains(o.word, "{{") })
	if !fl.loose || !known || !fl.amended() || now == "" || now == fl.vouched || strings.Contains(now, "{{") ||
		slices.ContainsFunc(fl.offers, func(o offer) bool { return o.word == now }) {
		return nil
	}
	if numeric(now) && slices.ContainsFunc(fl.offers, func(o offer) bool { return numeric(o.word) }) {
		return nil // the numbers offered are examples of many
	}
	fl.vouched = now
	return fmt.Errorf("it offers no %q; the same key again keeps it as typed", now)
}

// walk moves the choice by, around the ends.
func (fl *field) walk(by int) {
	n := len(fl.matches())
	switch {
	case n == 0:
		return
	case fl.at < 0 && by < 0:
		fl.at = n - 1
	default:
		fl.at = (fl.at + by + n) % n
	}
	fl.walked = true
}

// offersView shows the offers beneath the focused field.
func (f *form) offersView(fl *field) string {
	t, m := f.t, fl.matches()
	if len(m) == 0 {
		return ""
	}
	wide := 0
	for _, o := range m {
		wide = max(wide, len([]rune(o.word)))
	}
	wide = min(wide, 28)
	room, counted := offersShown, len(m) > offersShown
	if f.height > 0 && f.height < offersShown+5 { // its label, its line, its hint, and what stands above and below
		room, counted = max(1, f.height-5), false
		if f.cramped() {
			room = max(1, f.height-4)
		}
	}
	start := max(0, min(fl.at-room/2, len(m)-room))
	end := min(len(m), start+room)
	var lines []string
	for i := start; i < end; i++ {
		word := padRight(truncate(m[i].word, wide), wide)
		lore := truncate(m[i].lore, max(10, f.width-wide-8))
		if i == fl.at {
			lines = append(lines, "  "+t.accent.Render("▸ ")+t.selected.Render(word)+"  "+t.text.Render(lore))
			continue
		}
		lines = append(lines, "    "+t.text.Render(word)+"  "+t.dim.Render(lore))
	}
	if counted {
		lines = append(lines, "    "+t.dim.Render(fmt.Sprintf("%d of %d", max(fl.at, 0)+1, len(m))))
	}
	return strings.Join(lines, "\n")
}
