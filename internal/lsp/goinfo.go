package lsp

import (
	"go/types"
	"sort"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/gointerop"
)

// goPackage returns the type information of an imported Go package, using
// the same loader and cache as the checker. The first load of a package can
// take a moment; the background check usually warms the cache first.
func goPackage(path string) *types.Package {
	p, err := gointerop.Load(path, "")
	if err != nil || p == nil || p.Pkg == nil {
		return nil
	}
	return p.Pkg.Types
}

// goMember returns an exported member of a Go package, or nil.
func goMember(path, name string) types.Object {
	pkg := goPackage(path)
	if pkg == nil {
		return nil
	}
	obj := pkg.Scope().Lookup(name)
	if obj == nil || !obj.Exported() {
		return nil
	}
	return obj
}

// goMembers returns a Go package's exported members, sorted by name.
func goMembers(path string) []types.Object {
	pkg := goPackage(path)
	if pkg == nil {
		return nil
	}
	var out []types.Object
	for _, n := range pkg.Scope().Names() {
		if obj := pkg.Scope().Lookup(n); obj != nil && obj.Exported() {
			out = append(out, obj)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

// goString renders a Go object the way Go source declares it, with names
// from its own package unqualified: func NewString() string.
func goString(obj types.Object) string {
	return types.ObjectString(obj, types.RelativeTo(obj.Pkg()))
}

func goCompletionKind(obj types.Object) int {
	switch obj.(type) {
	case *types.Func:
		return CompletionFunction
	case *types.TypeName:
		return CompletionStruct
	case *types.Const:
		return CompletionConstant
	}
	return CompletionVariable
}
