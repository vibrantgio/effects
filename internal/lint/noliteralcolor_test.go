package lint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A path is repo-relative and slash-separated. Every entry must say why the
// colours there are legitimate.
type exception struct {
	path   string
	reason string
}

var exceptions = []exception{
	{
		path:   "depth/depth.go",
		reason: "transparent outer stop of the shadow alpha ramp",
	},
}

// A hex literal in component code silently forks the palette. The check
// matches the parsed AST, so this file's own prose does not trip the lint.
//
// Three shapes are deliberately not flagged:
//
//   - _test.go files, wholesale: test colours never ship.
//   - The empty literal color.NRGBA{}: the zero value expresses "unset"
//     or "fully transparent", not a colour choice.
//   - Literals with at least one non-literal element: those construct or
//     derive a colour at runtime rather than hard-coding one.
//
// Any other hard-coded colour in library source must be allow-listed in
// exceptions with a reason, or migrated to a token. The theme module does
// not carry this test: its token packages are where literal colours
// legitimately live.
func TestNoLiteralColors(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatalf("locating module root: %v", err)
	}

	var offenders []string
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		if allowed(rel) {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		names, dot := colorImportNames(f)
		if len(names) == 0 && !dot {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			switch {
			case isNRGBA(cl.Type, names, dot):
				if len(cl.Elts) > 0 && allBasicLits(cl) {
					offenders = append(offenders,
						fmt.Sprintf("%s:%d", rel, fset.Position(cl.Pos()).Line))
				}
			case isNRGBASlice(cl.Type, names, dot):
				for _, e := range cl.Elts {
					inner, ok := e.(*ast.CompositeLit)
					if ok && inner.Type == nil && len(inner.Elts) > 0 && allBasicLits(inner) {
						offenders = append(offenders,
							fmt.Sprintf("%s:%d", rel, fset.Position(inner.Pos()).Line))
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}

	if len(offenders) > 0 {
		t.Errorf("hard-coded colour literals in library source "+
			"(design colours come from theme tokens; "+
			"fix, or allow-list with a reason in internal/lint/noliteralcolor_test.go):\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

func allowed(rel string) bool {
	for _, e := range exceptions {
		if rel == e.path || strings.HasPrefix(rel, e.path+"/") {
			return true
		}
	}
	return false
}

func colorImportNames(f *ast.File) (names map[string]bool, dot bool) {
	names = map[string]bool{}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p != "image/color" {
			continue
		}
		switch {
		case imp.Name == nil:
			names["color"] = true
		case imp.Name.Name == ".":
			dot = true
		case imp.Name.Name == "_":
			// blank import: no reachable name
		default:
			names[imp.Name.Name] = true
		}
	}
	return names, dot
}

func isNRGBA(expr ast.Expr, names map[string]bool, dot bool) bool {
	switch t := expr.(type) {
	case *ast.SelectorExpr:
		id, ok := t.X.(*ast.Ident)
		return ok && names[id.Name] && t.Sel.Name == "NRGBA"
	case *ast.Ident:
		return dot && t.Name == "NRGBA"
	}
	return false
}

// A slice's element literals may omit their type.
func isNRGBASlice(expr ast.Expr, names map[string]bool, dot bool) bool {
	arr, ok := expr.(*ast.ArrayType)
	return ok && isNRGBA(arr.Elt, names, dot)
}

func allBasicLits(cl *ast.CompositeLit) bool {
	for _, e := range cl.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
		}
		if _, ok := e.(*ast.BasicLit); !ok {
			return false
		}
	}
	return true
}
