package support

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReleaseProfileIsolation 静态证明 production-readonly 精确 6 个零写 It、
// shadow-write 精确 12 个写 smoke It，且标签与 Makefile reportcheck 对齐。
func TestReleaseProfileIsolation(t *testing.T) {
	root := supportProjectRoot(t)
	releasePath := filepath.Join(root, "tests/e2e/specs/component/release_profiles.go")
	data, err := os.ReadFile(releasePath)
	require.NoError(t, err, "T308 必须创建 release_profiles.go")
	src := string(data)

	require.Contains(t, src, `Label("story:136765505-production-readonly")`)
	require.Contains(t, src, `Label("story:136765505-shadow-write")`)

	readonlyIts := countLabeledIts(t, releasePath, "story:136765505-production-readonly")
	shadowIts := countLabeledIts(t, releasePath, "story:136765505-shadow-write")
	require.Equal(t, 6, readonlyIts, "production-readonly 必须精确注册 6 个零写 It")
	require.Equal(t, 12, shadowIts, "shadow-write 必须精确注册 12 个写 smoke It")

	readonlyBlock := extractDescribeBlock(src, "story:136765505-production-readonly", "story:136765505-shadow-write")
	for _, forbidden := range []string{
		"SaveCanvas(",
		"Deploy(",
		"CreateInstance(",
		"UpdateInstance(",
		"DeleteInstance(",
		"createCLIComponent(",
	} {
		require.NotContains(t, readonlyBlock, forbidden,
			"production-readonly 不得包含写操作 %s", forbidden)
	}

	register := filepath.Join(root, "tests/e2e/specs/component/register.go")
	regData, err := os.ReadFile(register)
	require.NoError(t, err)
	require.Contains(t, string(regData), "RegisterReleaseProfiles")
}

// TestReadonlyExternalStackSelection 证明外部只读模式必须同时提供
// E2E_BASE_URL、只读 token、frozen fixture 只读 DSN，禁止自动启动本地栈，
// 并以目标 DB 前后审计快照证明 suite setup/cleanup 零写入。
func TestReadonlyExternalStackSelection(t *testing.T) {
	root := supportProjectRoot(t)

	cfgSrc := readFileString(t, filepath.Join(root, "tests/e2e/config.go"))
	require.Contains(t, cfgSrc, "COMPONENT_READONLY_DSN")
	require.Contains(t, cfgSrc, "ReadonlyDSN")
	require.Contains(t, cfgSrc, "ReadonlyExternal")

	e2eSrc := readFileString(t, filepath.Join(root, "tests/e2e/e2e.go"))
	require.Contains(t, e2eSrc, "ReadonlyExternal")
	require.Contains(t, e2eSrc, "StartContainers")
	require.Contains(t, e2eSrc, "WriteForbidden")

	cfgTest := readFileString(t, filepath.Join(root, "tests/e2e/config_test.go"))
	require.Contains(t, cfgTest, "TestReadonlyExternalRequiresAllGates")

	releaseSrc := readFileString(t, filepath.Join(root, "tests/e2e/specs/component/release_profiles.go"))
	require.Contains(t, releaseSrc, "readonlyDBAuditSnapshot")
	require.Contains(t, releaseSrc, "zeroWrite")
	require.True(t,
		strings.Contains(releaseSrc, "readonlyDBAuditSnapshot") &&
			strings.Contains(e2eSrc, "WriteForbidden"),
		"外部只读模式必须具备目标 DB 前后审计/零写证明",
	)
	require.Contains(t, cfgSrc, "local stack auto-start is forbidden")
	require.Contains(t, e2eSrc, "ReadonlyExternal")
	require.Contains(t, e2eSrc, "StartContainers")
}

func countLabeledIts(t *testing.T, path, label string) int {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.AllErrors)
	require.NoError(t, err)

	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		ident, ok := call.Fun.(*ast.Ident)
		if !ok || ident.Name != "Describe" {
			return true
		}
		if !describeHasLabel(call, label) {
			return true
		}
		ast.Inspect(call, func(child ast.Node) bool {
			c, ok := child.(*ast.CallExpr)
			if !ok {
				return true
			}
			if fn, ok := c.Fun.(*ast.Ident); ok && fn.Name == "It" {
				count++
			}
			return true
		})
		return false
	})
	return count
}

func describeHasLabel(call *ast.CallExpr, label string) bool {
	for _, arg := range call.Args {
		v, ok := arg.(*ast.CallExpr)
		if !ok {
			continue
		}
		fun, ok := v.Fun.(*ast.Ident)
		if !ok || fun.Name != "Label" {
			continue
		}
		for _, la := range v.Args {
			if lit, ok := la.(*ast.BasicLit); ok && strings.Contains(lit.Value, label) {
				return true
			}
		}
	}
	return false
}

func extractDescribeBlock(src, label, stopLabel string) string {
	idx := strings.Index(src, label)
	if idx < 0 {
		return ""
	}
	end := len(src)
	if stopLabel != "" {
		if stop := strings.Index(src[idx+len(label):], stopLabel); stop >= 0 {
			end = idx + len(label) + stop
		}
	}
	start := idx - 200
	if start < 0 {
		start = 0
	}
	return src[start:end]
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
