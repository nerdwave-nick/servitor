package librarium

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/tailscale/hujson"
)

// SettingsName is the name of the settings' scripture within a Librarium.
const SettingsName = "servitor.json"

// SettingsKeys are the keys of the settings, in the order of the codex.
var SettingsKeys = []string{"pattern", "tongue", "chronicle", "vox", "patience", "intercessor", "interrogator", SchemaKey}

// The vox of the settings: whether tidings reach the desktop.
const (
	VoxAuto       = "auto"        // the desktop hears only an invocation roused without a terminal
	VoxNotifySend = "notify-send" // the desktop hears every invocation, a terminal or none
	VoxOff        = "off"         // the desktop stays silent
)

// Voxes are the vox the settings may command.
var Voxes = []string{VoxAuto, VoxNotifySend, VoxOff}

// Settings are the servitor's standing orders as written in a Librarium's
// servitor.json (pattern Mark I). An order not written — or written in
// heresy — stays at its zero value; Resolve applies runes, the environment
// and the defaults.
type Settings struct {
	Path      string        // where the settings are kept, whether or not they exist
	Tongue    string        // "" when not written
	Chronicle string        // as written; "" when not written
	Vox       string        // one of Voxes, or "" when not written
	Patience  time.Duration // 0 when not written
	// Intercessor is one of Intercessors, or "" when not written. It is
	// judged, yet no invocation heeds it so far.
	Intercessor string
	// Interrogator is one of Interrogators, or "" when not written.
	Interrogator string
}

// SettingsPath returns where the settings of the Librarium dir are kept.
func SettingsPath(dir string) string { return filepath.Join(dir, SettingsName) }

// LoadSettings reads and examines the settings of the Librarium dir, those
// of pattern Mark I converted in memory. A Librarium without settings yields
// unwritten settings and no finding.
func LoadSettings(dir string) (*Settings, Findings) {
	s, fs, _ := loadSettings(dir)
	return s, fs
}

// loadSettings reads and examines the settings of the Librarium dir,
// converting them in memory (convertSettings).
func loadSettings(dir string) (*Settings, Findings, *Conversion) {
	path := SettingsPath(dir)
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Settings{Path: path}, nil, nil
	case err != nil:
		return &Settings{Path: path}, Findings{readHeresy(path, "", err)}, nil
	}
	s, found := ParseSettings(path, data)
	return convertSettings(s, found, data)
}

// ParseSettings reads the settings' scripture data kept at path. The
// settings are never nil: whatever cannot be read in pattern Mark I stays
// unwritten, and the findings denounce why.
func ParseSettings(path string, data []byte) (*Settings, Findings) {
	s := &Settings{Path: path}
	src := &source{path: path, data: data}
	// The settings belong to no rite: findings carry no rite's name.
	d := &decoder{src: src, rite: &Rite{}}
	ast, err := hujson.Parse(data)
	if err != nil {
		return s, Findings{{Severity: Heresy, Scripture: path, Position: syntaxPosition(err),
			Message: "the settings are malformed beyond reading here: their brackets, quotes, colons or commas " +
				"break the holy form of JSONC, and the servitor cannot heed standing orders whose very letters " +
				"are corrupt"}}
	}
	src.ast = ast
	d.decodeSettings(&src.ast, s)
	d.findings.Sort()
	return s, d.findings
}

func (d *decoder) decodeSettings(root *hujson.Value, s *Settings) {
	obj, ok := root.Value.(*hujson.Object)
	if !ok {
		d.wrongForm(root, "the settings", "one object of keys between { and }")
		return
	}
	if _, ok := d.decodePattern(root, obj); !ok {
		return
	}
	fs, _ := d.object(root, "the settings", SettingsKeys)
	if m, ok := fs.get(SchemaKey); ok {
		// Only the faithful's editors heed the schema.
		_, _ = d.str(m.val, `the "$schema" of the settings`)
	}
	if m, ok := fs.get("tongue"); ok {
		if t, ok := d.word(m.val, `the "tongue" of the settings`); ok {
			s.Tongue = t
		}
	}
	if m, ok := fs.get("chronicle"); ok {
		if c, ok := d.word(m.val, `the "chronicle" of the settings`); ok {
			s.Chronicle = c
		}
	}
	if m, ok := fs.get("vox"); ok {
		s.Vox = d.vox(m.val)
	}
	if m, ok := fs.get("patience"); ok {
		s.Patience = d.patience(m.val, `the "patience" of the settings`)
	}
	if m, ok := fs.get("intercessor"); ok {
		s.Intercessor = d.intercessor(m.val)
	}
	if m, ok := fs.get("interrogator"); ok {
		s.Interrogator = d.interrogator(m.val)
	}
}

// vox decodes the vox of the settings; "" when heretical.
func (d *decoder) vox(v *hujson.Value) string {
	s, ok := d.str(v, `the "vox" of the settings`)
	if !ok {
		return ""
	}
	if slices.Contains(Voxes, s) {
		return s
	}
	d.heresy(v, "%q is no vox the codex knows; the \"vox\" of the settings must be %q, that the desktop "+
		"hears through notify-send only an invocation roused without a terminal, %q, that it hears every "+
		"invocation, a terminal or none, or %q, that the desktop stays silent (a terminal still hears the "+
		"report)", s, VoxAuto, VoxNotifySend, VoxOff)
	return ""
}

// The intercessors of the settings: who vouches for the master before an
// exalted servitor is raised.
const (
	IntercessorAuto   = "auto" // chosen by whether a terminal attends the invocation
	IntercessorSudo   = "sudo"
	IntercessorRun0   = "run0"
	IntercessorPkexec = "pkexec"
)

// Intercessors are the intercessors the settings may name.
var Intercessors = []string{IntercessorAuto, IntercessorSudo, IntercessorRun0, IntercessorPkexec}

// intercessor decodes the intercessor of the settings; "" when heretical.
func (d *decoder) intercessor(v *hujson.Value) string {
	s, ok := d.str(v, `the "intercessor" of the settings`)
	if !ok {
		return ""
	}
	if slices.Contains(Intercessors, s) {
		return s
	}
	d.heresy(v, "%q is no intercessor the codex knows; the \"intercessor\" of the settings must be %q, that "+
		"the servitor chooses one by whether a terminal attends the invocation, or %q, %q or %q, that it calls "+
		"upon that one alone", s, IntercessorAuto, IntercessorSudo, IntercessorRun0, IntercessorPkexec)
	return ""
}

// The interrogators of the settings: where the master is asked for the
// consent a lexmechanic needs, outside the cogitator, which asks by itself.
const (
	InterrogatorAuto     = "auto" // the terminal when one attends, else logis
	InterrogatorTerminal = "terminal"
	InterrogatorLogis    = "logis"
	InterrogatorOff      = "off" // nobody is asked, and what needs consent is refused
)

// Interrogators are the interrogators the settings may name.
var Interrogators = []string{InterrogatorAuto, InterrogatorTerminal, InterrogatorLogis, InterrogatorOff}

// interrogator decodes the interrogator of the settings; "" when heretical.
func (d *decoder) interrogator(v *hujson.Value) string {
	s, ok := d.str(v, `the "interrogator" of the settings`)
	if !ok {
		return ""
	}
	if slices.Contains(Interrogators, s) {
		return s
	}
	d.heresy(v, "%q is no interrogator the codex knows; the \"interrogator\" of the settings must be %q, that the master "+
		"is asked at the terminal when one attends and through logis otherwise, %q or %q, that they are asked there alone, "+
		"or %q, that nobody is asked and whatever needs consent is refused", s, InterrogatorAuto, InterrogatorTerminal,
		InterrogatorLogis, InterrogatorOff)
	return ""
}
