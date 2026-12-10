package filtercheck

import "testing"

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		name   string
		filter string
		ok     bool
	}{
		{"empty", "", true},
		{"plain", "HK|SG", true},
		{"lookahead", "^(?!.*(test|expired)).*$", true},
		{"named group", "(?<region>DE|NL)", true},
		{"several parts", "HK`(?i)sg", true},
		{"unclosed group", "(HK", false},
		{"bad quantifier", "*HK", false},
		{"bad second part", "HK`[", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Check(tc.filter)
			if (got == "") != tc.ok {
				t.Fatalf("Check(%q) = %q, want ok=%v", tc.filter, got, tc.ok)
			}
		})
	}
}

func TestCheckNamesThePart(t *testing.T) {
	if got := Check("HK`["); got == "" || got[:6] != "part 2" {
		t.Fatalf("got %q, want the second part named", got)
	}
}
