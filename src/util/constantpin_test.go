package util

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestConstantsPinnedByTestsHaveReaders keeps a test from pinning an exported
// constant to a copy of its own literal while no production code reads it. Such
// an assertion can only fail when the constant itself is edited, so it claims a
// contract with a consumer that does not exist.
func TestConstantsPinnedByTestsHaveReaders(t *testing.T) {
	moduleRoot := ".."

	constants := exportedLiteralConstants(t, ".")
	pinned := selfPinnedConstants(t, ".", constants)
	if len(pinned) == 0 {
		return
	}

	read := productionIdentifiers(t, moduleRoot)
	for _, name := range slices.Sorted(maps.Keys(pinned)) {
		if _, ok := read[name]; !ok {
			t.Errorf("%s is pinned to its own literal %s by a test, but no production code reads it",
				name, constants[name])
		}
	}
}

func exportedLiteralConstants(t *testing.T, directory string) map[string]string {
	t.Helper()

	fileSet := token.NewFileSet()
	constants := make(map[string]string)

	for _, name := range goFilesIn(t, directory, false) {
		file, err := parser.ParseFile(fileSet, filepath.Join(directory, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s failed: %v", name, err)
		}

		for _, declaration := range file.Decls {
			general, ok := declaration.(*ast.GenDecl)
			if !ok || general.Tok != token.CONST {
				continue
			}
			for _, spec := range general.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
					continue
				}
				literal, ok := value.Values[0].(*ast.BasicLit)
				if !ok || !value.Names[0].IsExported() {
					continue
				}
				constants[value.Names[0].Name] = literalText(literal)
			}
		}
	}

	return constants
}

func selfPinnedConstants(t *testing.T, directory string, constants map[string]string) map[string]struct{} {
	t.Helper()

	fileSet := token.NewFileSet()
	pinned := make(map[string]struct{})

	for _, name := range goFilesIn(t, directory, true) {
		file, err := parser.ParseFile(fileSet, filepath.Join(directory, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s failed: %v", name, err)
		}

		locals := literalBindings(file)
		ast.Inspect(file, func(node ast.Node) bool {
			comparison, ok := node.(*ast.BinaryExpr)
			if !ok || (comparison.Op != token.EQL && comparison.Op != token.NEQ) {
				return true
			}
			if name, ok := pinnedOperand(comparison.X, comparison.Y, constants, locals); ok {
				pinned[name] = struct{}{}
			}
			if name, ok := pinnedOperand(comparison.Y, comparison.X, constants, locals); ok {
				pinned[name] = struct{}{}
			}
			return true
		})
	}

	return pinned
}

func pinnedOperand(operand, other ast.Expr, constants, locals map[string]string) (string, bool) {
	identifier, ok := operand.(*ast.Ident)
	if !ok {
		return "", false
	}
	constant, known := constants[identifier.Name]
	if !known {
		return "", false
	}
	compared, ok := literalOperand(other, locals)
	if !ok || compared != constant {
		return "", false
	}
	return identifier.Name, true
}

func literalOperand(operand ast.Expr, locals map[string]string) (string, bool) {
	switch typed := operand.(type) {
	case *ast.BasicLit:
		return literalText(typed), true
	case *ast.Ident:
		value, ok := locals[typed.Name]
		return value, ok
	}
	return "", false
}

func literalBindings(file *ast.File) map[string]string {
	bindings := make(map[string]string)

	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.ValueSpec:
			if len(typed.Names) == 1 && len(typed.Values) == 1 {
				if literal, ok := typed.Values[0].(*ast.BasicLit); ok {
					bindings[typed.Names[0].Name] = literalText(literal)
				}
			}
		case *ast.AssignStmt:
			identifier, ok := typed.Lhs[0].(*ast.Ident)
			if typed.Tok != token.DEFINE || !ok || len(typed.Lhs) != 1 || len(typed.Rhs) != 1 {
				return true
			}
			if literal, ok := typed.Rhs[0].(*ast.BasicLit); ok {
				bindings[identifier.Name] = literalText(literal)
			}
		}
		return true
	})

	return bindings
}

func literalText(literal *ast.BasicLit) string {
	unquoted, err := strconv.Unquote(literal.Value)
	if err != nil {
		return literal.Value
	}
	return unquoted
}

func productionIdentifiers(t *testing.T, moduleRoot string) map[string]struct{} {
	t.Helper()

	fileSet := token.NewFileSet()
	used := make(map[string]struct{})

	walkErr := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != moduleRoot && skippedSourceDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}

		file, parseErr := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			return parseErr
		}
		for name := range usedIdentifiers(file) {
			used[name] = struct{}{}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("reading the production sources failed: %v", walkErr)
	}

	return used
}

func usedIdentifiers(file *ast.File) map[string]struct{} {
	declared := make(map[token.Pos]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.ValueSpec:
			for _, name := range typed.Names {
				declared[name.Pos()] = true
			}
		case *ast.TypeSpec:
			declared[typed.Name.Pos()] = true
		case *ast.FuncDecl:
			declared[typed.Name.Pos()] = true
		case *ast.Field:
			for _, name := range typed.Names {
				declared[name.Pos()] = true
			}
		}
		return true
	})

	used := make(map[string]struct{})
	ast.Inspect(file, func(node ast.Node) bool {
		if identifier, ok := node.(*ast.Ident); ok && !declared[identifier.Pos()] {
			used[identifier.Name] = struct{}{}
		}
		return true
	})

	return used
}

func goFilesIn(t *testing.T, directory string, tests bool) []string {
	t.Helper()

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("reading %s failed: %v", directory, err)
	}

	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") != tests {
			continue
		}
		names = append(names, name)
	}

	return names
}

func skippedSourceDirectory(name string) bool {
	return name == "testdata" || name == "vendor" || name == "node_modules" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}
