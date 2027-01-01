package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/lexmechanic"
	"github.com/nerdwave-nick/nwcli"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica"
	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// kindLexmechanic is the designation the wizard offers for what a
// lexmechanic is bidden: a machine-spirit as a subject, an incantation as an
// observance or verse. The scripture knows it by those, and by the key
// "lexmechanic" within.
const kindLexmechanic librarium.Kind = -1

// bidding is what the wizard knows while it writes what a lexmechanic is
// bidden: the lexmechanics enlisted, what they answered so far, and every
// word written, also of a choice since turned away from, so that turning
// back loses nothing.
type bidding struct {
	enlisted []*lexmechanica.Enlisted
	words    map[string]string
	shape    string // what the page shown was built for
	asked    map[string]*answer
}

// answer is what a lexmechanic was asked, and what it said once it did.
type answer struct {
	done   bool
	offers []lexmechanica.Candidate
	shows  string
	err    error
}

// answeredMsg tells what a lexmechanic said to the question key.
type answeredMsg struct {
	key string
	answer
}

// enlistedMsg tells how the enlisting anew of a lexmechanic ended.
type enlistedMsg struct {
	name string
	err  error
}

// The keys under which words are kept: each belongs to the choices above it.
func spiritKey(lex string) string              { return "spirit@" + lex }
func deedKey(lex, spirit string) string        { return "deed@" + lex + "/" + spirit }
func wordKey(lex, spirit, deed string) string  { return "word@" + lex + "/" + spirit + "/" + deed + ":" }
func (b *bidding) word(k string, i int) string { return b.words[k+fmt.Sprint(i)] }

// openBidding readies the writing of what the step being written bids.
func (w *wizard) openBidding() {
	b := &bidding{words: map[string]string{}, asked: map[string]*answer{}}
	b.enlisted, _ = lexmechanica.Enlistments(nil)
	w.bid = b
	held := w.work.bidding
	lex := held.Lexmechanic
	if lex == "" && len(b.enlisted) == 1 {
		lex = b.enlisted[0].Name()
	}
	b.words["lexmechanic"] = lex
	if len(held.Spirit) == 0 {
		return
	}
	b.words["raw"] = strings.Join(held.Spirit, "\n")
	spirit, rest := held.Spirit[0], held.Spirit[1:]
	b.words[spiritKey(lex)] = spirit
	deed := ""
	if w.speaks() && len(rest) > 0 {
		deed, rest = rest[0], rest[1:]
		b.words[deedKey(lex, spirit)] = deed
	}
	k := wordKey(lex, spirit, deed)
	for i, word := range rest {
		b.words[k+fmt.Sprint(i)] = word
	}
	b.words[k+"more"] = strings.Join(rest[min(len(rest), len(w.operands())):], "\n")
}

// speaks reports whether what is written is speech, and not a subject.
func (w *wizard) speaks() bool { return w.work.kind == librarium.KindIncantation }

// lexmechanic is the lexmechanic chosen, nil while none enlisted is.
func (w *wizard) lexmechanic() *lexmechanica.Enlisted {
	if w.bid == nil {
		return nil
	}
	i := slices.IndexFunc(w.bid.enlisted, func(e *lexmechanica.Enlisted) bool { return e.Name() == w.bid.words["lexmechanic"] })
	if i < 0 {
		return nil
	}
	return w.bid.enlisted[i]
}

// bidSpirit is the machine-spirit chosen.
func (w *wizard) bidSpirit() (lexmechanica.Spirit, bool) {
	e := w.lexmechanic()
	if e == nil {
		return lexmechanica.Spirit{}, false
	}
	return e.Spirit(w.bid.words[spiritKey(e.Name())])
}

// bidDeed is the incantation chosen of it, when speech is written.
func (w *wizard) bidDeed() (lexmechanica.Incanted, bool) {
	s, ok := w.bidSpirit()
	if !ok || !w.speaks() {
		return lexmechanica.Incanted{}, false
	}
	return s.Incantation(w.bid.words[deedKey(w.bid.words["lexmechanic"], s.Name)])
}

// operands are the words asked for after the machine-spirit, or after the
// incantation; none until those are chosen.
func (w *wizard) operands() []lexmechanica.Operand {
	if w.speaks() {
		d, _ := w.bidDeed()
		return d.Operands
	}
	s, _ := w.bidSpirit()
	return s.Facets
}

// wordsAt is where the words of the choices made are kept.
func (w *wizard) wordsAt() string {
	s, _ := w.bidSpirit()
	d, _ := w.bidDeed()
	return wordKey(w.bid.words["lexmechanic"], s.Name, d.Name)
}

// bidShape tells apart the pages the choices made call for.
func (w *wizard) bidShape() string {
	s, _ := w.bidSpirit()
	d, _ := w.bidDeed()
	known := ""
	if e := w.lexmechanic(); e != nil {
		known = e.Name()
	}
	return known + "/" + s.Name + "/" + d.Name
}

// biddingPage writes what the lexmechanic is bidden: which one, the
// machine-spirit, what tells it apart or the incantation and what that is
// offered, each from what the lexmechanic itself knows.
func (w *wizard) biddingPage(m *model) tea.Cmd {
	f := newForm(m.t)
	b := w.bid
	b.shape = w.bidShape()
	var lexes []offer
	for _, e := range b.enlisted {
		lexes = append(lexes, offer{e.Name(), e.Summary()})
	}
	lex := f.addSuggest("lexmechanic", "Lexmechanic", b.words["lexmechanic"], "quad-cortex",
		"The program that knows how this is done. Those enlisted are offered.", lexes, func(s string) error {
			if s = strings.TrimSpace(s); !librarium.ValidName(s) {
				return errors.New("name a lexmechanic")
			}
			return nil
		})
	e := w.lexmechanic()
	switch {
	case e == nil && b.words["lexmechanic"] != "":
		lex.note = "It is not enlisted, so nothing is known of it: speak \"" + b.words["lexmechanic"] + " lex enlist\"."
		f.addArea("raw", "Spirit, one word per line", b.words["raw"], "Its machine-spirit, then whatever follows its name.")
		f.fields[len(f.fields)-1].validate = func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("name at least a machine-spirit")
			}
			return nil
		}
	case e != nil:
		if err := e.Proven(); err != nil {
			lex.note = "Its binary is no longer the one enlisted, so it cannot be asked: ctrl+e enlists it anew."
		}
		w.spiritFields(f, e)
	}
	f.addToggle("consent", "Consent beforehand", w.work.bidding.Consent,
		"Whatever it would ask, such as to lose unsaved changes, is granted unasked.")
	if w.speaks() {
		f.addToggle("further", "Further rites", w.work.further, "Unveil its patience and its reversion; rarely needed.")
	} else {
		f.addText("patience", "Patience", w.work.fixed["patience"], "", "Optional. How long it may labour when read or set, such as 10s.",
			validPatience)
	}
	cmd := w.setForm(m, pageBidding, 0, f)
	w.told()
	return tea.Batch(cmd, w.consult(m))
}

// spiritFields offer the machine-spirit of e, and what follows its name.
func (w *wizard) spiritFields(f *form, e *lexmechanica.Enlisted) {
	b := w.bid
	var spirits []offer
	for _, s := range e.Spirits() {
		if s.Sets && !w.speaks() || len(s.Incantations) > 0 && w.speaks() {
			spirits = append(spirits, offer{s.Name, s.Summary})
		}
	}
	held := b.words[spiritKey(e.Name())]
	f.addSuggest("spirit", "Machine-spirit", held, "", "What of it is read and set.", spirits, among("machine-spirit", spirits))
	s, ok := w.bidSpirit()
	if !ok {
		return
	}
	if w.speaks() {
		var deeds []offer
		for _, d := range s.Incantations {
			deeds = append(deeds, offer{d.Name, d.Summary})
		}
		f.addSuggest("deed", "Incantation", b.words[deedKey(e.Name(), s.Name)], "", "What it is bidden to do.", deeds,
			among("incantation", deeds))
		if _, ok := w.bidDeed(); !ok {
			return
		}
	}
	k := w.wordsAt()
	for i, op := range w.operands() {
		w.operandField(f, fmt.Sprintf("op:%d", i), strings.ToUpper(op.Name[:1])+strings.ToLower(op.Name[1:])+" of "+s.Name, b.word(k, i), op.Value)
	}
	if d, _ := w.bidDeed(); d.Further || b.words[k+"more"] != "" {
		f.addArea("more", "Further words, one per line", b.words[k+"more"], "Handed over after the others, each as one word.")
		if !d.Further {
			f.fields[len(f.fields)-1].validate = func(s string) error {
				if strings.TrimSpace(s) != "" {
					return errors.New("it takes no further words; strike them")
				}
				return nil
			}
		}
	}
}

// operandField offers one word of value v: its choices, what the
// lexmechanic itself offers, or a number within its bounds.
func (w *wizard) operandField(f *form, key, label, held string, v nwcli.ValueDescription) {
	hint := "Type to narrow what is offered."
	if asked := lexmechanica.Asked(v); asked != "" {
		hint = strings.ToUpper(asked[:1]) + asked[1:] + "."
	}
	if len(w.d.keys()) > 0 {
		hint += " An inscription may stand here too."
	}
	fl := f.addSuggest(key, label, held, "", hint, w.offersOf(v, nil, ""), fitting(v))
	fl.free = v.Kind == "number" || v.Kind == "free"
	fl.settle()
}

// offersOf are the words v may be: its choices, or those said, the one shown
// now marked, then the inscriptions of the rite.
func (w *wizard) offersOf(v nwcli.ValueDescription, said []lexmechanica.Candidate, shows string) []offer {
	var out []offer
	for _, c := range v.Choices {
		out = append(out, offer{word: c})
	}
	for _, c := range said {
		out = append(out, offer{c.Word, c.Lore})
	}
	if shows != "" {
		i := slices.IndexFunc(out, func(o offer) bool { return o.word == shows })
		if i < 0 {
			out, i = append([]offer{{word: shows}}, out...), 0
		}
		out[i].lore = strings.TrimSpace("shown now  " + out[i].lore)
	}
	for _, k := range w.d.keys() {
		out = append(out, offer{"{{inscription." + k + "}}", "what the inscription holds"})
	}
	return out
}

// among demands one of the words offered.
func among(noun string, offers []offer) func(string) error {
	return func(s string) error {
		if s = strings.TrimSpace(s); s == "" {
			return fmt.Errorf("choose its %s", noun)
		}
		if !slices.ContainsFunc(offers, func(o offer) bool { return o.word == s }) {
			return fmt.Errorf("it knows no %s %q", noun, s)
		}
		return nil
	}
}

// fitting demands a word that may stand where v is asked for; what holds a
// placeholder is judged once it is rendered.
func fitting(v nwcli.ValueDescription) func(string) error {
	return func(s string) error {
		switch s = strings.TrimSpace(s); {
		case s == "":
			return errors.New("it must be spoken")
		case strings.Contains(s, "{{"):
			return nil
		}
		return lexmechanica.Fits(v, s)
	}
}

// keepBidding keeps what the page holds, as far as it was shown.
func (w *wizard) keepBidding() {
	b, f := w.bid, w.form
	k, e, before := w.wordsAt(), w.lexmechanic(), b.words["lexmechanic"]
	s, _ := w.bidSpirit()
	for _, fl := range f.fields {
		v := strings.TrimSpace(fl.value())
		switch {
		case fl.key == "raw":
			b.words["raw"] = v
		case fl.key == "lexmechanic":
			b.words["lexmechanic"] = v
		case fl.key == "spirit":
			b.words[spiritKey(before)] = v
		case fl.key == "deed":
			b.words[deedKey(before, s.Name)] = v
		case fl.key == "more":
			b.words[k+"more"] = v
		case strings.HasPrefix(fl.key, "op:"):
			b.words[k+strings.TrimPrefix(fl.key, "op:")] = v
		case fl.key == "further":
			w.work.further = fl.on
		case fl.key == "patience":
			w.work.fixed["patience"] = v
		}
	}
	w.work.bidding = &librarium.Bidding{Lexmechanic: b.words["lexmechanic"], Spirit: w.bidden(e), Consent: f.get("consent") == "true"}
}

// bidden are the words that follow the name of the lexmechanic.
func (w *wizard) bidden(e *lexmechanica.Enlisted) []string {
	b := w.bid
	if e == nil || w.lexmechanic() == nil {
		return wordLines(b.words["raw"])
	}
	s, ok := w.bidSpirit()
	if !ok {
		return wordLines(b.words[spiritKey(b.words["lexmechanic"])])
	}
	words := []string{s.Name}
	if w.speaks() {
		d, ok := w.bidDeed()
		if !ok {
			return words
		}
		words = append(words, d.Name)
	}
	k := w.wordsAt()
	for i := range w.operands() {
		if word := b.word(k, i); word != "" {
			words = append(words, word)
		}
	}
	return append(words, wordLines(b.words[k+"more"])...)
}

func wordLines(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// bidTurned follows what was written since: another choice shows the fields
// it calls for, and whatever can now be asked of the lexmechanic is asked. left
// is the field focused before: going onward from it leads to the one that
// follows it now, which may have risen just then.
func (w *wizard) bidTurned(m *model, left int) tea.Cmd {
	w.keepBidding()
	if w.bidShape() == w.bid.shape {
		w.told()
		return w.consult(m)
	}
	key, onward := w.form.fields[w.form.focus].key, 0
	if w.form.focus == left+1 {
		key, onward = w.form.fields[left].key, 1
	}
	cmd := w.biddingPage(m)
	for i, fl := range w.form.fields {
		if fl.key == key {
			return tea.Batch(cmd, w.form.setFocus(i+onward))
		}
	}
	return cmd
}

// question is something worth asking the lexmechanic: what may follow
// before, or, with reads, what the machine-spirit before shows.
type question struct {
	field  string
	before []string
	reads  bool
}

func (q question) key() string { return fmt.Sprint(q.reads) + "\x00" + strings.Join(q.before, "\x00") }

// facets are the facets written of the machine-spirit; ok is false until each
// is known to be one, for a word half written names nothing.
func (w *wizard) facets() (words []string, ok bool) {
	s, known := w.bidSpirit()
	if !known || !s.Reads {
		return nil, false
	}
	d, _ := w.bidDeed()
	if w.speaks() && d.Name != lexmechanic.VerbEnact {
		return nil, false
	}
	k := w.wordsAt()
	words = []string{s.Name}
	for i, op := range s.Facets {
		word := w.bid.word(k, i)
		if word == "" || strings.Contains(word, "{{") || lexmechanica.Fits(op.Value, word) != nil {
			return nil, false
		}
		if op.Value.Kind == "dynamic" {
			a := w.bid.asked[question{before: w.before(i)}.key()]
			if a == nil || !slices.ContainsFunc(a.offers, func(c lexmechanica.Candidate) bool { return c.Word == word }) {
				return nil, false
			}
		}
		words = append(words, word)
	}
	return words, true
}

// before are the words of a command that stand before its operand i.
func (w *wizard) before(i int) []string {
	s, _ := w.bidSpirit()
	deed := lexmechanic.VerbEnact
	if d, ok := w.bidDeed(); ok {
		deed = d.Name
	}
	words, k := []string{s.Name, deed}, w.wordsAt()
	for j := range i {
		words = append(words, w.bid.word(k, j))
	}
	return words
}

// questions are those the page shown is waiting for.
func (w *wizard) questions() []question {
	var qs []question
	add := func(field string, v nwcli.ValueDescription, i int) {
		if v.Kind != "dynamic" {
			return
		}
		before := w.before(i)
		if !slices.ContainsFunc(before, func(s string) bool { return s == "" || strings.Contains(s, "{{") }) {
			qs = append(qs, question{field: field, before: before})
		}
	}
	s, ok := w.bidSpirit()
	if !ok {
		return nil
	}
	if w.page == pageOmens {
		add("omen", s.Omen, len(s.Facets))
	} else {
		for i, op := range w.operands() {
			add(fmt.Sprintf("op:%d", i), op.Value, i)
		}
	}
	if facets, ok := w.facets(); ok {
		qs = append(qs, question{before: facets, reads: true})
	}
	return qs
}

// consult asks the lexmechanic whatever the page shown is waiting for and
// was not asked before. The answers come as they will; the page never waits.
func (w *wizard) consult(m *model) tea.Cmd {
	e := w.lexmechanic()
	if e == nil || w.page != pageBidding && w.page != pageOmens || e.Proven() != nil {
		return nil
	}
	send := m.send
	for _, q := range w.questions() {
		key := q.key()
		if w.bid.asked[key] != nil {
			continue
		}
		w.bid.asked[key] = &answer{}
		go func() {
			a := answer{done: true}
			if q.reads {
				a.shows, a.err = e.Shows(context.Background(), q.before)
			} else {
				a.offers, a.err = e.Offers(context.Background(), q.before)
			}
			send(answeredMsg{key: key, answer: a})
		}()
	}
	return nil
}

// answered keeps what the lexmechanic said, and shows it. An answer may be
// what another question waited for.
func (w *wizard) answered(m *model, msg answeredMsg) tea.Cmd {
	if w.bid == nil || w.bid.asked[msg.key] == nil {
		return nil // asked for a page since left
	}
	*w.bid.asked[msg.key] = msg.answer
	if w.form == nil || w.page != pageBidding && w.page != pageOmens {
		return nil
	}
	cmd := w.consult(m)
	w.told()
	return cmd
}

// told shows upon the page what the lexmechanic said so far.
func (w *wizard) told() {
	f := w.form
	if f == nil || w.bid == nil {
		return
	}
	s, _ := w.bidSpirit()
	shows := ""
	if facets, ok := w.facets(); ok {
		if a := w.bid.asked[question{before: facets, reads: true}.key()]; a != nil && a.done && a.err == nil {
			shows = a.shows
		}
	}
	values := map[string]nwcli.ValueDescription{}
	if w.page == pageOmens {
		values["omen"] = s.Omen
	} else {
		for i, op := range w.operands() {
			values[fmt.Sprintf("op:%d", i)] = op.Value
		}
	}
	said := map[string]*answer{}
	for _, q := range w.questions() {
		if !q.reads {
			said[q.field] = w.bid.asked[q.key()]
		}
	}
	for field, v := range values {
		marked := ""
		if d, _ := w.bidDeed(); field == "omen" || d.Name == lexmechanic.VerbEnact && field == fmt.Sprintf("op:%d", len(s.Facets)) {
			marked = shows
		}
		var offers []lexmechanica.Candidate
		note := ""
		switch a := said[field]; {
		case a == nil:
		case !a.done:
			note = "the lexmechanic is asked…"
		case a.err != nil:
			note = "the lexmechanic could not be asked: " + a.err.Error()
		default:
			offers = a.offers
		}
		for _, fl := range f.fields {
			if fl.key == field || field == "omen" && strings.HasPrefix(fl.key, "omen:") {
				f.offering(fl.key, w.offersOf(v, offers, marked))
				f.noting(fl.key, note)
			}
		}
	}
}

// showing tells what the machine-spirit written shows now, for the heading.
func (w *wizard) showing() string {
	facets, ok := w.facets()
	if !ok {
		return ""
	}
	switch a := w.bid.asked[question{before: facets, reads: true}.key()]; {
	case a == nil:
		return ""
	case !a.done:
		return "It is asked what it shows…"
	case a.err != nil:
		return "What it shows now cannot be read: " + a.err.Error()
	default:
		return fmt.Sprintf("It shows %q now.", a.shows)
	}
}

// biddenOmens is the page of the omens of a machine-spirit a lexmechanic
// knows: a field for each aspect, offering what it may show, and one for every
// aspect left empty, written under "*".
type biddenOmens struct {
	w      *wizard
	spirit lexmechanica.Spirit
}

func (w *wizard) biddenOmens(s lexmechanica.Spirit) grid { return biddenOmens{w: w, spirit: s} }

const everyOther = "omen:" + librarium.Fallback

func (g biddenOmens) page(f *form) {
	sp, v := &g.w.subject.spirit, g.spirit.Omen
	hint := "Leave it empty to bear the omen of every other aspect."
	if asked := lexmechanica.Asked(v); asked != "" {
		hint = strings.ToUpper(asked[:1]) + asked[1:] + ". " + hint
	}
	add := func(key, label, held, hint string, validate func(string) error) {
		fl := f.addSuggest(key, label, held, "", hint, g.w.offersOf(v, nil, ""), validate)
		// An empty field says something here, so nothing is taken unasked.
		fl.free = v.Kind == "number" || v.Kind == "free"
		fl.optional = true
		fl.settle()
	}
	for _, a := range g.w.d.aspectList() {
		held := sp.omens.own[a]
		if sp.named {
			held = a // each aspect was its own omen
		}
		add("omen:"+a, fmt.Sprintf("Omen of aspect %q", a), held, hint, func(s string) error {
			if strings.TrimSpace(s) != "" {
				return fitting(v)(s)
			}
			if strings.TrimSpace(f.get(everyOther)) == "" {
				return errors.New("choose its omen, or write one for every other aspect")
			}
			return nil
		})
	}
	shared := ""
	if sp.omens.hasShared && !sp.named {
		shared = sp.omens.shared
	}
	add(everyOther, "Omen of every other aspect (*)", shared, "Optional. Borne by each aspect left empty; {{aspect}} names it.",
		func(s string) error {
			if strings.TrimSpace(s) == "" {
				return nil
			}
			return fitting(v)(s)
		})
}

func (g biddenOmens) keep(f *form) {
	sp := &g.w.subject.spirit
	omens := newVaried[string](true)
	named := sp.named
	for _, a := range g.w.d.aspectList() {
		if x := strings.TrimSpace(f.get("omen:" + a)); x != "" {
			omens.own[a] = x
		}
		named = named && omens.own[a] == a
	}
	if x := strings.TrimSpace(f.get(everyOther)); x != "" {
		omens.shared, omens.hasShared, named = x, true, false
	}
	sp.omens, sp.named = omens, named
}

func (g biddenOmens) turned(*form) string { return "" }

// biddenName is a name for the subject or observance being written, told by
// what it bids, and its own among those already named.
func (w *wizard) biddenName(taken func(string) bool) string {
	name := strings.Map(func(r rune) rune {
		if librarium.ValidName("x" + string(r)) {
			return r
		}
		return '-'
	}, strings.Join(w.work.bidding.Spirit, "-"))
	name = strings.Trim(name, "-._")
	if name == "" {
		return ""
	}
	for i, n := 2, name; ; i++ {
		if !taken(n) {
			return n
		}
		n = fmt.Sprintf("%s-%d", name, i)
	}
}

// enlistAnew bids the lexmechanic chosen enlist again, after its binary was
// renewed.
func (w *wizard) enlistAnew(m *model) tea.Cmd {
	e := w.lexmechanic()
	if e == nil {
		return m.notify(toastErr, "Choose an enlisted lexmechanic first.")
	}
	send := m.send
	go func() { send(enlistedMsg{name: e.Name(), err: e.EnlistAnew(context.Background())}) }()
	return m.notify(toastInfo, "The lexmechanic "+e.Name()+" is bidden enlist anew…")
}

// enlistedAnew reads the enlistments again once it has.
func (w *wizard) enlistedAnew(m *model, msg enlistedMsg) tea.Cmd {
	if msg.err != nil {
		return m.notify(toastErr, "The lexmechanic "+msg.name+" could not be enlisted: "+msg.err.Error())
	}
	told := m.notify(toastOK, "The lexmechanic "+msg.name+" is enlisted anew.")
	if w.bid == nil || w.page != pageBidding || w.form == nil {
		return told
	}
	w.keepBidding()
	w.bid.enlisted, _ = lexmechanica.Enlistments(os.LookupEnv)
	w.bid.asked = map[string]*answer{}
	focus := w.form.fields[w.form.focus].key
	cmd := w.biddingPage(m)
	for i, fl := range w.form.fields {
		if fl.key == focus {
			return tea.Batch(told, cmd, w.form.setFocus(i))
		}
	}
	return tea.Batch(told, cmd)
}
