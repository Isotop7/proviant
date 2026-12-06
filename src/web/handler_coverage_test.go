package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestEveryHandlerIsExercised turns "every handler has at least one test"
// into an invariant: a handler that no test in this package calls fails the
// build. A handler counts as exercised when a test references it — the guard
// is a tripwire against an untested handler, not a proof of coverage.
func TestEveryHandlerIsExercised(t *testing.T) {
	handlers := exportedFrontendMethods(t)
	if len(handlers) == 0 {
		t.Fatal("the package declares no exported *Frontend method")
	}

	called := calledFrontendMethods(t)
	var untested []string
	for _, handler := range handlers {
		if !slices.Contains(called, handler) {
			untested = append(untested, handler)
		}
	}
	if len(untested) > 0 {
		t.Errorf("handlers without a test: %s", strings.Join(untested, ", "))
	}
}

// exportedFrontendMethods returns the exported methods the *Frontend type
// carries, across every source file of the package.
func exportedFrontendMethods(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("failed to read the package directory: %v", err)
	}

	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		parsed, err := parser.ParseFile(fileSet, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("failed to parse %s: %v", name, err)
		}
		names = append(names, frontendMethods(parsed)...)
	}
	slices.Sort(names)
	return names
}

// frontendMethods returns the exported methods the file declares on
// *Frontend.
func frontendMethods(parsed *ast.File) []string {
	var names []string
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil || !function.Name.IsExported() {
			continue
		}
		if !receivesFrontendPointer(function.Recv) {
			continue
		}
		names = append(names, function.Name.Name)
	}
	return names
}

// receivesFrontendPointer reports whether the receiver list names a *Frontend.
func receivesFrontendPointer(receivers *ast.FieldList) bool {
	for _, receiver := range receivers.List {
		pointer, ok := receiver.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		if identifier, ok := pointer.X.(*ast.Ident); ok && identifier.Name == "Frontend" {
			return true
		}
	}
	return false
}

// calledFrontendMethods returns the names of the *Frontend methods the tests
// in this package call.
func calledFrontendMethods(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("failed to read the package directory: %v", err)
	}

	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		parsed, err := parser.ParseFile(fileSet, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("failed to parse %s: %v", name, err)
		}
		names = append(names, calledInFile(parsed)...)
	}
	return names
}

// calledInFile returns the names the file calls on a Frontend value.
func calledInFile(parsed *ast.File) []string {
	frontends := frontendVariables(parsed)

	var names []string
	ast.Inspect(parsed, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if namesFrontend(selector.X, frontends) {
			names = append(names, selector.Sel.Name)
		}
		return true
	})
	return names
}

// frontendVariables returns the names the file binds to a Frontend value.
func frontendVariables(parsed *ast.File) map[string]bool {
	frontends := map[string]bool{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch statement := node.(type) {
		case *ast.AssignStmt:
			for index, right := range statement.Rhs {
				if index >= len(statement.Lhs) {
					continue
				}
				identifier, ok := statement.Lhs[index].(*ast.Ident)
				if !ok || !namesFrontend(right, frontends) {
					continue
				}
				frontends[identifier.Name] = true
			}
		case *ast.ValueSpec:
			for index, value := range statement.Values {
				if index >= len(statement.Names) {
					continue
				}
				if namesFrontend(value, frontends) {
					frontends[statement.Names[index].Name] = true
				}
			}
		}
		return true
	})
	return frontends
}

// namesFrontend reports whether the expression names a Frontend value: an
// identifier or a field called "frontend", a Frontend composite literal, or a
// variable the file bound to a Frontend.
func namesFrontend(expression ast.Expr, frontends map[string]bool) bool {
	switch value := expression.(type) {
	case *ast.Ident:
		return frontends[value.Name] || value.Name == "frontend"
	case *ast.SelectorExpr:
		return frontends[value.Sel.Name] || value.Sel.Name == "frontend"
	case *ast.UnaryExpr:
		return namesFrontend(value.X, frontends)
	case *ast.StarExpr:
		return namesFrontend(value.X, frontends)
	case *ast.ParenExpr:
		return namesFrontend(value.X, frontends)
	case *ast.IndexExpr:
		return namesFrontend(value.X, frontends)
	case *ast.CallExpr:
		return namesFrontend(value.Fun, frontends)
	case *ast.CompositeLit:
		return isFrontendType(value.Type)
	}
	return false
}

// isFrontendType reports whether the type names a Frontend.
func isFrontendType(expression ast.Expr) bool {
	switch value := expression.(type) {
	case *ast.Ident:
		return value.Name == "Frontend"
	case *ast.StarExpr:
		return isFrontendType(value.X)
	}
	return false
}
