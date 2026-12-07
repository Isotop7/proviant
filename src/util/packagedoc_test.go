package util

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	documentationImportPattern = regexp.MustCompile(`(?m)^import "([^"]+)"$`)
	identifierPattern          = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

// TestGeneratedPackageDocumentationCoversExportedSymbols pins the generated
// package documentation against the exported symbols of every package in the
// module. A symbol added to the source without regenerating src/docs/README.md
// leaves the published documentation behind its source, and nothing else
// notices: the artifact is only written by `task packagedoc`.
func TestGeneratedPackageDocumentationCoversExportedSymbols(t *testing.T) {
	moduleRoot := ".."

	documentation, err := os.ReadFile(filepath.Join(moduleRoot, "docs", "README.md"))
	if err != nil {
		t.Fatalf("reading the generated package documentation failed: %v", err)
	}

	sections := documentationSections(string(documentation))

	for _, pkg := range packagesOf(t, moduleRoot) {
		t.Run(pkg.importPath, func(t *testing.T) {
			section, documented := sections[pkg.importPath]
			if !documented {
				t.Fatalf("package %s has no section in docs/README.md — run 'task packagedoc'", pkg.importPath)
			}

			identifiers := make(map[string]struct{})
			for _, identifier := range identifierPattern.FindAllString(section, -1) {
				identifiers[identifier] = struct{}{}
			}

			for _, symbol := range pkg.exportedSymbols {
				if _, found := identifiers[symbol]; !found {
					t.Errorf("%s is not documented in docs/README.md — run 'task packagedoc'", symbol)
				}
			}
		})
	}
}

type documentedPackage struct {
	importPath      string
	exportedSymbols []string
}

func modulePathOf(goModPath string) (string, error) {
	raw, err := os.ReadFile(goModPath)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if path, found := strings.CutPrefix(strings.TrimSpace(line), "module "); found {
			return strings.TrimSpace(path), nil
		}
	}
	return "", fmt.Errorf("%s declares no module path", goModPath)
}

// documentationSections maps a package import path to the part of the
// generated documentation that belongs to it. The heading alone repeats for
// packages of the same name, the import path does not.
func documentationSections(documentation string) map[string]string {
	sections := make(map[string]string)
	var heading string
	var body strings.Builder

	flush := func() {
		if path := documentationImportPattern.FindStringSubmatch(body.String()); path != nil {
			sections[path[1]] = body.String()
		}
		heading = ""
		body.Reset()
	}

	for line := range strings.SplitSeq(documentation, "\n") {
		if strings.HasPrefix(line, "# ") {
			flush()
			heading = strings.TrimPrefix(line, "# ")
			continue
		}
		if heading != "" {
			body.WriteString(line)
			body.WriteString("\n")
		}
	}
	flush()

	return sections
}

func packagesOf(t *testing.T, moduleRoot string) []documentedPackage {
	t.Helper()

	modulePath, err := modulePathOf(filepath.Join(moduleRoot, "go.mod"))
	if err != nil {
		t.Fatalf("reading the module path failed: %v", err)
	}

	var packages []documentedPackage
	walkErr := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if path != moduleRoot && skippedDirectory(entry.Name()) {
			return filepath.SkipDir
		}

		buildPackage, importErr := build.ImportDir(path, 0)
		if importErr != nil || len(buildPackage.GoFiles) == 0 {
			return nil
		}

		relative, relErr := filepath.Rel(moduleRoot, path)
		if relErr != nil {
			return relErr
		}
		importPath := modulePath
		if relative != "." {
			importPath = modulePath + "/" + filepath.ToSlash(relative)
		}

		packages = append(packages, documentedPackage{
			importPath:      importPath,
			exportedSymbols: exportedSymbols(t, path, buildPackage.GoFiles),
		})
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walking the module failed: %v", walkErr)
	}

	return packages
}

func skippedDirectory(name string) bool {
	return name == "testdata" || name == "vendor" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func exportedSymbols(t *testing.T, directory string, files []string) []string {
	t.Helper()

	fileSet := token.NewFileSet()
	var symbols []string

	for _, name := range files {
		file, err := parser.ParseFile(fileSet, filepath.Join(directory, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s failed: %v", name, err)
		}

		for _, declaration := range file.Decls {
			switch typed := declaration.(type) {
			case *ast.FuncDecl:
				if !typed.Name.IsExported() {
					continue
				}
				if typed.Recv != nil && !receiverIsExported(typed.Recv) {
					continue
				}
				symbols = append(symbols, typed.Name.Name)
			case *ast.GenDecl:
				for _, spec := range typed.Specs {
					switch typedSpec := spec.(type) {
					case *ast.TypeSpec:
						if typedSpec.Name.IsExported() {
							symbols = append(symbols, typedSpec.Name.Name)
						}
					case *ast.ValueSpec:
						for _, identifier := range typedSpec.Names {
							if identifier.IsExported() {
								symbols = append(symbols, identifier.Name)
							}
						}
					}
				}
			}
		}
	}

	return symbols
}

func receiverIsExported(receiver *ast.FieldList) bool {
	if len(receiver.List) == 0 {
		return false
	}
	expression := receiver.List[0].Type
	if pointer, ok := expression.(*ast.StarExpr); ok {
		expression = pointer.X
	}
	if index, ok := expression.(*ast.IndexExpr); ok {
		expression = index.X
	}
	if index, ok := expression.(*ast.IndexListExpr); ok {
		expression = index.X
	}
	identifier, ok := expression.(*ast.Ident)
	return ok && identifier.IsExported()
}
