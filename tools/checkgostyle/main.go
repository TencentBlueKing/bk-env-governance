// Package main provides repository-specific Go style checks.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

type issue struct {
	path string
	line int
	rule string
	msg  string
}

var (
	fixPackageComments = flag.Bool("fix-package-comments", false, "insert generic file header package comments")
	rootDir            = flag.String("root", ".", "repository root")
	leadingSpaceRE     = regexp.MustCompile(`^ +\S`)
)

func main() {
	flag.Parse()

	files, err := collectGoFiles(*rootDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "collect go files: %v\n", err)
		os.Exit(1)
	}

	if *fixPackageComments {
		for _, path := range files {
			if err := fixMissingPackageComment(path); err != nil {
				fmt.Fprintf(os.Stderr, "fix package comment for %s: %v\n", path, err)
				os.Exit(1)
			}
		}
	}

	var issues []issue
	for _, path := range files {
		fileIssues, err := checkFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "check %s: %v\n", path, err)
			os.Exit(1)
		}
		issues = append(issues, fileIssues...)
	}

	if len(issues) == 0 {
		return
	}

	for _, item := range issues {
		fmt.Printf("%s:%d: %s: %s\n", item.path, item.line, item.rule, item.msg)
	}
	os.Exit(1)
}

func collectGoFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			switch {
			case path == ".":
				return nil
			case strings.HasPrefix(path, "./.git"),
				strings.HasPrefix(path, "./vendor"),
				strings.HasPrefix(path, "./api/proto"),
				strings.HasPrefix(path, "./internal/apiclient"):
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("Code generated")) {
			return nil
		}
		files = append(files, path)
		return nil
	})
	return files, err
}

func checkFile(path string) ([]issue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var issues []issue
	lines := splitLines(data)
	for i, line := range lines {
		if utf8.RuneCountInString(strings.TrimRight(line, "\r")) > 120 {
			issues = append(issues, issue{
				path: path,
				line: i + 1,
				rule: "gostyle/lll",
				msg:  "line exceeds 120 characters",
			})
		}
		if leadingSpaceRE.MatchString(line) {
			issues = append(issues, issue{
				path: path,
				line: i + 1,
				rule: "gostyle/indent",
				msg:  "Go source file should only use tab for indent",
			})
		}
	}

	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, path, data, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	if ok, line := hasFilePackageComment(lines, parsed.Name.Name, fset.Position(parsed.Package).Line); !ok {
		issues = append(issues, issue{
			path: path,
			line: line,
			rule: "gostyle/packagecomment",
			msg:  fmt.Sprintf("package comment should be in the form \"Package %s ...\"", parsed.Name.Name),
		})
	}

	for _, spec := range parsed.Imports {
		if spec.Name != nil && spec.Name.Name == "_" && !hasImportComment(spec) {
			issues = append(issues, issue{
				path: path,
				line: fset.Position(spec.Pos()).Line,
				rule: "gostyle/blankimport",
				msg:  "blank import should have an explanatory comment",
			})
		}
	}

	isTestFile := strings.HasSuffix(path, "_test.go")
	for _, decl := range parsed.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			if !isTestFile && node.Name.IsExported() && !hasDocPrefix(node.Doc, node.Name.Name) {
				issues = append(issues, issue{
					path: path,
					line: fset.Position(node.Pos()).Line,
					rule: "gostyle/exportedfunc",
					msg:  fmt.Sprintf("exported function comment should be in the form \"%s ...\"", node.Name.Name),
				})
			}
		case *ast.GenDecl:
			issues = append(issues, checkTypeDecls(path, fset, node, isTestFile)...)
		}
	}

	ast.Inspect(parsed, func(n ast.Node) bool {
		block, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		for _, stmt := range block.List {
			declStmt, ok := stmt.(*ast.DeclStmt)
			if !ok {
				continue
			}
			genDecl, ok := declStmt.Decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			issues = append(issues, checkTypeDecls(path, fset, genDecl, isTestFile)...)
		}
		return true
	})

	return issues, nil
}

func splitLines(data []byte) []string {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lines := make([]string, 0, 64)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines
}

func hasFilePackageComment(lines []string, pkgName string, pkgLine int) (bool, int) {
	if pkgLine <= 1 {
		return false, pkgLine
	}

	i := pkgLine - 2
	for i >= 0 && strings.TrimSpace(lines[i]) == "" {
		i--
	}
	if i < 0 {
		return false, pkgLine
	}

	var commentLines []string
	for i >= 0 {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "//go:build") || strings.HasPrefix(trimmed, "// +build") {
			break
		}
		if strings.HasPrefix(trimmed, "//") {
			commentLines = append([]string{strings.TrimSpace(strings.TrimPrefix(trimmed, "//"))}, commentLines...)
			i--
			continue
		}
		break
	}

	if len(commentLines) == 0 {
		return false, pkgLine
	}
	comment := strings.Join(commentLines, " ")
	return strings.HasPrefix(comment, "Package "+pkgName+" "), pkgLine
}

func hasImportComment(spec *ast.ImportSpec) bool {
	return spec.Doc != nil || spec.Comment != nil
}

func checkTypeDecls(path string, fset *token.FileSet, decl *ast.GenDecl, isTestFile bool) []issue {
	if decl.Tok != token.TYPE {
		return nil
	}

	var issues []issue
	for _, spec := range decl.Specs {
		typeSpec, ok := spec.(*ast.TypeSpec)
		if !ok || !typeSpec.Name.IsExported() {
			continue
		}
		if _, ok := typeSpec.Type.(*ast.StructType); !ok {
			continue
		}
		if isTestFile {
			continue
		}
		doc := typeSpec.Doc
		if doc == nil && len(decl.Specs) == 1 {
			doc = decl.Doc
		}
		if !hasDocPrefix(doc, typeSpec.Name.Name) {
			issues = append(issues, issue{
				path: path,
				line: fset.Position(typeSpec.Pos()).Line,
				rule: "gostyle/structcomment",
				msg:  fmt.Sprintf("exported struct comment should be in the form \"%s ...\"", typeSpec.Name.Name),
			})
		}
	}
	return issues
}

func hasDocPrefix(doc *ast.CommentGroup, name string) bool {
	if doc == nil {
		return false
	}
	text := strings.TrimSpace(doc.Text())
	return strings.HasPrefix(text, name+" ")
}

func fixMissingPackageComment(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, path, data, parser.PackageClauseOnly)
	if err != nil {
		return err
	}

	lines := splitLines(data)
	pkgLine := fset.Position(parsed.Package).Line
	if ok, _ := hasFilePackageComment(lines, parsed.Name.Name, pkgLine); ok {
		return nil
	}

	comment := fmt.Sprintf("// Package %s provides package functionality.\n", parsed.Name.Name)
	lineIndex := pkgLine - 1
	if lineIndex < 0 || lineIndex > len(lines) {
		return errors.New("invalid package line")
	}

	var out bytes.Buffer
	scanner := bufio.NewScanner(bytes.NewReader(data))
	currentLine := 1
	for scanner.Scan() {
		if currentLine == pkgLine {
			out.WriteString(comment)
		}
		out.WriteString(scanner.Text())
		out.WriteByte('\n')
		currentLine++
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	return os.WriteFile(path, out.Bytes(), 0o644)
}
