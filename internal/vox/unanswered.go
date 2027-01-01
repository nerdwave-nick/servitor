package vox

import (
	"fmt"
	"strings"

	"github.com/nerdwave-nick/servitor/internal/invocation"
)

// unmarked strips words of another program of the marks a desktop would heed
// in the body of a notification.
var unmarked = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// Unanswered is what the desktop hears of an invocation that needed its
// master's consent and got no answer: nothing was touched. aspect is "" for an
// edict.
func Unanswered(rite, aspect string, u *invocation.Unconsented) Message {
	noun := "edict"
	m := Message{Tidings: invocation.Failure, Summary: rite}
	if aspect != "" {
		noun = "rite"
		m.Summary += " → " + aspect
	}
	m.Flavour = "The " + noun + " awaited its master's consent in vain; nothing was touched."
	m.Body = m.Flavour
	for _, q := range u.Questions {
		m.Body += "\n" + unmarked.Replace(q.Words)
	}
	m.Body += fmt.Sprintf("\n(%s)", unmarked.Replace(u.Unasked.Error()))
	return m
}
