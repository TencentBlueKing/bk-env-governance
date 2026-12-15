package support

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCLIHookSpecsRegisterExactlyTenIndependentIts(t *testing.T) {
	root := supportProjectRoot(t)
	path := filepath.Join(root, "tests/e2e/specs/component/cli_hooks.go")
	file := parseGoFile(t, path)
	itCount := 0
	skipCount := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		ident, ok := call.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		switch ident.Name {
		case "It":
			itCount++
		case "Skip", "XIt", "PIt":
			skipCount++
		}
		return true
	})
	require.Equal(t, 10, itCount)
	require.Zero(t, skipCount)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), `Label("story:136765505-cli-hooks")`)
	for _, userStory := range []string{"01", "02", "03", "04", "05", "06"} {
		require.Contains(t, string(data), `"us:`+userStory+`"`)
	}
}

func TestExistingHookSpecsRegisterExactlyEighteenWithNamedGates(t *testing.T) {
	root := supportProjectRoot(t)
	register := parseGoFile(t, filepath.Join(root, "tests/e2e/specs/environment/register.go"))
	count := 0
	ast.Inspect(register, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		fun, ok := call.Fun.(*ast.Ident)
		if !ok || fun.Name != "When" {
			return true
		}
		title, ok := call.Args[0].(*ast.BasicLit)
		if !ok || title.Value != `"组件生命周期 Hook"` {
			return true
		}
		ast.Inspect(call, func(child ast.Node) bool {
			childCall, ok := child.(*ast.CallExpr)
			if ok {
				if ident, ok := childCall.Fun.(*ast.Ident); ok && ident.Name == "It" {
					count++
				}
			}
			return true
		})
		return false
	})
	require.Equal(t, 18, count)

	lifecycle, err := os.ReadFile(filepath.Join(root, "tests/e2e/specs/environment/lifecycle_hooks.go"))
	require.NoError(t, err)
	require.NotContains(t, string(lifecycle), `t.Skip("requires full integration environment`)
	require.Contains(t, string(lifecycle), "named dependency")
}

func supportProjectRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func parseGoFile(t *testing.T, path string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.AllErrors)
	require.NoError(t, err)
	return file
}
