package hostmon

import (
	"strings"
	"testing"
)

// The rule gives the counters to the group named, and to no name it
// cannot carry as it is.
func TestRAPLRule(t *testing.T) {
	r := RAPLRule("ada")
	lines := strings.Split(strings.TrimSuffix(r, "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "# ") || !strings.HasPrefix(lines[1], "# ") {
		t.Fatalf("rule:\n%s", r)
	}
	if want := `SUBSYSTEM=="powercap", KERNEL=="intel-rapl:*", RUN+="/bin/chgrp ada /sys%p/energy_uj", RUN+="/bin/chmod g+r /sys%p/energy_uj"`; lines[2] != want {
		t.Errorf("rule line\n%s\nwant\n%s", lines[2], want)
	}
	for _, g := range []string{"", "two words", `a"b`, "-x", "a/b"} {
		if r := RAPLRule(g); r != "" {
			t.Errorf("group %q gave a rule:\n%s", g, r)
		}
	}
	if RAPLRule("domain.users_1") == "" {
		t.Error("a group with a dot and a digit gave no rule")
	}
}
