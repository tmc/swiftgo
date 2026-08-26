package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// A declSpan is the line range a declaration occupies, inclusive.
type declSpan struct{ lo, hi int }

// contains reports whether the cited range [lo,hi] touches the declaration.
func (d declSpan) contains(lo, hi int) bool { return lo <= d.hi && hi >= d.lo }

// decls maps every declaration in a Go file to the lines it occupies, under
// each name a specification record might plausibly use to cite it.
//
// A record writes a symbol the way prose does -- `Loop.Run`,
// `swiftinterface.GlobalActorIsolation`, `Init.TypeKinds` -- while the source
// spells it `func (l *Loop) Run(`, `func GlobalActorIsolation(`, and a struct
// field. Matching the cited form as a literal substring of the source
// therefore fails on every qualified citation, whether or not the line is
// right. Resolving the name to its declaration instead is what makes the
// check mean "is the cited line where this symbol lives".
//
// Keys recorded for each declaration:
//
//	Run                     bare name
//	Loop.Run                receiver-qualified method
//	swiftmainloop.Run       package-qualified
//	Init.TypeKinds          struct field, qualified by its type
//	Init                    the type itself
//
// decls returns an error if the file does not parse, or if it parses to no
// declarations at all. Both are instrument failures: a citation into a file
// this instrument could not read must be reported as unadjudicable, never
// allowed to pass as though it had been checked. An empty declaration set is
// the same hazard one level down from an empty citation population -- it
// makes every citation into that file look fine by finding nothing.
func decls(path string) (map[string]declSpan, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	pkg := f.Name.Name
	m := make(map[string]declSpan)
	put := func(name string, lo, hi int) {
		if name == "" || name == "_" {
			return
		}
		// First declaration of a name wins; a later shadow must not move the
		// answer for a citation that meant the first.
		if _, dup := m[name]; !dup {
			m[name] = declSpan{lo, hi}
		}
	}
	span := func(n ast.Node) (int, int) {
		return fset.Position(n.Pos()).Line, fset.Position(n.End()).Line
	}

	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			lo, hi := span(d)
			name := d.Name.Name
			put(name, lo, hi)
			put(pkg+"."+name, lo, hi)
			if d.Recv != nil && len(d.Recv.List) > 0 {
				if r := receiverName(d.Recv.List[0].Type); r != "" {
					put(r+"."+name, lo, hi)
					put(pkg+"."+r+"."+name, lo, hi)
				}
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					lo, hi := span(s)
					put(s.Name.Name, lo, hi)
					put(pkg+"."+s.Name.Name, lo, hi)
					fields(s, put, span)
				case *ast.ValueSpec:
					lo, hi := span(s)
					for _, n := range s.Names {
						put(n.Name, lo, hi)
						put(pkg+"."+n.Name, lo, hi)
					}
				}
			}
		}
	}
	if len(m) == 0 {
		return nil, fmt.Errorf("no declarations")
	}
	return m, nil
}

// fields records struct fields and interface methods under their owning type,
// so that `Init.TypeKinds` resolves to the field's own line rather than to the
// whole type.
func fields(s *ast.TypeSpec, put func(string, int, int), span func(ast.Node) (int, int)) {
	var list *ast.FieldList
	switch t := s.Type.(type) {
	case *ast.StructType:
		list = t.Fields
	case *ast.InterfaceType:
		list = t.Methods
	default:
		return
	}
	if list == nil {
		return
	}
	for _, f := range list.List {
		lo, hi := span(f)
		for _, n := range f.Names {
			put(s.Name.Name+"."+n.Name, lo, hi)
		}
	}
}

// receiverName returns the bare type name of a method receiver, looking
// through the pointer and any type parameters.
func receiverName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

// lastSegment returns the final element of a dotted name: the identifier the
// source itself spells.
func lastSegment(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}
	return name
}
