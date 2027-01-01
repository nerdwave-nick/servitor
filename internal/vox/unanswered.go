package vox

import (
	"fmt"

	"github.com/nerdwave-nick/servitor/internal/invocation"
)

// Unanswered is what the desktop hears of an invocation that needed its
// master's consent and got no answer: nothing was touched.
func Unanswered(rite, aspect string, u *invocation.Unconsented) Message {
	m := Message{Tidings: invocation.Failure, Summary: rite, Flavour: "The rite awaited its master's consent in vain; nothing was touched."}
	if aspect != "" {
		m.Summary += " → " + aspect
	}
	m.Body = m.Flavour
	for _, q := range u.Questions {
		m.Body += "\n" + q.Words
	}
	m.Body += fmt.Sprintf("\n(%v)", u.Unasked)
	return m
}
