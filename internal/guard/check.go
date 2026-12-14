// Package guard checks architecture rules against Go source selected by the build environment.
package guard

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/packages"
)

type Diagnostic struct {
	Pos  token.Position
	Rule string
}

func Check(dir string, patterns ...string) ([]Diagnostic, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	cfg := &packages.Config{Dir: dir, Mode: packages.LoadAllSyntax, Tests: true}
	seen := map[Diagnostic]bool{}
	var out []Diagnostic
	for _, pattern := range patterns {
		pkgs, err := packages.Load(cfg, pattern)
		if err != nil {
			return nil, fmt.Errorf("load %q: %w", pattern, err)
		}
		if len(pkgs) == 0 {
			return nil, fmt.Errorf("no Go packages match %q", pattern)
		}
		var loadErr error
		packages.Visit(pkgs, func(pkg *packages.Package) bool {
			if loadErr != nil {
				return false
			}
			if len(pkg.Errors) > 0 {
				loadErr = fmt.Errorf("load %s: %w", pkg.ID, pkg.Errors[0])
			}
			return loadErr == nil
		}, nil)
		if loadErr != nil {
			return nil, loadErr
		}
		for _, pkg := range pkgs {
			for _, f := range pkg.Syntax {
				for _, decl := range f.Decls {
					vars, ok := decl.(*ast.GenDecl)
					if !ok || vars.Tok != token.VAR {
						continue
					}
					for _, spec := range vars.Specs {
						for _, init := range spec.(*ast.ValueSpec).Values {
							ast.Inspect(init, func(n ast.Node) bool {
								switch n := n.(type) {
								case *ast.FuncLit:
									return false
								case *ast.CallExpr:
									if isRegexpCompile(pkg.TypesInfo, n.Fun) {
										d := Diagnostic{pkg.Fset.PositionFor(n.Pos(), false), "no-eager-regexp"}
										if !seen[d] {
											seen[d] = true
											out = append(out, d)
										}
									}
								}
								return true
							})
						}
					}
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Diagnostic) int {
		if n := cmp.Compare(a.Pos.Filename, b.Pos.Filename); n != 0 {
			return n
		}
		return cmp.Compare(a.Pos.Offset, b.Pos.Offset)
	})
	return out, nil
}

func isRegexpCompile(info *types.Info, expr ast.Expr) bool {
	var id *ast.Ident
	switch fn := ast.Unparen(expr).(type) {
	case *ast.Ident:
		id = fn
	case *ast.SelectorExpr:
		id = fn.Sel
	default:
		return false
	}
	f, ok := info.Uses[id].(*types.Func)
	return ok && f.Pkg() != nil && f.Pkg().Path() == "regexp" && (f.Name() == "Compile" || f.Name() == "MustCompile")
}
