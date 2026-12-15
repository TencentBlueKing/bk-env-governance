// Package resource provides package functionality.
package resource

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- ReadFile tests ----------

func TestReadFile_FromDisk(t *testing.T) {
	// 测试场景：从磁盘读取有效 YAML 文件并解析
	dir := t.TempDir()
	path := filepath.Join(dir, "resource.yaml")
	content := "name: my-space\ndisplayName: \"My Space\"\ncount: 3\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))

	result, err := ReadFile(path)

	require.NoError(t, err)
	assert.Equal(t, "my-space", result["name"])
	assert.Equal(t, "My Space", result["displayName"])
	assert.Equal(t, 3, result["count"])
}

func TestReadFile_ValidYAML(t *testing.T) {
	// 测试场景：解析包含多种类型字段的 YAML
	dir := t.TempDir()
	path := filepath.Join(dir, "valid.yaml")
	content := "name: test\ndisplayName: \"Test\"\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))

	result, err := ReadFile(path)

	require.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Equal(t, "test", result["name"])
	assert.Equal(t, "Test", result["displayName"])
}

func TestReadFile_EmptyFile(t *testing.T) {
	// 测试场景：空文件应返回错误
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.yaml")
	require.NoError(t, os.WriteFile(path, []byte(""), 0644))

	result, err := ReadFile(path)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty input")
}

func TestReadFile_InvalidYAML(t *testing.T) {
	// 测试场景：无效 YAML 内容应返回解析错误
	dir := t.TempDir()
	path := filepath.Join(dir, "invalid.yaml")
	content := ":\n  bad:\n    - [invalid yaml\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))

	result, err := ReadFile(path)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing YAML")
}

func TestReadFile_NonExistentFile(t *testing.T) {
	// 测试场景：不存在的文件路径应返回文件读取错误
	result, err := ReadFile("/nonexistent/path/to/file.yaml")

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading file")
}

func TestReadFile_YAMLOnlyComment(t *testing.T) {
	// 测试场景：仅包含注释的 YAML 文件（解析后为空文档）应返回错误
	dir := t.TempDir()
	path := filepath.Join(dir, "comment.yaml")
	content := "# this is a comment\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))

	result, err := ReadFile(path)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty document")
}

// ---------- HasFileFlag tests ----------

func TestHasFileFlag_Set(t *testing.T) {
	// 测试场景：-f 标志已设置时应返回 true
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")
	require.NoError(t, cmd.Flags().Set("file", "test.yaml"))

	assert.True(t, HasFileFlag(cmd))
}

func TestHasFileFlag_NotSet(t *testing.T) {
	// 测试场景：-f 标志已注册但未设置时应返回 false
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")

	assert.False(t, HasFileFlag(cmd))
}

func TestHasFileFlag_NoFlagRegistered(t *testing.T) {
	// 测试场景：命令未注册 -f 标志时应返回 false
	cmd := &cobra.Command{Use: "test"}

	assert.False(t, HasFileFlag(cmd))
}

// ---------- ValidateNoFieldFlags tests ----------

func newTestCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")
	cmd.Flags().String("space", "", "space")
	cmd.Flags().String("name", "", "resource name")
	cmd.Flags().String("output", "", "output format")
	return cmd
}

func TestValidateNoFieldFlags_NoConflict(t *testing.T) {
	// 测试场景：-f 与允许的路径标志同时设置不应报错
	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("file", "test.yaml"))
	require.NoError(t, cmd.Flags().Set("space", "my-space"))
	require.NoError(t, cmd.Flags().Set("output", "json"))

	err := ValidateNoFieldFlags(cmd)

	assert.NoError(t, err)
}

func TestValidateNoFieldFlags_Conflict(t *testing.T) {
	// 测试场景：-f 与字段标志（如 --name）同时设置应返回冲突错误
	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("file", "test.yaml"))
	require.NoError(t, cmd.Flags().Set("name", "my-resource"))

	err := ValidateNoFieldFlags(cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--name")
	assert.Contains(t, err.Error(), "-f flag")
}

func TestValidateNoFieldFlags_NoFileFlag(t *testing.T) {
	// 测试场景：-f 未设置时，任何标志组合都不应报错
	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("name", "my-resource"))

	err := ValidateNoFieldFlags(cmd)

	assert.NoError(t, err)
}

// ---------- ReadFileOrFlags tests ----------

func TestReadFileOrFlags_WithFile(t *testing.T) {
	// 测试场景：-f 已设置时应读取文件，不调用 flagCollector
	dir := t.TempDir()
	path := filepath.Join(dir, "resource.yaml")
	content := "name: from-file\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))

	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")
	require.NoError(t, cmd.Flags().Set("file", path))

	collectorCalled := false
	collector := func() (map[string]interface{}, error) {
		collectorCalled = true
		return nil, nil
	}

	result, err := ReadFileOrFlags(cmd, collector)

	require.NoError(t, err)
	assert.False(t, collectorCalled, "flagCollector should not be called when -f is set")
	assert.Equal(t, "from-file", result["name"])
}

func TestReadFileOrFlags_WithoutFile(t *testing.T) {
	// 测试场景：-f 未设置时应调用 flagCollector
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")

	expected := map[string]interface{}{"name": "from-flags"}
	collectorCalled := false
	collector := func() (map[string]interface{}, error) {
		collectorCalled = true
		return expected, nil
	}

	result, err := ReadFileOrFlags(cmd, collector)

	require.NoError(t, err)
	assert.True(t, collectorCalled, "flagCollector should be called when -f is not set")
	assert.Equal(t, expected, result)
}

func TestReadFileOrFlags_WithFileAndConflict(t *testing.T) {
	// 测试场景：-f 与字段标志同时设置时应返回冲突错误
	dir := t.TempDir()
	path := filepath.Join(dir, "resource.yaml")
	require.NoError(t, os.WriteFile(path, []byte("name: test\n"), 0644))

	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("file", path))
	require.NoError(t, cmd.Flags().Set("name", "conflict"))

	collector := func() (map[string]interface{}, error) {
		t.Fatal("flagCollector should not be called")
		return nil, nil
	}

	result, err := ReadFileOrFlags(cmd, collector)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--name")
}

func TestValidateNoFieldFlags_SpaceScopedAllowed(t *testing.T) {
	// 测试场景：-f 与 --space-scoped 同时设置不应报错（路由类 flag）
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")
	cmd.Flags().String("space", "", "space")
	cmd.Flags().Bool("space-scoped", false, "space scoped")

	require.NoError(t, cmd.Flags().Set("file", "test.yaml"))
	require.NoError(t, cmd.Flags().Set("space", "my-space"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	err := ValidateNoFieldFlags(cmd)

	assert.NoError(t, err)
}

func TestValidateNoFieldFlags_SpaceScopedWithFieldFlagStillConflicts(t *testing.T) {
	// 测试场景：-f + --space-scoped 合法，但字段 flag 仍应报冲突
	cmd := newTestCmd()
	cmd.Flags().Bool("space-scoped", false, "space scoped")

	require.NoError(t, cmd.Flags().Set("file", "test.yaml"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))
	require.NoError(t, cmd.Flags().Set("name", "conflict"))

	err := ValidateNoFieldFlags(cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--name")
}

// --- Additional coverage: multiple conflicting field flags ---

func TestValidateNoFieldFlags_MultipleConflicts_ReportsFirst(t *testing.T) {
	// 测试场景：多个字段 flag 同时与 -f 冲突时，只报告第一个发现的
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("file", "f", "", "resource file")
	cmd.Flags().String("space", "", "space")
	cmd.Flags().String("name", "", "resource name")
	cmd.Flags().String("description", "", "description")

	require.NoError(t, cmd.Flags().Set("file", "test.yaml"))
	require.NoError(t, cmd.Flags().Set("name", "conflict1"))
	require.NoError(t, cmd.Flags().Set("description", "conflict2"))

	err := ValidateNoFieldFlags(cmd)

	require.Error(t, err)
	// Should report one of the conflicting flags
	errMsg := err.Error()
	assert.True(t,
		strings.Contains(errMsg, "--name") || strings.Contains(errMsg, "--description"),
		"expected error to mention one of the conflicting flags, got: %s", errMsg)
}

// --- Additional coverage: ReadFile with nested YAML ---

func TestReadFile_NestedYAML(t *testing.T) {
	// 测试场景：包含嵌套结构的 YAML 文件应正确解析
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "env.yaml")

	content := "" +
		"name: my-env\n" +
		"displayName: \"测试环境\"\n" +
		"config:\n" +
		"  namespace: ns-xxx\n" +
		"  clusterId: cls-001\n" +
		"  region: gz\n" +
		"labels:\n" +
		"  team: backend\n" +
		"  env: test\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))

	result, err := ReadFile(path)
	require.NoError(t, err)

	assert.Equal(t, "my-env", result["name"])
	assert.Equal(t, "测试环境", result["displayName"])

	config, ok := result["config"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "ns-xxx", config["namespace"])
	assert.Equal(t, "cls-001", config["clusterId"])

	labels, ok := result["labels"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "backend", labels["team"])
}

// --- Additional coverage: ReadFile with numeric/boolean values ---

func TestReadFile_MixedTypes(t *testing.T) {
	// 测试场景：YAML 中包含数字和布尔值时应保持正确类型
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "space.yaml")

	content := "" +
		"name: my-space\n" +
		"quota:\n" +
		"  maxEnvironments: 10\n" +
		"  maxComponents: 50\n" +
		"force: true\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))

	result, err := ReadFile(path)
	require.NoError(t, err)

	assert.Equal(t, "my-space", result["name"])
	assert.Equal(t, true, result["force"])

	quota, ok := result["quota"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, 10, quota["maxEnvironments"])
	assert.Equal(t, 50, quota["maxComponents"])
}
