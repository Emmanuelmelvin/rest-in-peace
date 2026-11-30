package diag

import (
	"fmt"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

func TestLinesCapsOutput(t *testing.T) {
	list := func(n int) List {
		var l List
		for i := 1; i <= n; i++ {
			l = append(l, Errorf(token.Pos{File: "a.bas", Line: i, Col: 1}, Syntax, "bad %d", i))
		}
		return l
	}
	for _, tc := range []struct {
		n, wantLen int
		wantLast   string
	}{
		{0, 0, ""},
		{1, 1, "?SYNTAX ERROR IN a.bas:1 — bad 1"},
		{MaxShown, MaxShown, fmt.Sprintf("?SYNTAX ERROR IN a.bas:%d — bad %d", MaxShown, MaxShown)},
		{MaxShown + 1, MaxShown + 1, "…and 1 more"},
		{30, MaxShown + 1, "…and 10 more"},
	} {
		got := list(tc.n).Lines()
		if len(got) != tc.wantLen {
			t.Errorf("%d diagnostics: got %d lines, want %d", tc.n, len(got), tc.wantLen)
			continue
		}
		if tc.wantLen > 0 && got[len(got)-1] != tc.wantLast {
			t.Errorf("%d diagnostics: last line %q, want %q", tc.n, got[len(got)-1], tc.wantLast)
		}
	}
}
