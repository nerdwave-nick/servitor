package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
)

// offer is a word a suggest field offers, and what is said of it.
type offer struct{ word, lore string }

// offersShown is how many offers stand beneath a suggest field at once.
const offersShown = 7

// addSuggest adds a line that offers words as it is written: those that
// match what is typed stand beneath it, ↑ and ↓ choose among them, and enter
// or tab takes the chosen one. What no offer matches may be written all the
// same, if validate lets it pass.
func (f *form) addSuggest(key, label, value, placeholder, hint string, offers []offer, validate func(string) error) *field {
	in := textinput.New()
	in.Prompt = ""
	in.SetStyles(f.t.inputStyles())
	in.Placeholder = placeholder
	in.SetValue(value)
	fl := &field{key: key, label: label, hint: hint, kind: fieldSuggest, input: in, validate: validate, offers: offers}
	fl.settle()
	f.fields = append(f.fields, fl)
	return fl
}

// offering gives the field key its offers anew, keeping what is written.
func (f *form) offering(key string, offers []offer) {
	for _, fl := range f.fields {
		if fl.key == key && fl.kind == fieldSuggest && !slices.Equal(fl.offers, offers) {
			chosen, had := fl.chosen()
			fl.offers = offers
			if fl.settle(); !fl.taken {
				fl.typed()
			}
			if i := slices.Index(fl.matches(), chosen); had && i >= 0 {
				fl.at = i
			}
		}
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

// matches are the offers that match what is typed: first the one it spells,
// then those it begins, then those holding it, then those holding its letters
// in their order, in the word or in what is said of it. A word already taken
// offers every other one as well, beneath it.
func (fl *field) matches() []offer {
	typed := strings.ToLower(strings.TrimSpace(fl.input.Value()))
	if typed == "" || fl.taken {
		return fl.offers
	}
	ranks := make([][]offer, 5)
	for _, o := range fl.offers {
		if r := rank(o, typed); r >= 0 {
			ranks[r] = append(ranks[r], o)
		}
	}
	return slices.Concat(ranks...)
}

func rank(o offer, typed string) int {
	word := strings.ToLower(o.word)
	switch {
	case word == typed:
		return 0
	case strings.HasPrefix(word, typed):
		return 1
	case strings.Contains(word, typed):
		return 2
	case strings.Contains(strings.ToLower(o.lore), typed):
		return 3
	case scattered(word, typed):
		return 4
	}
	return -1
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

// settle chooses the offer what is written spells, else the first; none of a
// free field, or while what is written is no offer.
func (fl *field) settle() {
	fl.at, fl.taken = 0, false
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
// it is the word itself that matches and not merely what is said of it.
func (fl *field) typed() {
	fl.at, fl.taken = -1, false
	now := strings.ToLower(strings.TrimSpace(fl.input.Value()))
	if m := fl.matches(); len(m) > 0 && (now == "" && !fl.free && !fl.optional || now != "" && rank(m[0], now) <= 2 && (!fl.free || rank(m[0], now) == 0)) {
		fl.at = 0
	}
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
	if o, ok := fl.chosen(); ok {
		fl.input.SetValue(o.word)
		fl.input.CursorEnd()
		fl.err = ""
		fl.settle()
	}
}

// walk moves the choice by, around the ends.
func (fl *field) walk(by int) {
	n := len(fl.matches())
	switch {
	case n == 0:
	case fl.at < 0 && by < 0:
		fl.at = n - 1
	default:
		fl.at = (fl.at + by + n) % n
	}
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
	start := max(0, min(fl.at-offersShown/2, len(m)-offersShown))
	end := min(len(m), start+offersShown)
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
	if len(m) > offersShown {
		lines = append(lines, "    "+t.dim.Render(fmt.Sprintf("%d of %d", max(fl.at, 0)+1, len(m))))
	}
	return strings.Join(lines, "\n")
}
