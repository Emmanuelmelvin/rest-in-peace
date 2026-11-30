package lsp

import (
	"encoding/json"
	"fmt"
	"strings"

	rip "github.com/Emmanuelmelvin/rest-in-peace"
)

// reference is the shared description of built-ins, keywords and types, from
// editors/vscode/src/reference.json (embedded as rip.ReferenceJSON).
type reference struct {
	Builtins    []refBuiltin `json:"builtins"`
	Keywords    []refKeyword `json:"keywords"`
	Types       []refType    `json:"types"`
	HTTPMethods []string     `json:"httpMethods"`
	LogLevels   []string     `json:"logLevels"`

	builtin map[string]*refBuiltin
	keyword map[string]*refKeyword
	typ     map[string]*refType
}

type refBuiltin struct {
	Name       string   `json:"name"`
	Params     []string `json:"params"`
	Returns    string   `json:"returns"`
	Doc        string   `json:"doc"`
	Mode       string   `json:"mode"`
	Middleware bool     `json:"middleware"`
}

type refKeyword struct {
	Name    string `json:"name"`
	Syntax  string `json:"syntax"`
	Doc     string `json:"doc"`
	Snippet string `json:"snippet"`
	Mode    string `json:"mode"`
}

type refType struct {
	Name string `json:"name"`
	Doc  string `json:"doc"`
}

func loadReference() (*reference, error) {
	var r reference
	if err := json.Unmarshal(rip.ReferenceJSON, &r); err != nil {
		return nil, fmt.Errorf("reference.json: %w", err)
	}
	r.builtin = map[string]*refBuiltin{}
	for i := range r.Builtins {
		r.builtin[r.Builtins[i].Name] = &r.Builtins[i]
	}
	r.keyword = map[string]*refKeyword{}
	for i := range r.Keywords {
		r.keyword[r.Keywords[i].Name] = &r.Keywords[i]
	}
	r.typ = map[string]*refType{}
	for i := range r.Types {
		r.typ[r.Types[i].Name] = &r.Types[i]
	}
	return &r, nil
}

// signature renders a built-in as NAME(a, b) → TYPE.
func (b *refBuiltin) signature() string {
	s := b.Name + "(" + strings.Join(b.Params, ", ") + ")"
	if b.Returns != "" {
		s += " → " + b.Returns
	}
	return s
}

// requestMembers are the fields of a handler's req (language.md §7).
var requestMembers = []struct{ name, doc string }{
	{"params", "Path parameters, from `:name` segments in the route."},
	{"query", "Query-string values."},
	{"body", "The parsed JSON body, or `{}` when there is none."},
	{"headers", "Request headers. Names are lowercase."},
	{"method", "The HTTP method, such as `\"GET\"`."},
	{"path", "The request path."},
	{"ctx", "Values set by middleware, such as `req.ctx.user` from `BEARERJWT`."},
}
