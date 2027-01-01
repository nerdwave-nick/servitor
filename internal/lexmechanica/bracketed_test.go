package lexmechanica

import "testing"

func TestBracketed_ReadsAUsage(t *testing.T) {
	for _, tc := range []struct {
		usage, name string
		want        bool
	}{
		{"[N]", "N", true}, {"N", "N", false}, {"N [NAME]", "N", false}, {"N [NAME]", "NAME", true}, {"[N] REF...", "N", true},
		{"[N] REF...", "REF", false}, {"[REF...]", "REF", true}, {"[A [B]]", "B", true}, {"", "N", false},
	} {
		if got := bracketed(tc.usage, tc.name); got != tc.want {
			t.Errorf("%q of %q: %v", tc.name, tc.usage, got)
		}
	}
}
