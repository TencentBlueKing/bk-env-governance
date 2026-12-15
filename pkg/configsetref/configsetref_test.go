package configsetref

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type fakeSource struct {
	versions map[string][]*model.ConfigSetVersion // name -> versions (index = version-1)
	calls    int
	err      error
}

func (f *fakeSource) GetVersion(
	_ context.Context, spaceID, name string, version int,
) (*model.ConfigSet, *model.ConfigSetVersion, error) {
	f.calls++
	if f.err != nil {
		return nil, nil, f.err
	}
	vs, ok := f.versions[spaceID+"/"+name]
	if !ok {
		return nil, nil, nil
	}
	b := &model.ConfigSet{Name: name, SpaceID: spaceID, LatestVersion: len(vs)}
	if version <= 0 {
		version = len(vs)
	}
	if version > len(vs) {
		return b, nil, nil
	}
	return b, vs[version-1], nil
}

func version(v int, files map[string]string) *model.ConfigSetVersion {
	out := &model.ConfigSetVersion{Version: v}
	for name, content := range files {
		out.Files = append(out.Files, model.ConfigSetFile{Name: name, Content: content, SHA256: Digest(content)})
	}
	return out
}

func newSource() *fakeSource {
	return &fakeSource{versions: map[string][]*model.ConfigSetVersion{
		"sp/game": {
			version(1, map[string]string{"start.sh": "echo v1", "avatar.env": "ip={{ .sbx.ips }}"}),
			version(2, map[string]string{"start.sh": "echo v2", "avatar.env": "ip={{ .sbx.ips }}"}),
		},
	}}
}

func TestParse(t *testing.T) {
	cases := []struct {
		in      string
		ok      bool
		wantErr bool
		ref     Ref
	}{
		{in: "plain", ok: false},
		{in: "{{ .a.b }}", ok: false},
		{in: `{{ configSetFile "game/start.sh" }}`, ok: true, ref: Ref{"game", "start.sh"}},
		{in: `  {{configSetFile "game/start.sh"}}` + "\n", ok: true, ref: Ref{"game", "start.sh"}},
		{in: `{{- configSetFile "game/a_b-1.env" -}}`, ok: true, ref: Ref{"game", "a_b-1.env"}},
		{in: `x {{ configSetFile "game/start.sh" }}`, wantErr: true},
		{in: `{{ configSetFile "game/start.sh" | upper }}`, wantErr: true},
		{in: `{{ configSetFile "game" }}`, wantErr: true},
		{in: `{{ configSetFile "Game/start.sh" }}`, wantErr: true},
		{in: `{{ configSetFile "game/a/b" }}`, wantErr: true},
	}
	for _, c := range cases {
		ref, ok, err := Parse(c.in)
		if c.wantErr {
			assert.Error(t, err, c.in)
			continue
		}
		require.NoError(t, err, c.in)
		assert.Equal(t, c.ok, ok, c.in)
		assert.Equal(t, c.ref, ref, c.in)
	}
	assert.Equal(t, `{{ configSetFile "game/start.sh" }}`, Ref{"game", "start.sh"}.Expression())
}

func TestValidate(t *testing.T) {
	ok := map[string]any{"deploy": map[string]any{"scripts": []any{
		map[string]any{"name": "start", "content": `{{ configSetFile "game/start.sh" }}`},
	}}}
	require.NoError(t, Validate(ok))

	mixed := map[string]any{"deploy": map[string]any{"scripts": []any{
		map[string]any{"content": `#!/bin/sh {{ configSetFile "game/start.sh" }}`},
	}}}
	err := Validate(mixed)
	require.Error(t, err)
	assert.True(t, IsError(err))
	assert.Contains(t, err.Error(), "deploy.scripts[0].content")

	inPolicies := map[string]any{"policies": map[string]any{"x": `{{ configSetFile "game/a" }}`}}
	assert.Error(t, Validate(inPolicies))
	inHooks := map[string]any{"hooks": []any{map[string]any{"body": `{{ configSetFile "game/a" }}`}}}
	assert.Error(t, Validate(inHooks))
	assert.False(t, HasRefs(inHooks))
	assert.True(t, HasRefs(ok))
}

func TestExpandConfig(t *testing.T) {
	src := newSource()
	config := map[string]any{
		"carrier": map[string]any{"name": "sbx"},
		"config_templates": []any{
			map[string]any{"path": "/a", "content": `{{ configSetFile "game/avatar.env" }}`},
		},
		"deploy": map[string]any{"scripts": []any{
			map[string]any{"name": "start", "content": `{{ configSetFile "game/start.sh" }}`},
		}},
		"hooks": []any{map[string]any{"x": "keep"}},
	}
	exp := NewExpander(src, "sp", nil)
	out, refs, err := exp.ExpandConfig(context.Background(), config)
	require.NoError(t, err)
	assert.Equal(t, "echo v2", out["deploy"].(map[string]any)["scripts"].([]any)[0].(map[string]any)["content"])
	assert.Equal(t, "ip={{ .sbx.ips }}", out["config_templates"].([]any)[0].(map[string]any)["content"])
	assert.Equal(t, config["hooks"], out["hooks"])
	// 入参不变
	assert.Equal(t, `{{ configSetFile "game/start.sh" }}`,
		config["deploy"].(map[string]any)["scripts"].([]any)[0].(map[string]any)["content"])
	require.Len(t, refs, 2)
	assert.Equal(t, model.ConfigSetFileRef{ConfigSet: "game", Version: 2, File: "avatar.env", SHA256: Digest("ip={{ .sbx.ips }}")}, refs[0])
	assert.Equal(t, "start.sh", refs[1].File)
	assert.Equal(t, 1, src.calls, "同一配置集只读取一次")

	// 按记录版本展开
	pinned := NewExpander(src, "sp", model.ConfigSetRefs{{ConfigSet: "game", Version: 1, File: "start.sh"}})
	out, refs, err = pinned.ExpandConfig(context.Background(), config)
	require.NoError(t, err)
	assert.Equal(t, "echo v1", out["deploy"].(map[string]any)["scripts"].([]any)[0].(map[string]any)["content"])
	assert.Equal(t, 1, refs[0].Version)

	changes := CompareRefs(refs, model.ConfigSetRefs{
		{ConfigSet: "game", Version: 2, File: "start.sh", SHA256: Digest("echo v2")},
		{ConfigSet: "game", Version: 2, File: "avatar.env", SHA256: Digest("ip={{ .sbx.ips }}")},
	})
	require.Len(t, changes, 1)
	assert.Equal(t, "game/start.sh：v1 → v2", changes[0].String())
}

func TestExpandConfig_Errors(t *testing.T) {
	src := newSource()
	ctx := context.Background()
	cfg := func(path string) map[string]any {
		return map[string]any{"content": `{{ configSetFile "` + path + `" }}`}
	}
	_, _, err := NewExpander(src, "sp", nil).ExpandConfig(ctx, cfg("missing/a.sh"))
	assert.True(t, IsError(err))
	assert.Contains(t, err.Error(), "不存在配置集 missing")

	_, _, err = NewExpander(src, "other", nil).ExpandConfig(ctx, cfg("game/start.sh"))
	assert.True(t, IsError(err), "不同空间不可解析")

	_, _, err = NewExpander(src, "sp", nil).ExpandConfig(ctx, cfg("game/none.sh"))
	assert.True(t, IsError(err))
	assert.Contains(t, err.Error(), "不存在文件 none.sh")

	_, _, err = NewExpander(src, "sp", model.ConfigSetRefs{{ConfigSet: "game", Version: 9}}).ExpandConfig(ctx, cfg("game/start.sh"))
	assert.True(t, IsError(err))

	_, _, err = NewExpander(nil, "sp", nil).ExpandConfig(ctx, cfg("game/start.sh"))
	assert.Error(t, err)
	assert.False(t, IsError(err))

	src.err = errors.New("db down")
	_, _, err = NewExpander(src, "sp", nil).ExpandConfig(ctx, cfg("game/start.sh"))
	assert.Error(t, err)
	assert.False(t, IsError(err))

	// 无引用时不访问配置集
	out, refs, err := NewExpander(nil, "sp", nil).ExpandConfig(ctx, map[string]any{"a": "b"})
	require.NoError(t, err)
	assert.Nil(t, refs)
	assert.Equal(t, "b", out["a"])

	// 展开后超限
	big := strings.Repeat("x", MaxFileBytes)
	src.err = nil
	src.versions["sp/big"] = []*model.ConfigSetVersion{version(1, map[string]string{"a": big})}
	many := map[string]any{}
	for _, k := range []string{"a", "b", "c", "d", "e"} {
		many[k] = `{{ configSetFile "big/a" }}`
	}
	_, _, err = NewExpander(src, "sp", nil).ExpandConfig(ctx, many)
	assert.True(t, IsError(err))
}

func TestExpandJSON(t *testing.T) {
	src := newSource()
	ctx := context.Background()
	plain := model.JSON(`{"a":"b"}`)
	out, refs, err := NewExpander(src, "sp", nil).ExpandJSON(ctx, plain)
	require.NoError(t, err)
	assert.Equal(t, plain, out)
	assert.Nil(t, refs)

	out, refs, err = NewExpander(src, "sp", nil).ExpandJSON(ctx, model.JSON(`{"a":"{{ configSetFile \"game/start.sh\" }}"}`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":"echo v2"}`, string(out))
	assert.Len(t, refs, 1)

	_, _, err = NewExpander(src, "sp", nil).ExpandJSON(ctx, model.JSON(`{`))
	assert.Error(t, err)
	out, _, err = NewExpander(src, "sp", nil).ExpandJSON(ctx, nil)
	require.NoError(t, err)
	assert.Nil(t, out)
}

func TestNormalizeFiles(t *testing.T) {
	files, total, err := NormalizeFiles([]model.ConfigSetFile{{Name: "start.sh", Content: "echo", Group: " 生命周期 "}})
	require.NoError(t, err)
	assert.Equal(t, 4, total)
	assert.Equal(t, Digest("echo"), files[0].SHA256)
	assert.Equal(t, "生命周期", files[0].Group)

	bad := [][]model.ConfigSetFile{
		nil,
		{{Name: "a/b", Content: "x"}},
		{{Name: "a", Content: "x"}, {Name: "a", Content: "y"}},
		{{Name: "a", Content: "x\x00"}},
		{{Name: "a", Content: string([]byte{0xff, 0xfe})}},
		{{Name: "a", Content: strings.Repeat("x", MaxFileBytes+1)}},
		{{Name: "a", Content: `{{ configSetFile "g/b" }}`}},
		{{Name: "a", Content: "x", Description: strings.Repeat("说", 513)}},
		{{Name: "a", Content: "x", Group: strings.Repeat("组", maxGroupLen+1)}},
	}
	for i, files := range bad {
		_, _, err := NormalizeFiles(files)
		assert.Error(t, err, "case %d", i)
	}

	tooMany := make([]model.ConfigSetFile, MaxFiles+1)
	for i := range tooMany {
		tooMany[i] = model.ConfigSetFile{Name: "f" + strings.Repeat("x", i%3) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)}
	}
	_, _, err = NormalizeFiles(tooMany)
	assert.Error(t, err)

	tooBig := make([]model.ConfigSetFile, 5)
	for i := range tooBig {
		tooBig[i] = model.ConfigSetFile{Name: string(rune('a' + i)), Content: strings.Repeat("x", MaxFileBytes)}
	}
	_, _, err = NormalizeFiles(tooBig)
	assert.Error(t, err)
}

func TestDiffFiles(t *testing.T) {
	from := model.ConfigSetFiles{{Name: "a", SHA256: "1"}, {Name: "b", SHA256: "2"}, {Name: "c", SHA256: "3"}}
	to := model.ConfigSetFiles{{Name: "a", SHA256: "1", Description: "d"}, {Name: "b", SHA256: "9"}, {Name: "d", SHA256: "4"}}
	changes := DiffFiles(from, to)
	require.Len(t, changes, 3)
	assert.Equal(t, FileChange{Op: FileModified, Name: "b", FromSHA256: "2", ToSHA256: "9"}, changes[0])
	assert.Equal(t, FileRemoved, changes[1].Op)
	assert.Equal(t, FileAdded, changes[2].Op)
	assert.False(t, SameFiles(from, to))
	assert.True(t, SameFiles(from, from))
	assert.False(t, SameFiles(from, from[:1]))
	assert.False(t, SameFiles(
		model.ConfigSetFiles{{Name: "a", SHA256: "1", Group: "g1"}},
		model.ConfigSetFiles{{Name: "a", SHA256: "1", Group: "g2"}},
	))
}

func TestCollectAndContains(t *testing.T) {
	v := map[string]any{
		"a":        `{{ configSetFile "g/b.sh" }}`,
		"policies": map[string]any{"x": []any{`{{ configSetFile "g/a.sh" }}`, `{{ configSetFile "g/b.sh" }}`}},
		"bad":      `x {{ configSetFile "g/c.sh" }}`,
	}
	refs := Collect(v)
	assert.Equal(t, []Ref{{"g", "a.sh"}, {"g", "b.sh"}}, refs)
	assert.True(t, Contains(v))
	assert.False(t, Contains(map[string]any{"a": "configSetFile"}))
	assert.Equal(t, "g/a.sh", refs[0].String())
}
