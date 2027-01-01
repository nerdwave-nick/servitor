// Package lexmechanica reads the lexmechanics enlisted with the servitor
// and composes the words that bid them. A lexmechanic is a program that
// holds dominion over one thing and recites its own lexicon: its
// machine-spirits, the facets and omens of each, and the incantations it
// knows. It enlists by writing its lexicon and the sigil of its binary into
// the servitor's state (lexmechanics/<name>.json); the servitor judges a
// scripture against that lexicon without awakening anything, and never
// awakens a binary that is no longer the one enlisted.
//
// The contract is github.com/nerdwave-nick/lexmechanic, SPEC.md.
package lexmechanica

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/nerdwave-nick/lexmechanic"
	"github.com/nerdwave-nick/nwcli"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// Enlisted is a lexmechanic as its enlistment tells of it.
type Enlisted struct {
	file string // the enlistment
	lexmechanic.Enlistment
}

// Path is where the lexmechanic named name enlists.
func Path(env librarium.Environment, name string) string {
	return filepath.Join(librarium.StateDir(env), "lexmechanics", name+".json")
}

// Summon reads the enlistment of the lexmechanic named name. It awakens
// nothing, and does not judge whether its binary still is the one enlisted
// (see Proven).
func Summon(env librarium.Environment, name string) (*Enlisted, error) {
	if env == nil {
		env = os.LookupEnv
	}
	e := &Enlisted{file: Path(env, name)}
	data, err := os.ReadFile(e.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("no lexmechanic %q is enlisted with the servitor: no enlistment lies at %s — bid it "+
			"enlist by speaking \"%s lex enlist\"", name, e.file, name)
	case err != nil:
		return nil, fmt.Errorf("the enlistment of the lexmechanic %q cannot be read at %s: %w", name, e.file, err)
	}
	if err := json.Unmarshal(data, &e.Enlistment); err != nil {
		return nil, fmt.Errorf("the enlistment of the lexmechanic %q at %s is no scripture the servitor can read "+
			"(%w) — bid it enlist anew", name, e.file, err)
	}
	if err := e.Check(e.file); err != nil {
		return nil, fmt.Errorf("the enlistment of the lexmechanic %q at %s breaks the contract of lexmechanics — "+
			"bid it enlist anew:\n%w", name, e.file, err)
	}
	return e, nil
}

// proof is what a binary was when it was last found to bear its sigil.
type proof struct {
	path, sigil      string
	device, inode    uint64
	size             int64
	altered, changed int64
}

var proven sync.Map // of proof: struct{}

// Proven reports whether the binary of the lexmechanic is still the one it
// enlisted with. One proven already is not read again until it is altered.
func (e *Enlisted) Proven() error {
	b := e.Binary
	altered := func(what string) error {
		return fmt.Errorf("the binary of the lexmechanic %q at %s %s since it enlisted, so the servitor will not awaken "+
			"it — should the change be yours, bid it enlist anew by speaking \"%s lex enlist\"", e.Lexicon.Name, b.Path,
			what, b.Path)
	}
	f, err := os.Open(b.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return altered("was taken away")
	case err != nil:
		return fmt.Errorf("the binary of the lexmechanic %q at %s cannot be read to prove it: %w", e.Lexicon.Name, b.Path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("the binary of the lexmechanic %q at %s cannot be read to prove it: %w", e.Lexicon.Name, b.Path, err)
	}
	if !info.Mode().IsRegular() || info.Size() != b.Size {
		return altered("was altered")
	}
	p := proof{path: b.Path, sigil: b.SHA256, size: info.Size(), altered: info.ModTime().UnixNano()}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		p.device, p.inode, p.changed = uint64(st.Dev), st.Ino, st.Ctim.Nano()
	}
	if _, ok := proven.Load(p); ok {
		return nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("the binary of the lexmechanic %q at %s cannot be read to prove it: %w", e.Lexicon.Name, b.Path, err)
	}
	if hex.EncodeToString(h.Sum(nil)) != b.SHA256 {
		return altered("was altered")
	}
	proven.Store(p, struct{}{})
	return nil
}

// Reads reports whether the lexmechanic can read the machine-spirit, or
// does not know it: what it does not know is told as a heresy, not as a
// subject that is never read.
func (e *Enlisted) Reads(spirit []string) bool {
	m, err := e.spirit(spirit)
	return err != nil || m.Scan != nil
}

// Sways reports whether setting the machine-spirit named by may change the
// omen the one named on shows.
func (e *Enlisted) Sways(by, on string) bool { return slices.Contains(e.Lexicon.Swayed(by), on) }

// Scan is the command that prints the omen the machine-spirit shows; nil
// when the lexmechanic cannot read it. spirit names the machine-spirit and
// its facets.
func (e *Enlisted) Scan(spirit []string) ([]string, error) {
	m, err := e.spirit(spirit)
	if err != nil || m.Scan == nil {
		return nil, err
	}
	if err := e.facets(m, spirit[1:]); err != nil {
		return nil, err
	}
	return e.argv(m.Scan, spirit[1:], Plainly), nil
}

// Manner is how a command is bidden.
type Manner int

const (
	Plainly   Manner = iota // it asks for consent where it needs it
	Consented               // it goes ahead where it would otherwise ask
	Foreseen                // it changes nothing, and only tells what it would do or ask
)

// Enact is the command that brings the machine-spirit into omen; nil when
// it is to be foreseen and cannot be.
func (e *Enlisted) Enact(spirit []string, omen string, in Manner) ([]string, error) {
	m, err := e.spirit(spirit)
	if err != nil {
		return nil, err
	}
	if m.Enact == nil {
		return nil, fmt.Errorf("the machine-spirit %q of the lexmechanic %q can only be read, never set", spirit[0], e.Lexicon.Name)
	}
	if err := e.facets(m, spirit[1:]); err != nil {
		return nil, err
	}
	all := e.command(m.Enact).Operands.Positions
	if err := fits(all[len(all)-1].Value, omen); err != nil {
		return nil, &UnknownOmen{fmt.Errorf("the machine-spirit %q of the lexmechanic %q knows no omen %w", spirit[0], e.Lexicon.Name, err)}
	}
	return e.argv(m.Enact, append(slices.Clone(spirit[1:]), omen), in), nil
}

// UnknownOmen is the heresy of an omen the machine-spirit does not know.
type UnknownOmen struct{ error }

func (u *UnknownOmen) Unwrap() error { return u.error }

// Numbered reports whether the omens of the machine-spirit are numbers,
// which may be written in more than one way.
func (e *Enlisted) Numbered(spirit []string) bool {
	m, err := e.spirit(spirit)
	if err != nil || m.Enact == nil {
		return false
	}
	all := e.command(m.Enact).Operands.Positions
	return all[len(all)-1].Value.Kind == "number"
}

// Incantation is the command of an incantation: its words name the
// machine-spirit, then one of its incantations and the operands it takes,
// or "enact" with the facets and the omen. It is nil when it is to be foreseen
// and cannot be.
func (e *Enlisted) Incantation(words []string, in Manner) ([]string, error) {
	m, err := e.spirit(words)
	if err != nil {
		return nil, err
	}
	if len(words) < 2 {
		return nil, fmt.Errorf("the words name the machine-spirit %q of the lexmechanic %q, yet no incantation of it (%s)",
			words[0], e.Lexicon.Name, known(m))
	}
	if words[1] == lexmechanic.VerbEnact && m.Enact != nil {
		if len(words) < 3 {
			return nil, fmt.Errorf("the words enact the machine-spirit %q of the lexmechanic %q, yet name no omen", words[0], e.Lexicon.Name)
		}
		last := len(words) - 1
		return e.Enact(append([]string{words[0]}, words[2:last]...), words[last], in)
	}
	i := slices.IndexFunc(m.Incantations, func(in []string) bool { return len(in) == 2 && in[1] == words[1] })
	if i < 0 {
		return nil, fmt.Errorf("the machine-spirit %q of the lexmechanic %q knows no incantation %q (%s)", words[0],
			e.Lexicon.Name, words[1], known(m))
	}
	offered, ops := words[2:], e.command(m.Incantations[i]).Operands
	most := 0
	if ops != nil {
		most = ops.Max
	}
	if most != nwcli.Unlimited && len(offered) > most {
		return nil, fmt.Errorf("the incantation %q of the machine-spirit %q takes at most %d words after its name, yet %d "+
			"are written", words[1], words[0], most, len(offered))
	}
	for n, w := range offered {
		v := ops.Value
		if n < len(ops.Positions) {
			v = &ops.Positions[n].Value
		}
		if v == nil {
			continue
		}
		if err := fits(*v, w); err != nil {
			return nil, fmt.Errorf("the incantation %q of the machine-spirit %q cannot be spoken with %w", words[1], words[0], err)
		}
	}
	return e.argv(m.Incantations[i], offered, in), nil
}

// known names the incantations of m.
func known(m *lexmechanic.MachineSpirit) string {
	names := make([]string, 0, len(m.Incantations)+1)
	for _, in := range m.Incantations {
		names = append(names, in[len(in)-1])
	}
	if m.Enact != nil {
		names = append(names, lexmechanic.VerbEnact)
	}
	if len(names) == 0 {
		return "it knows none"
	}
	return "it knows " + quoted(names)
}

// spirit finds the machine-spirit the first word names.
func (e *Enlisted) spirit(words []string) (*lexmechanic.MachineSpirit, error) {
	if len(words) == 0 {
		return nil, fmt.Errorf("no machine-spirit of the lexmechanic %q is named", e.Lexicon.Name)
	}
	var names []string
	for i := range e.Lexicon.MachineSpirits {
		m := &e.Lexicon.MachineSpirits[i]
		if m.Path[0] == words[0] {
			return m, nil
		}
		names = append(names, m.Path[0])
	}
	return nil, fmt.Errorf("the lexmechanic %q knows no machine-spirit %q (it knows %s)", e.Lexicon.Name, words[0], quoted(names))
}

// facets judges the facets given for m: those its scan takes, or those its
// enact takes before the omen.
func (e *Enlisted) facets(m *lexmechanic.MachineSpirit, given []string) error {
	var want []nwcli.PositionDescription
	if m.Scan != nil {
		if ops := e.command(m.Scan).Operands; ops != nil {
			want = ops.Positions
		}
	} else if m.Enact != nil {
		all := e.command(m.Enact).Operands.Positions
		want = all[:len(all)-1]
	}
	if len(given) != len(want) {
		names := make([]string, len(want))
		for i, p := range want {
			names[i] = p.Name
		}
		needs := "has no facets"
		if len(want) > 0 {
			needs = fmt.Sprintf("is told apart by %d: %s", len(want), strings.Join(names, ", "))
		}
		return fmt.Errorf("the machine-spirit %q of the lexmechanic %q %s, yet %d are written", m.Path[0], e.Lexicon.Name,
			needs, len(given))
	}
	for i, p := range want {
		if err := fits(p.Value, given[i]); err != nil {
			return fmt.Errorf("the facet %s of the machine-spirit %q cannot be %w", p.Name, m.Path[0], err)
		}
	}
	return nil
}

// command is the command at path in the lexicon, whose Check vouches that
// it stands there.
func (e *Enlisted) command(path []string) *nwcli.CommandDescription {
	c := &e.Lexicon.CLI.Command
	for _, name := range path {
		i := slices.IndexFunc(c.Commands, func(child nwcli.CommandDescription) bool { return child.Name == name })
		c = &c.Commands[i]
	}
	return c
}

// argv is the command at path with its operands, bidden in the manner in; nil
// when it knows no such manner of being foreseen. Operands that begin with a
// dash are set apart by "--", lest they be read as runes.
func (e *Enlisted) argv(path, operands []string, in Manner) []string {
	argv := append([]string{e.Binary.Path}, path...)
	knows := func(flag string) bool {
		return slices.ContainsFunc(e.command(path).Flags, func(f nwcli.FlagDescription) bool { return f.Name == flag })
	}
	switch {
	case in == Consented && knows(lexmechanic.FlagConsent):
		argv = append(argv, "--"+lexmechanic.FlagConsent)
	case in == Foreseen && !knows(lexmechanic.FlagForesee):
		return nil
	case in == Foreseen:
		argv = append(argv, "--"+lexmechanic.FlagForesee)
	}
	if slices.ContainsFunc(operands, func(o string) bool { return strings.HasPrefix(o, "-") }) {
		argv = append(argv, "--")
	}
	return append(argv, operands...)
}

// fits judges whether word may stand where v is asked for. What only the
// lexmechanic itself can tell passes.
func fits(v nwcli.ValueDescription, word string) error {
	switch v.Kind {
	case "choice":
		if !slices.Contains(v.Choices, word) {
			return fmt.Errorf("%q (it may be %s)", word, quoted(v.Choices))
		}
	case "number":
		x, err := strconv.ParseFloat(word, 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return fmt.Errorf("%q, which is no number", word)
		}
		r := v.Range
		if r == nil {
			return nil
		}
		if r.Min != nil && x < *r.Min || r.Max != nil && x > *r.Max {
			return fmt.Errorf("%q, which lies beyond its bounds (%s)", word, bounds(*r))
		}
		if r.Step != nil {
			from := 0.0
			if r.Min != nil {
				from = *r.Min
			} else if r.Max != nil {
				from = *r.Max
			}
			if n := (x - from) / *r.Step; math.Abs(n-math.Round(n)) > 1e-6 {
				return fmt.Errorf("%q, which is no whole number of steps of %v from %v", word, *r.Step, from)
			}
		}
	}
	return nil
}

func bounds(r nwcli.RangeDescription) string {
	switch {
	case r.Min == nil:
		return fmt.Sprintf("at most %v", *r.Max)
	case r.Max == nil:
		return fmt.Sprintf("at least %v", *r.Min)
	}
	return fmt.Sprintf("from %v to %v", *r.Min, *r.Max)
}

func quoted(words []string) string {
	if len(words) == 0 {
		return "none"
	}
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = strconv.Quote(w)
	}
	return strings.Join(q, ", ")
}
