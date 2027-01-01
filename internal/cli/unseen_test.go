package cli

import (
	"strings"
	"testing"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

// A subject that can be read no more at the end is noted in one line.
func TestInvoke_NotesASubjectReadNoMore(t *testing.T) {
	e, rig := newEnv(t), lexmechanicatest.New(t)
	t.Setenv("SERVITOR_STATE", rig.State)
	e.addRite("rites/desk.json", `{"pattern": "Mark II", "aspects": ["live", "idle"], "observances": [{"name": "cut", "designation": "incantation", "words": "rm `+rig.Hall+`/mute-2B"}],
	  "subjects": [
	    {"name": "mute", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}},
	    {"name": "level", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["level"], "omens": {"live": "1", "idle": "0"}, "recessional": ["cut"]}]}`)
	out := e.mustRun("invoke", "desk", "live")
	if !strings.Contains(out, "  · The subject \"mute\" could be read no more once all was done") {
		t.Errorf("told:\n%s", out)
	}
}
