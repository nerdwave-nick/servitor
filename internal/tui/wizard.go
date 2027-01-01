package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// station is a stage of the consecration wizard: Rite → Subjects →
// Observances → Seal for a rite of aspects, or Rite → Liturgy → Seal for
// an edict.
type station int

const (
	stationRite        station = iota
	stationLiturgy             // the liturgy, or the subjects
	stationObservances         // the observances of a rite of aspects of Mark II
	stationSeal
)

// pageKind is what the wizard's current form writes.
type pageKind int

const (
	pageRite        pageKind = iota
	pageInscription          // one inscription, index
	pageEssence              // the essential fields of the step
	pageFurther              // the further rites of the step
	pageAspect               // the words of an edict's verse or an observance, spoken once
	pageOmens                // the omens of the subject, a row for each aspect
	pageAuspex               // the auspex of a machine-spirit: its scan, a trial per omen, its patience
	pageEnact                // the enact words of a machine-spirit, a row for each omen
	pageRites                // the observances a subject names as introit or recessional
	pageGuards               // the aspects an observance is spoken into and out of
	pageBidding              // what a lexmechanic is bidden
)

// wizard is the guided, full-screen flow for consecrating, amending and
// replicating rites of every form of pattern Mark II.
type wizard struct {
	d        riteDraft
	station  station
	page     pageKind
	index    int   // the inscription or aspect of the page
	form     *form // nil while the liturgy or the subjects are shown
	cursor   int   // the chosen step of the liturgy, subject or observance
	choosing bool  // the kind of a new step, or designation of a subject or observance, is being chosen
	kind     int   // the kind chosen among w.kinds()
	work     stepDraft
	widx     int // the place of work in the liturgy, subjects or observances; -1 for a new one
	// subject is the subject being written, while work holds its step;
	// observance is the observance being written, while work holds its
	// speech.
	subject    subjectDraft
	observance observanceDraft
	bid        *bidding // while the step being written bids a lexmechanic
	proposed   string   // the name last proposed for it, amended or not
	seal       *sealing
}

func (m *model) openWizard(d riteDraft) tea.Cmd {
	w := &wizard{d: d}
	m.screen = w
	return w.ritePage(m)
}

// amend opens the consecration wizard upon the rite of the row, to amend
// it (e) or to replicate it (c).
func (m *model) amend(key string, r *row) tea.Cmd {
	rite := r.rite()
	if rite == nil {
		return m.notify(toastErr, "The consecration wizard cannot read a heretical rite; purify it with o ($EDITOR) "+
			"or excommunicate it with d.")
	}
	d := riteDraftFrom(rite)
	if key == "c" {
		d.origName, d.origPath, d.name = "", "", r.name+"-copy"
	}
	return m.openWizard(d)
}

// bids reports whether the page shown writes what a lexmechanic is bidden.
func (w *wizard) bids() bool {
	return w.bid != nil && w.form != nil && (w.page == pageBidding || w.page == pageOmens)
}

func (w *wizard) fullscreen() bool { return true }

func (w *wizard) bodyHeight(m *model) int { return max(5, m.bodyH-7) }

func (w *wizard) setForm(m *model, page pageKind, index int, f *form) tea.Cmd {
	f.setWidth(min(80, m.width-8))
	f.height = w.bodyHeight(m)
	w.form, w.page, w.index = f, page, index
	return f.start()
}

func (w *wizard) update(m *model, msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case answeredMsg:
		return w, w.answered(m, msg)
	case enlistedMsg:
		return w, w.enlistedAnew(m, msg)
	}
	switch {
	case w.station == stationSeal:
		return w.updateSeal(m, msg)
	case w.form == nil && w.station == stationObservances:
		return w.updateObservances(m, msg)
	case w.form == nil && w.d.bearsSubjects():
		return w.updateSubjects(m, msg)
	case w.form == nil:
		return w.updateLiturgy(m, msg)
	}
	if k, ok := msg.(tea.KeyPressMsg); ok && w.bids() {
		if k.String() == "ctrl+r" {
			return w, w.again(m)
		}
		w.bid.sure = false
	}
	left := w.form.focus
	res, cmd := w.form.update(msg)
	switch w.page {
	case pageBidding:
		if res == formContinue {
			return w, tea.Batch(cmd, w.bidTurned(m, left))
		}
		if res == formSubmit {
			// What was taken just now may ask for more.
			if w.keepBidding(); w.bidShape() != w.bid.shape || !w.form.validateAll() {
				return w, w.bidTurned(m, w.form.focus)
			}
		}
	case pageRite:
		if key := w.riteTurned(); key != "" {
			return w, w.turnRite(m, key)
		}
	case pageOmens, pageAuspex, pageEnact:
		if key := w.gridOf(w.page).turned(w.form); key != "" {
			return w, w.turnGrid(m, key)
		}
	}
	if w.page == pageEssence && w.work.bidding == nil && bearsRelics(w.work.kind) && (w.form.get("exalted") == "true") != w.form.has("relics") {
		return w, w.turnExaltation(m)
	}
	if w.page == pageEssence && w.work.kind == librarium.KindSanctum {
		// The glyphs follow the vessel's extension unless spoken.
		glyph, closing := librarium.DefaultGlyphs(w.form.get("sanctum"))
		w.form.setPlaceholder("glyph", glyph)
		w.form.setPlaceholder("closing-glyph", closing)
	}
	switch res {
	case formCancel:
		return w.back(m)
	case formSubmit:
		return w, w.onward(m)
	}
	return w, cmd
}

// back withdraws to the page before the current one.
func (w *wizard) back(m *model) (screen, tea.Cmd) {
	if w.d.bearsSubjects() && w.page != pageRite && w.page != pageInscription {
		return w, w.course(m, -1)
	}
	switch w.page {
	case pageRite:
		return nil, m.notify(toastInfo, "The consecration is abandoned.")
	case pageInscription:
		if w.index > 0 {
			return w, w.inscriptionPage(m, w.index-1)
		}
		return w, w.ritePage(m)
	case pageEssence, pageBidding:
		w.form = nil
		return w, nil
	case pageFurther:
		return w, w.firstPage(m)
	}
	if w.work.further && hasFurther(w.work.kind) {
		return w, w.furtherPage(m)
	}
	return w, w.firstPage(m)
}

// firstPage is the page every step begins with: its essence, or what it bids
// a lexmechanic.
func (w *wizard) firstPage(m *model) tea.Cmd {
	if w.work.bidding != nil {
		return w.biddingPage(m)
	}
	return w.essencePage(m)
}

// onward keeps what the current page holds and turns to the next.
func (w *wizard) onward(m *model) tea.Cmd {
	f := w.form
	switch w.page {
	case pageRite:
		w.keepRite()
		return w.afterInscription(m, -1)
	case pageInscription:
		in := &w.d.inscriptions[w.index]
		in.purpose, in.mandatory = f.get("purpose"), f.get("mandatory") == "true"
		in.decrees = map[string]string{}
		for _, a := range append(w.d.aspectList(), librarium.Fallback) {
			in.decrees[a] = strings.TrimSpace(f.get("decree:" + a))
		}
		return w.afterInscription(m, w.index)
	}
	if w.d.bearsSubjects() {
		w.keepPage()
		return w.course(m, 1)
	}
	switch w.page {
	case pageEssence, pageBidding:
		if w.page == pageBidding {
			w.keepBidding()
		} else {
			w.keepEssence()
		}
		if w.work.further && hasFurther(w.work.kind) {
			return w.furtherPage(m)
		}
		if w.spokenOnce() == "" {
			return w.finishStep()
		}
		return w.oncePage(m)
	case pageFurther:
		w.keepFurther()
		return w.oncePage(m)
	}
	w.keepOnce()
	return w.finishStep()
}

// afterInscription turns to the inscription after i, or to the liturgy.
func (w *wizard) afterInscription(m *model, i int) tea.Cmd {
	if i+1 < len(w.d.inscriptions) {
		return w.inscriptionPage(m, i+1)
	}
	w.station, w.form = stationLiturgy, nil
	n := len(w.d.steps)
	if w.d.bearsSubjects() {
		n = len(w.d.subjects)
	}
	w.cursor = max(0, min(w.cursor, n-1))
	return nil
}

// keepFurther keeps the further rites of the step.
func (w *wizard) keepFurther() {
	for _, k := range furtherKeys[w.work.kind] {
		w.work.fixed[k] = strings.TrimSpace(w.form.get(k))
	}
}
