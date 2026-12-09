package shell

import (
	"strings"
	"testing"
)

func TestRibbonCommandTipsArePrefixFree(t *testing.T) {
	for _, n := range []int{1, 26, 27, 45, 80} {
		seen := map[string]bool{}
		var tips []string
		for i := range n {
			tip := ribbonCommandTip(i, n)
			if tip == "" || len(tip) > 2 || seen[tip] {
				t.Fatalf("n=%d: tip %d = %q is empty, too long or duplicate", n, i, tip)
			}
			seen[tip] = true
			tips = append(tips, tip)
		}
		for _, a := range tips {
			for _, b := range tips {
				if a != b && strings.HasPrefix(b, a) {
					t.Fatalf("n=%d: %q is a prefix of %q", n, a, b)
				}
			}
		}
	}
	if got := ribbonCommandTip(0, 45); got != "A" {
		t.Errorf("first of 45 = %q, want a single letter", got)
	}
}

func TestRibbonTabTipsUseOfficeLetters(t *testing.T) {
	got := strings.Join(ribbonTabTips([]string{"ribbon.tab.home", "ribbon.tab.insert", "ribbon.tab.data", "ribbon.tab.animations", "unknown"}), ",")
	if got != "H,N,A,B,C" {
		t.Errorf("tab tips = %s", got)
	}
}
