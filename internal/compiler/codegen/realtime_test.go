package codegen_test

import (
	"strings"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/codegen"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
)

// Task 9.0 seams: every realtime built-in (design §4.13) compiles against
// its rt function, with its fewest and its most arguments, and a stub fails
// at runtime with the not-built-yet error until its track lands.

// realtimeCalls has one call per built-in with the most arguments it takes,
// plus the fewest where that differs.
func realtimeCalls() []*ast.CallExpr {
	s, n, m := str("x"), num(1), mapl("k", num(1))
	return []*ast.CallExpr{
		call("SSESTART"), call("SSESTART", m),
		call("SSESEND", s), call("SSESEND", s, s, s), call("SSESEND", m, s),
		call("SSEHOLD"), call("CONNECTED"),
		call("SUBSCRIBE", s), call("UNSUBSCRIBE", s),
		call("PUBLISH", s, m), call("PUBLISH", s, m, s),
		call("SSEEVENTS", s),
		call("STREAMREQUEST", s, s, n), call("STREAMREQUEST", s, s, n, m, m),
		call("STREAMSTART"), call("STREAMSTART", n, m),
		call("STREAMWRITE", s), call("STREAMLINE", m),
		call("FETCHOPEN", s), call("FETCHOPEN", s, m), call("FETCHNEXT", s), call("FETCHCLOSE", s),
		call("WSACCEPT"), call("WSACCEPT", m), call("WSRECEIVE"),
		call("WSSEND", m), call("WSSEND", s, s),
		call("WSCLOSE"), call("WSCLOSE", n, s), call("WSID"),
		call("WSCONNECT", s), call("WSCONNECT", s, m),
		call("WSCLIENTSEND", s, m), call("WSCLIENTRECEIVE", s), call("WSCLIENTRECEIVE", s, n), call("WSCLIENTCLOSE", s),
	}
}

func TestRealtimeBuiltinsBuild(t *testing.T) {
	calls := realtimeCalls()
	seen := map[string]bool{}
	var never []ast.Stmt
	for i, c := range calls {
		seen[c.Fn.(*ast.Ident).Name] = true
		never = append(never, do(10+i, c))
		never = append(never, let(10+i, id("v"), c)) // as a value too
	}
	if len(seen) != 24 {
		t.Fatalf("realtimeCalls covers %d built-ins, want all 24", len(seen))
	}
	r := runProgram(t, structured("rt.bas",
		iff(1, boolean(false), never),
		pr(2, str("COMPILED")),
		pr(3, call("SSEEVENTS", str("data: x"))),
	))
	if r.stdout != "COMPILED\n" {
		t.Fatalf("stdout %q, stderr %q", r.stdout, r.stderr)
	}
	if r.exit == 0 || !strings.Contains(r.stderr, "SSEEVENTS is not built yet (task 9.3") {
		t.Errorf("exit %d, stderr %q: want the not-built-yet error from the stub", r.exit, r.stderr)
	}
}

func TestRealtimeTopLevelNeedsHandler(t *testing.T) {
	r := runProgram(t, structured("top.bas", pr(1, call("CONNECTED"))))
	if r.exit == 0 || !strings.Contains(r.stderr, "?HTTP ERROR") || !strings.Contains(r.stderr, "CONNECTED only works inside a ROUTE handler") {
		t.Errorf("exit %d, stderr %q", r.exit, r.stderr)
	}
}

func TestRealtimeCompileErrors(t *testing.T) {
	cases := []struct {
		name string
		prog *ast.Program
		kind diag.Kind
		want string
	}{
		{"classic SSESEND", classic("d.bas", ln(10, 1, do(1, call("SSESEND", str("x"))))), diag.Syntax, "SSESEND only works in structured mode"},
		{"classic WSACCEPT as a value", classic("d.bas", ln(10, 1, let(1, id("c"), call("WSACCEPT")))), diag.Syntax, "WSACCEPT only works in structured mode"},
		{"classic PUBLISH", classic("d.bas", ln(10, 1, do(1, call("PUBLISH", str("t"), num(1))))), diag.Syntax, "PUBLISH only works in structured mode"},
		{"too few arguments", structured("d.bas", do(1, call("SSESEND"))), diag.Syntax, "SSESEND takes 1 or 3 arguments, not 0"},
		{"too many arguments", structured("d.bas", do(1, call("WSID", num(1)))), diag.Syntax, "WSID takes 0 arguments, not 1"},
		{"a NUMBER topic", structured("d.bas", do(1, call("PUBLISH", num(1), str("x")))), diag.TypeMismatch, "argument 1 of PUBLISH"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ds := codegen.Generate(c.prog, codegen.Options{})
			for _, d := range ds {
				if d.Kind == c.kind && strings.Contains(d.Message, c.want) && d.Pos.Line == 1 {
					return
				}
			}
			t.Fatalf("no %s diagnostic at line 1 containing %q; got:\n%v", c.kind, c.want, ds)
		})
	}
}
