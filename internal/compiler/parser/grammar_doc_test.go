package parser

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// grammarRoots are rules that nothing else refers to on purpose: the start
// symbol, and comments, which the lexer drops.
var grammarRoots = map[string]bool{"file": true, "comment": true}

var (
	ebnfBlock   = regexp.MustCompile("(?s)```ebnf\n(.*?)```")
	ebnfComment = regexp.MustCompile(`(?s)\(\*.*?\*\)`)
	ebnfString  = regexp.MustCompile(`"[^"\n]*"|'[^'\n]*'`) // leftmost first, so '"' is one terminal
	ebnfSpecial = regexp.MustCompile(`\?[^?]*\?`)
	ebnfDef     = regexp.MustCompile(`(?m)^([a-z_]+)\s*=`)
	ebnfRef     = regexp.MustCompile(`\b[a-z_][a-z0-9_]*\b`)
)

// TestGrammarDoc keeps docs/grammar.md in step with the compiler
// (Requirement 17.5): every keyword the lexer knows must appear in the grammar
// as a terminal, and every rule must be both defined and used.
func TestGrammarDoc(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "grammar.md"))
	if err != nil {
		t.Fatal(err)
	}
	var ebnf strings.Builder
	for _, m := range ebnfBlock.FindAllStringSubmatch(string(src), -1) {
		ebnf.WriteString(m[1])
		ebnf.WriteString("\n")
	}
	grammar := ebnf.String()
	if grammar == "" {
		t.Fatal("docs/grammar.md has no ```ebnf blocks")
	}

	t.Run("every keyword is in the grammar", func(t *testing.T) {
		n := 0
		for k := token.Kind(0); k < 1000; k++ {
			if !k.IsKeyword() {
				continue
			}
			n++
			if !strings.Contains(grammar, `"`+k.String()+`"`) {
				t.Errorf(`keyword %s is missing from docs/grammar.md; add it as the terminal "%s" in the rule that uses it`, k, k)
			}
		}
		if n < 50 {
			t.Fatalf("found only %d keywords; has the token package changed how keywords are numbered?", n)
		}
	})

	// Strip comments first, so a quote inside a comment can't start a string.
	body := ebnfComment.ReplaceAllString(grammar, " ")
	body = ebnfString.ReplaceAllString(body, " ")
	body = ebnfSpecial.ReplaceAllString(body, " ")

	defined := map[string]bool{}
	for _, m := range ebnfDef.FindAllStringSubmatch(body, -1) {
		if defined[m[1]] {
			t.Errorf("rule %s is defined twice", m[1])
		}
		defined[m[1]] = true
	}
	used := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		// Drop the "rule =" on a definition line, so a rule doesn't count as
		// using itself just by being defined.
		if loc := ebnfDef.FindStringIndex(line); loc != nil {
			line = line[loc[1]:]
		}
		for _, r := range ebnfRef.FindAllString(line, -1) {
			used[r] = true
		}
	}

	t.Run("every rule used is defined", func(t *testing.T) {
		for _, r := range sortedKeys(used) {
			if !defined[r] {
				t.Errorf("rule %s is used but never defined", r)
			}
		}
	})
	t.Run("every rule defined is used", func(t *testing.T) {
		for _, r := range sortedKeys(defined) {
			if !used[r] && !grammarRoots[r] {
				t.Errorf("rule %s is defined but never used", r)
			}
		}
	})
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
