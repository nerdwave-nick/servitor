package invocation

// known are the omens the subjects of a rite of aspects are known to show at
// the end of its performance, by subject: those last read to show a declared
// omen. A subject set or restored and not proven, one that could not be read,
// and a built-in subject, which shows no omen of its own, have none.
func (inv *Invocation) known() map[string]Reading {
	known := map[string]Reading{}
	for _, s := range inv.spirits {
		if s.last.Omen != "" && len(s.last.Aspects) > 0 {
			known[s.v.Subject] = s.last
		}
	}
	return known
}
