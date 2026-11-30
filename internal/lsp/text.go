package lsp

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// splitLines splits text into lines without their line endings.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// utf16Len is the number of UTF-16 code units in s.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += len(utf16.Encode([]rune{r}))
	}
	return n
}

// toPosition converts a compiler position (1-based line, 1-based column in
// runes) to an LSP position (0-based line, UTF-16 character).
func toPosition(lines []string, p token.Pos) Position {
	line := max(p.Line-1, 0)
	if line >= len(lines) {
		return Position{Line: line}
	}
	return Position{Line: line, Character: utf16Len(prefixRunes(lines[line], p.Col-1))}
}

// prefixRunes returns the first n runes of s (all of s if it is shorter).
func prefixRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	i := 0
	for ; n > 0 && i < len(s); n-- {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i]
}

// fromPosition converts an LSP position to a compiler position in file.
func fromPosition(lines []string, file string, p Position) token.Pos {
	col := 1
	if p.Line < len(lines) {
		units := 0
		for _, r := range lines[p.Line] {
			if units >= p.Character {
				break
			}
			units += len(utf16.Encode([]rune{r}))
			col++
		}
	}
	return token.Pos{File: file, Line: p.Line + 1, Col: col}
}

// tokenRange is the range a token covers.
func tokenRange(lines []string, t token.Token) Range {
	start := toPosition(lines, t.Pos)
	width := utf8.RuneCountInString(tokenSource(t))
	end := toPosition(lines, token.Pos{File: t.Pos.File, Line: t.Pos.Line, Col: t.Pos.Col + width})
	return Range{Start: start, End: end}
}

// tokenSource is how a token is written in the file. String tokens hold
// their unquoted value, so the quotes are added back (escapes are rare
// enough that the range being a little short doesn't matter).
func tokenSource(t token.Token) string {
	if t.Kind == token.String {
		return `"` + t.Text + `"`
	}
	if t.Text == "" {
		return " "
	}
	return t.Text
}

// lineRange is the range of a whole line, without its ending.
func lineRange(lines []string, line int) Range {
	if line < 0 || line >= len(lines) {
		return Range{Start: Position{Line: max(line, 0)}, End: Position{Line: max(line, 0)}}
	}
	return Range{Start: Position{Line: line}, End: Position{Line: line, Character: utf16Len(lines[line])}}
}

// uriToPath turns a file:// URI into a local path. ok is false for other
// schemes, such as an unsaved "untitled:" buffer.
func uriToPath(uri string) (path string, ok bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		// file:///c:/x → /c:/x → c:/x; file://server/share/x → //server/share/x
		if u.Host != "" {
			p = "//" + u.Host + p
		} else if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
	}
	return filepath.Clean(filepath.FromSlash(p)), true
}

// pathToURI turns an absolute local path into a file:// URI.
func pathToURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/x → /C:/x
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// samePath reports whether two paths name the same file, ignoring case on
// Windows the way the compiler does.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// readFile is os.ReadFile; tests may replace it.
var readFile = os.ReadFile

// continuesLine reports whether a line ending in a token of kind k carries on
// to the next physical line, as the lexer decides it.
func continuesLine(k token.Kind) bool {
	switch k {
	case token.LParen, token.LBrack, token.LBrace, token.Comma:
		return true
	}
	return false
}
