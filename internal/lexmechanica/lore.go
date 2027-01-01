package lexmechanica

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/nerdwave-nick/lexmechanic"
	"github.com/nerdwave-nick/nwcli"

	"github.com/nerdwave-nick/servitor/internal/librarium"
)

// Lore is what a lexmechanic tells of itself, as the cogitator offers it to
// whoever writes a rite: its machine-spirits, what tells them apart, the
// omens they show, and the incantations they answer to.

// Operand is one word a machine-spirit or incantation takes after its name.
type Operand struct {
	Name  string
	Value nwcli.ValueDescription
	// Optional tells that it may be left out, by the brackets of its usage.
	Optional bool
}

// Incanted is an incantation of a machine-spirit, or its enact, as an edict
// or observance speaks it.
type Incanted struct {
	Name, Summary string
	Operands      []Operand
	// Further tells that it takes more words than its operands name.
	Further bool
}

// Spirit is a machine-spirit of a lexmechanic.
type Spirit struct {
	Name, Summary string
	Reads, Sets   bool
	Facets        []Operand
	Omen          nwcli.ValueDescription // zero unless it can be set
	Incantations  []Incanted             // its enact last, when it can be set
}

// Enlistments reads every lexmechanic enlisted, by name. What cannot be read
// is lamented and left out.
func Enlistments(env librarium.Environment) (enlisted []*Enlisted, laments []error) {
	if env == nil {
		env = os.LookupEnv
	}
	entries, err := os.ReadDir(filepath.Dir(Path(env, "x")))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			laments = append(laments, fmt.Errorf("the enlistments cannot be read: %w", err))
		}
		return nil, laments
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() || !librarium.ValidName(name) {
			continue
		}
		l, err := Summon(env, name)
		if err != nil {
			laments = append(laments, err)
			continue
		}
		enlisted = append(enlisted, l)
	}
	return enlisted, laments
}

// Name is the name the lexmechanic enlisted under.
func (e *Enlisted) Name() string { return e.Lexicon.Name }

// Summary is what the lexmechanic says of itself.
func (e *Enlisted) Summary() string {
	if s := plain(e.Lexicon.CLI.Command.Summary); s != "" {
		return s
	}
	return plain(e.Lexicon.Title)
}

// Version is the version it told as it enlisted.
func (e *Enlisted) Version() string { return plain(e.Lexicon.Version) }

// Spirits are its machine-spirits, in the order of its lexicon.
func (e *Enlisted) Spirits() []Spirit {
	var out []Spirit
	for i := range e.Lexicon.MachineSpirits {
		m := &e.Lexicon.MachineSpirits[i]
		if m.Path[0] != plain(m.Path[0]) {
			continue // what cannot be shown cannot be chosen
		}
		s := Spirit{Name: m.Path[0], Summary: plain(e.command(m.Path).Summary), Reads: m.Scan != nil, Sets: m.Enact != nil}
		if s.Reads {
			s.Facets = operands(e.command(m.Scan))
		}
		if s.Sets {
			all := operands(e.command(m.Enact))
			s.Facets, s.Omen = all[:len(all)-1], all[len(all)-1].Value
		}
		for _, in := range m.Incantations {
			c := e.command(in)
			ops := operands(c)
			s.Incantations = append(s.Incantations, Incanted{Name: in[len(in)-1], Summary: plain(c.Summary), Operands: ops,
				Further: c.Operands != nil && (c.Operands.Max == nwcli.Unlimited || c.Operands.Max > len(ops))})
		}
		if s.Sets {
			c := e.command(m.Enact)
			s.Incantations = append(s.Incantations, Incanted{Name: lexmechanic.VerbEnact, Summary: plain(c.Summary), Operands: operands(c)})
		}
		out = append(out, s)
	}
	return out
}

// Spirit is its machine-spirit of that name.
func (e *Enlisted) Spirit(name string) (Spirit, bool) {
	all := e.Spirits()
	i := slices.IndexFunc(all, func(s Spirit) bool { return s.Name == name })
	if i < 0 {
		return Spirit{}, false
	}
	return all[i], true
}

// Incantation is the incantation of that name.
func (s Spirit) Incantation(name string) (Incanted, bool) {
	i := slices.IndexFunc(s.Incantations, func(in Incanted) bool { return in.Name == name })
	if i < 0 {
		return Incanted{}, false
	}
	return s.Incantations[i], true
}

func operands(c *nwcli.CommandDescription) []Operand {
	if c.Operands == nil {
		return nil
	}
	var out []Operand
	for _, p := range c.Operands.Positions {
		v := p.Value
		v.Choices = slices.DeleteFunc(slices.Clone(v.Choices), func(c string) bool { return c == "" || c != plain(c) })
		out = append(out, Operand{Name: plain(p.Name), Value: v, Optional: bracketed(c.Operands.Usage, p.Name)})
	}
	return out
}

// bracketed reports whether usage names the operand within brackets, as in
// "ROW [N]" or "[N...]".
func bracketed(usage, name string) bool {
	within := 0
	for word := range strings.FieldsSeq(strings.NewReplacer("[", " [ ", "]", " ] ", "...", " ").Replace(usage)) {
		switch word {
		case "[":
			within++
		case "]":
			within--
		case name:
			return within > 0
		}
	}
	return false
}

// Fits tells why word may not stand where v is asked for; nil when it may,
// or when only the lexmechanic itself can tell.
func Fits(v nwcli.ValueDescription, word string) error {
	if err := fits(v, word); err != nil {
		return fmt.Errorf("it cannot be %w", err)
	}
	return nil
}

// Asked tells in words what v asks for; "" when nothing is known of it.
func Asked(v nwcli.ValueDescription) string {
	if v.Kind != "number" {
		return ""
	}
	r := v.Range
	if r == nil || r.Min == nil && r.Max == nil && r.Step == nil {
		return "a number"
	}
	told := "a number"
	if r.Min != nil || r.Max != nil {
		told += " " + bounds(*r)
	}
	if r.Step != nil {
		told += fmt.Sprintf(", in steps of %v", *r.Step)
	}
	return told
}

// Candidate is a word a lexmechanic offers, and what it says of it.
type Candidate struct{ Word, Lore string }

// The patience of a cogitator whose master is waiting for an offer, and the
// most it hears.
const (
	offering  = 2 * time.Second
	mostHeard = 256 << 10
)

// Offers asks the lexmechanic which words may follow those before: what it
// completes at a prompt. It changes nothing, and answers from what it last
// knew when its device is out of reach.
func (e *Enlisted) Offers(ctx context.Context, before []string) ([]Candidate, error) {
	heard, err := e.listen(ctx, offering, append(append([]string{lexmechanic.CompleteCommand}, before...), ""))
	if err != nil {
		return nil, err
	}
	var out []Candidate
	for _, line := range strings.Split(heard, "\n") {
		if line == "" || strings.HasPrefix(line, ":") {
			continue // the last line is a directive for the tongue
		}
		word, lore, _ := strings.Cut(line, "\t")
		if word = strings.TrimSpace(word); word == "" || word != plain(word) {
			continue // what cannot be shown cannot be chosen
		}
		out = append(out, Candidate{Word: word, Lore: plain(lore)})
	}
	return out, nil
}

// Shows asks the lexmechanic which omen the machine-spirit shows now.
func (e *Enlisted) Shows(ctx context.Context, spirit []string) (string, error) {
	argv, err := e.Scan(spirit)
	switch {
	case err != nil:
		return "", err
	case argv == nil:
		return "", fmt.Errorf("the machine-spirit %q cannot be read", spirit[0])
	}
	heard, err := e.listen(ctx, librarium.BiddenPatience, argv[1:])
	return plain(heard), err
}

// EnlistAnew bids the binary enlist again in the servitor's state. It awakens
// a binary that may no longer be the one enlisted, so only its master may ask
// for it.
func (e *Enlisted) EnlistAnew(ctx context.Context) error { return Enlist(ctx, e.Binary.Path, e.file) }

// Enlist bids the program enlist itself beside the enlistment file, or where
// the servitor of env seeks it when file is "".
func Enlist(ctx context.Context, program, file string) error {
	if file == "" {
		file = Path(os.LookupEnv, "x")
	}
	_, err := listen(ctx, librarium.BiddenPatience, []string{program, lexmechanic.Namespace, "enlist", "--state",
		filepath.Dir(filepath.Dir(file))})
	return err
}

// listen awakens the lexmechanic, whose binary must still be the one it
// enlisted with, and returns what it says.
func (e *Enlisted) listen(ctx context.Context, patience time.Duration, words []string) (string, error) {
	if err := e.Proven(); err != nil {
		return "", err
	}
	return listen(ctx, patience, append([]string{e.Binary.Path}, words...))
}

func listen(ctx context.Context, patience time.Duration, argv []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var out, lament heard
	cmd.Stdout, cmd.Stderr = &out, &lament
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 200 * time.Millisecond
	err := cmd.Run()
	switch why := plain(lament.String()); {
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return out.String(), nil
	case ctx.Err() != nil:
		return "", fmt.Errorf("it gave no answer within %v", patience)
	case why != "":
		return "", errors.New(why)
	}
	return "", err
}

// heard keeps the first mostHeard bytes spoken to it.
type heard struct{ bytes.Buffer }

func (h *heard) Write(p []byte) (int, error) {
	if room := mostHeard - h.Len(); room > 0 {
		h.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// plain is words on one line, without anything a terminal would read as a
// command of its own: another program wrote them.
func plain(words string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, words)), " ")
}
