package librarium

import (
	"strings"
	"testing"
)

const bidding = `{"pattern": "Mark II", "aspects": ["on", "off"],
  "observances": [{"name": "o", "designation": "incantation", "lexmechanic": "rig", "spirit": ["preset", "{{inscription.x}}"], "reversion": "true"}],
  "inscriptions": {"x": {}},
  "subjects": [{"name": "m", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "consent": true, "patience": "9s",
    "omens": {"on": "on", "off": "off"}, "introit": ["o"]}]}`

func TestParse_ALexmechanicIsBiddenAndWrittenAgain(t *testing.T) {
	r, fs := readRite(t, bidding)
	if len(fs) != 0 {
		t.Fatalf("findings:\n%v", fs)
	}
	ms := r.Subjects[0].Matter.(*MachineSpirit)
	if ms.Bidding == nil || !ms.Bidding.Consent || ms.Bidding.String() != "rig mute 2B" || ms.Auspex != nil || !ms.Enact.IsZero() {
		t.Errorf("machine-spirit %+v", ms)
	}
	if in := r.Observances[0].Speech.(*Incantation); in.Bidding == nil || in.Bidding.String() != "rig preset {{inscription.x}}" || !in.Command.IsZero() {
		t.Errorf("incantation %+v", in)
	}
	data := string(roundTrip(t, r))
	if strings.Contains(data, "enact") || strings.Contains(data, "words") || strings.Count(data, `"lexmechanic": "rig"`) != 2 {
		t.Errorf("written:\n%s", data)
	}
}

func TestParse_WhatMayNotStandBesideALexmechanic(t *testing.T) {
	subject := func(keys string) string {
		return `{"pattern": "Mark II", "aspects": ["on"], "subjects": [{"name": "m", "designation": "machine-spirit", ` + keys + `}]}`
	}
	speech := func(keys string) string {
		return `{"pattern": "Mark II", "edict": true, "liturgy": [{"designation": "incantation", ` + keys + `}]}`
	}
	const rig = `"lexmechanic": "rig", "spirit": ["scene"], `
	for scripture, want := range map[string]string{
		subject(rig + `"enact": {"*": "a"}`):                                `needs no "enact"`,
		subject(rig + `"auspex": {"scan": "a"}`):                            `needs no "auspex"`,
		subject(rig + `"tongue": "sh"`):                                     `needs no "tongue"`,
		subject(rig + `"exalted": true`):                                    "a lexmechanic is awakened with its invoker's own authority alone",
		subject(`"lexmechanic": "rig", "spirit": ["mute", "{{ former }}"]`): "it is read where no former aspect is known",
		subject(`"consent": true, "enact": {"*": "a"}`):                     `yet names no "lexmechanic", which alone ever asks for it`,
		subject(rig + `"consent": "yes"`):                                   "must be written as true or false",
		subject(`"lexmechanic": "rig"`):                                     `yet no "spirit" of it`,
		subject(`"spirit": ["scene"]`):                                      `yet no "lexmechanic" that knows it`,
		subject(`"lexmechanic": "rig", "spirit": []`):                       "is empty; its first word must name a machine-spirit",
		subject(`"lexmechanic": "rig", "spirit": "x"`):                      "must be written as a list of words",
		subject(`"lexmechanic": "rig", "spirit": [1]`):                      "must be written as a string",
		subject(`"lexmechanic": "../x", "spirit": ["a"]`):                   "is no fit name for a lexmechanic",
		subject(rig + `"omens": {"*": "{{nope}}"}`):                         "nope",
		speech(rig + `"words": "a"`):                                        `needs no "words"`,
		speech(rig + `"exalted": true`):                                     "a lexmechanic is awakened with its invoker's own authority alone",
		speech(`"lexmechanic": "rig", "spirit": ["preset", "{{aspect}}"]`):  "aspect",
		speech(`"spirit": ["preset"]`):                                      `yet no "lexmechanic" that knows it`,
	} {
		_, fs := readRite(t, scripture)
		if len(findingsWith(fs, want)) == 0 || !fs.Heretical() {
			t.Errorf("%s\nno heresy with %q:\n%v", scripture, want, fs)
		}
	}
}

func TestStateDir_Precedence(t *testing.T) {
	env := func(vars map[string]string) Environment {
		return func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
	}
	for _, tc := range []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"SERVITOR_STATE": "/s", "XDG_STATE_HOME": "/x", "HOME": "/h"}, "/s"},
		{map[string]string{"SERVITOR_STATE": "s", "XDG_STATE_HOME": "/x", "HOME": "/h"}, "/x/servitor"},
		{map[string]string{"XDG_STATE_HOME": "x", "HOME": "/h"}, "/h/.local/state/servitor"},
	} {
		if got := StateDir(env(tc.vars)); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.vars, got, tc.want)
		}
	}
}
