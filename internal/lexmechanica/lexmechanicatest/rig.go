// Package lexmechanicatest enlists a lexmechanic of its own for the trials
// of other packages: "rig", whose dominion is a hall of plain scriptures.
package lexmechanicatest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nerdwave-nick/lexmechanic"
	"github.com/nerdwave-nick/nwcli"
)

// Rig is the enlisted lexmechanic "rig". Each machine-spirit keeps its omen
// in a scripture of its own within Hall.
type Rig struct {
	t      *testing.T
	State  string // the servitor's state it enlisted in
	Hall   string
	Binary string
}

// litany is the rig. It notes every command it hears in the scripture
// "heard". A recall of a preset while "unsaved" stands asks for consent, in
// the words it holds, if any, and
// so it does when foreseen, which changes nothing, takes its time while "slow"
// stands, and falls while "lost" does; the pulse ERASE asks in the same words;
// and "fell" makes the next enact of a mute fall once it is done. While
// "brings" stands, a recalled preset brings the scene C and its own mutes, off,
// and a scene its own mute of 2B, off. While "lends" stands, the row 2B is in
// the preset 5 alone.
const litany = `#!/bin/sh
hall='HALL'
echo "$*" >> "$hall/heard"
case "$1" in
__complete)
  [ "$2 $3" = 'block enact' ] && [ -z "$4" ] && { [ ! -e "$hall/lost" ] || { echo 'rig: no device' >&2; exit 1; }; cat "$hall/cells"; }
  [ "$2 $3" = 'block enact' ] && [ -n "$4" ] && printf 'dry\nwet\n'
  echo ':4'; exit 0 ;;
lex) # lex enlist --state DIR: what it is now takes the place of what it was
  file=$4/lexmechanics/rig.json; sum=$(sha256sum "$0" | cut -d' ' -f1); size=$(wc -c < "$0")
  sed "s/\"sha256\":\"[0-9a-f]*\"/\"sha256\":\"$sum\"/; s/\"size\":[0-9]*/\"size\":$size/" "$file" > "$file.n" && mv "$file.n" "$file"
  exit 0 ;;
esac
spirit=$1 verb=$2; shift 2
consent= foresee=
while :; do case "$1" in
  --consent) consent=yes; shift ;;
  --foresee) foresee=yes; shift ;;
  --) shift; break ;;
  *) break ;;
esac; done
if [ -n "$foresee" ]; then
  [ ! -e "$hall/slow" ] || sleep 0.5
  [ ! -e "$hall/lost" ] || { echo 'rig: the preset is lost' >&2; exit 1; }
fi
ask() {
  if [ ! -e "$hall/unsaved" ] || [ -n "$consent" ]; then
    [ -z "$foresee" ] || { echo 'Would recall it.'; exit 0; }
    rm -f "$hall/unsaved"; return 0
  fi
  words=$(cat "$hall/unsaved"); echo "${words:-Recalling discards what was never saved.}"
  echo 'rig: nothing was changed' >&2
  exit 4
}
brought() { [ ! -e "$hall/brings" ] || for s; do echo "${s#*=}" > "$hall/${s%%=*}"; done; }
lend() {
  [ -e "$hall/lends" ] || return 0
  if [ "$1" = 5 ]; then echo off > "$hall/mute-2B"; else rm -f "$hall/mute-2B"; fi
}
case "$spirit $verb" in
"scene scan" | "level scan" | "preset scan") cat "$hall/$spirit" ;;
"block scan") cat "$hall/block-$(echo "$1" | tr / _)" ;;
"block enact") printf '%s\n' "$2" > "$hall/block-$(echo "$1" | tr / _)" ;;
"scene enact") printf '%s\n' "$1" > "$hall/scene"; brought mute-2B=off ;;
"level enact") printf '%s\n' "$1" > "$hall/level" ;;
"mute scan") cat "$hall/mute-$1" ;;
"mute enact")
  printf '%s\n' "$2" > "$hall/mute-$1"
  [ -e "$hall/fell" ] && { rm "$hall/fell"; echo 'rig: the line is dead' >&2; exit 3; }
  exit 0 ;;
"preset enact") ask; printf '%s\n' "$1" > "$hall/preset"; brought scene=C mute-1A=off mute-2B=off; lend "$1" ;;
"preset next") ask; printf '%s\n' "$(( $(cat "$hall/preset") + 1 ))" > "$hall/preset"; brought scene=C mute-1A=off mute-2B=off ;;
"pulse enact") [ "$1" != ERASE ] || [ -n "$consent" ] || { echo 'Recalling discards what was never saved.'; exit 4; }
  printf '%s\n' "$1" > "$hall/pulse" ;;
*) exit 2 ;;
esac
`

// New enlists the rig in a state of its own: the scene A, the level 0.5,
// the preset 2, and the mutes 1A and 2B off.
func New(t *testing.T) *Rig {
	t.Helper()
	r := &Rig{t: t, State: filepath.Join(t.TempDir(), "state"), Hall: t.TempDir()}
	r.Binary = filepath.Join(r.Hall, "rig")
	for name, omen := range map[string]string{"scene": "A", "level": "0.5", "preset": "2", "mute-1A": "off", "mute-2B": "off",
		"cells":      "2B/8\treverb\n1A/3\tthe drive",
		"block-2B_8": "wet", "block-1A_3": "dry"} {
		r.Set(name, omen)
	}
	r.write(r.Binary, strings.ReplaceAll(litany, "HALL", r.Hall), 0o755)
	r.Enlist()
	return r
}

// Enlist enlists the binary as it stands now.
func (r *Rig) Enlist() {
	r.t.Helper()
	lexicon, err := program().Lexicon()
	if err != nil {
		r.t.Fatal(err)
	}
	data, err := os.ReadFile(r.Binary)
	if err != nil {
		r.t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	e := lexmechanic.Enlistment{Format: lexmechanic.Format, Enlisted: time.Now().UTC(), Lexicon: lexicon,
		Binary: lexmechanic.Binary{Path: r.Binary, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}}
	if err := e.Check("rig.json"); err != nil {
		r.t.Fatal(err)
	}
	out, err := json.Marshal(e)
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(filepath.Join(r.State, "lexmechanics", "rig.json"), string(out), 0o600)
}

// Rename enlists the rig under another name as well.
func (r *Rig) Rename(name string) {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.State, "lexmechanics", "rig.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(filepath.Join(r.State, "lexmechanics", name+".json"), strings.ReplaceAll(string(data), `"rig"`, `"`+name+`"`), 0o600)
}

// Alter changes the binary without enlisting it anew.
func (r *Rig) Alter() {
	r.t.Helper()
	r.write(r.Binary, strings.ReplaceAll(litany, "HALL", r.Hall)+"# altered\n", 0o755)
}

// Set writes the scripture name of the hall.
func (r *Rig) Set(name, words string) {
	r.t.Helper()
	r.write(filepath.Join(r.Hall, name), words+"\n", 0o600)
}

// Get reads the scripture name of the hall, "" when there is none.
func (r *Rig) Get(name string) string {
	data, _ := os.ReadFile(filepath.Join(r.Hall, name))
	return strings.TrimSpace(string(data))
}

// Heard tells every command the rig heard since it was last asked.
func (r *Rig) Heard() []string {
	heard := r.Get("heard")
	os.Remove(filepath.Join(r.Hall, "heard"))
	if heard == "" {
		return nil
	}
	return strings.Split(heard, "\n")
}

func (r *Rig) write(path, words string, mode os.FileMode) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	// A new scripture each time: a binary being spoken cannot be rewritten.
	os.Remove(path)
	if err := os.WriteFile(path, []byte(words), mode); err != nil {
		r.t.Fatal(err)
	}
}

// program declares the lexicon; the litany does the work.
func program() *lexmechanic.Program {
	scan := func(context.Context, []string) (string, error) { return "", nil }
	enact := func(context.Context, []string, string) error { return nil }
	speak := func(context.Context, []string) error { return nil }
	none := func(nwcli.Context) ([]nwcli.Candidate, nwcli.Directive) { return nil, nwcli.NoFiles }
	return &lexmechanic.Program{Name: "rig", Summary: "A rig", Completers: map[string]nwcli.Completer{"cells": none, "wetness": none},
		Spirits: []*lexmechanic.Spirit{
			{Name: "scene", Summary: "The scene", Omen: lexmechanic.Choice("A", "B", "C"), Scan: scan, Enact: enact,
				Sways: []string{"mute"}},
			{Name: "mute", Summary: "The mute of a row", Facets: []lexmechanic.Facet{{Name: "ROW", Value: lexmechanic.Choice("1A", "2B")}},
				Omen: lexmechanic.Choice("on", "off"), Scan: scan, Enact: enact},
			{Name: "level", Summary: "The level", Omen: lexmechanic.Number(nwcli.Between(-1, 1)), Scan: scan, Enact: enact},
			{Name: "preset", Summary: "The preset", Omen: lexmechanic.Number(nwcli.AtLeast(0).Every(1)), Scan: scan, Enact: enact, Foresees: true,
				Sways: []string{"scene"},
				Incantations: []*lexmechanic.Incantation{{Name: "next", Summary: "The next preset", Run: speak, Foresees: true},
					{Name: "skip", Summary: "Some presets further", Run: speak, Operands: nwcli.Operands{Usage: "[N]", Max: 1,
						Positions: []nwcli.Position{{Name: "N", Value: lexmechanic.Number(nwcli.AtLeast(1))}}}},
					{Name: "mark", Summary: "Mark presets", Run: speak, Operands: nwcli.Operands{Usage: "[N] REF...", Max: nwcli.Unlimited,
						Positions: []nwcli.Position{{Name: "N", Value: lexmechanic.Number(nwcli.AtLeast(1))}}}}}},
			{Name: "block", Summary: "How wet a block is", Facets: []lexmechanic.Facet{{Name: "CELL", Value: lexmechanic.Dynamic("cells")}},
				Omen: lexmechanic.Dynamic("wetness"), Scan: scan, Enact: enact},
			{Name: "dirty", Summary: "Whether anything is unsaved", Omen: lexmechanic.Choice("yes", "no"), Scan: scan},
			{Name: "pulse", Summary: "A pulse that cannot be read", Omen: lexmechanic.Free(), Enact: enact},
		}}
}
