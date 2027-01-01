package tui

import (
	"testing"

	"github.com/nerdwave-nick/servitor/internal/lexmechanica/lexmechanicatest"
)

func TestInvoke_TheToastNotesASubjectReadNoMore(t *testing.T) {
	h, rig := newHarness(t), lexmechanicatest.New(t)
	t.Setenv("SERVITOR_STATE", rig.State)
	h.writeRite("desk", `{"pattern": "Mark II", "aspects": ["live", "idle"], "observances": [{"name": "cut", "designation": "incantation", "words": "rm `+rig.Hall+`/mute-2B"}],
	  "subjects": [
	    {"name": "mute", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["mute", "2B"], "omens": {"live": "on", "idle": "off"}},
	    {"name": "level", "designation": "machine-spirit", "lexmechanic": "rig", "spirit": ["level"], "omens": {"live": "1", "idle": "0"}, "recessional": ["cut"]}]}`)
	h.keys("r", "/")
	h.typeText("desk")
	h.keys("enter", "enter", "1")
	h.await()
	h.mustShow("The rite desk is performed.", `The subject "mute" could be read no more`)
}
