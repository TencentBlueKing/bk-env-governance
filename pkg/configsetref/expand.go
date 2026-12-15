package configsetref

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// skippedKeys 不展开引用的顶层保留字段：策略与生命周期钩子配置。
var skippedKeys = map[string]struct{}{"policies": {}, "hooks": {}}

// Source 按空间读取配置集版本；version<=0 取最新版本，配置集或版本不存在时返回 nil 版本。
type Source interface {
	GetVersion(ctx context.Context, spaceID, name string, version int) (*model.ConfigSet, *model.ConfigSetVersion, error)
}

// Error 是用户配置导致的引用错误（语法、配置集或文件不存在、超限），调用方应映射为参数错误；
// 其他错误（如读取配置集失败）为内部错误。
type Error struct {
	msg string
}

func (e *Error) Error() string { return e.msg }

func newError(format string, args ...any) error {
	return &Error{msg: fmt.Sprintf(format, args...)}
}

// IsError 判断是否为用户配置导致的引用错误。
func IsError(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// Validate 保存时校验引用语法：inputConfig 字符串值中的引用须独占字段且路径合法；
// policies 与 hooks 不展开引用，在其中使用 configSetFile 直接拒绝。不访问配置集。
func Validate(config map[string]any) error {
	for key := range skippedKeys {
		if v, ok := config[key]; ok && Contains(v) {
			return newError("%s 中不支持 %s 引用，仅组件输入配置的字符串字段可引用配置集文件", key, FuncName)
		}
	}
	_, err := transform(config, "", func(_ string, _ Ref) (string, error) { return "", nil })
	return err
}

// HasRefs 判断组件输入配置（不含 policies / hooks）是否含有 configSetFile 调用。
func HasRefs(config map[string]any) bool {
	for k, v := range config {
		if _, skip := skippedKeys[k]; skip {
			continue
		}
		if Contains(v) {
			return true
		}
	}
	return false
}

// Expander 在一次展开中为同一配置集只读取一个版本：记录了固定版本（pins）的配置集取该版本，
// 其余取首次读取时的最新版本。非并发安全。
type Expander struct {
	src     Source
	spaceID string
	pins    map[string]int
	loaded  map[string]*model.ConfigSetVersion
	// cache 在多个展开器间共享已读取的版本，键为 "<配置集名>@<版本号>"，版本号 0 表示最新版本
	cache map[string]*model.ConfigSetVersion
}

// NewExpander 创建展开器。pins 为组件已记录的 configset_refs（删除时传入），创建与更新传 nil 取最新版本。
func NewExpander(src Source, spaceID string, pins model.ConfigSetRefs) *Expander {
	return newExpander(src, spaceID, pins, map[string]*model.ConfigSetVersion{})
}

func newExpander(
	src Source, spaceID string, pins model.ConfigSetRefs, cache map[string]*model.ConfigSetVersion,
) *Expander {
	p := make(map[string]int, len(pins))
	for _, ref := range pins {
		if ref.Version > 0 {
			p[ref.ConfigSet] = ref.Version
		}
	}
	return &Expander{src: src, spaceID: spaceID, pins: p, loaded: map[string]*model.ConfigSetVersion{}, cache: cache}
}

// ExpandConfig 把输入配置中的引用替换为文件正文，返回新配置（不修改入参）与本次使用的文件版本。
// 不含引用时原样返回入参且不访问配置集。
func (e *Expander) ExpandConfig(
	ctx context.Context, config map[string]any,
) (map[string]any, model.ConfigSetRefs, error) {
	if config == nil || !HasRefs(config) {
		return config, nil, nil
	}
	if e == nil || e.src == nil {
		return nil, nil, errors.New("配置集存储未注入，无法展开 configSetFile 引用")
	}
	used := map[Ref]model.ConfigSetFileRef{}
	out, err := transform(config, "", func(_ string, ref Ref) (string, error) {
		version, err := e.load(ctx, ref.ConfigSet)
		if err != nil {
			return "", err
		}
		file, ok := version.Files.Find(ref.File)
		if !ok {
			return "", newError("配置集 %s（v%d）中不存在文件 %s", ref.ConfigSet, version.Version, ref.File)
		}
		sum := file.SHA256
		if sum == "" {
			sum = Digest(file.Content)
		}
		used[ref] = model.ConfigSetFileRef{ConfigSet: ref.ConfigSet, Version: version.Version, File: ref.File, SHA256: sum}
		return file.Content, nil
	})
	if err != nil {
		return nil, nil, err
	}
	expanded, _ := out.(map[string]any)
	if raw, err := json.Marshal(expanded); err == nil && len(raw) > MaxExpandedBytes {
		return nil, nil, newError("展开配置集引用后组件配置大小 %d 字节，超过上限 %d 字节", len(raw), MaxExpandedBytes)
	}
	return expanded, sortedRefs(used), nil
}

// ExpandJSON 展开 JSON 配置列；不含引用时原样返回。
func (e *Expander) ExpandJSON(ctx context.Context, raw model.JSON) (model.JSON, model.ConfigSetRefs, error) {
	if len(raw) == 0 {
		return raw, nil, nil
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, nil, fmt.Errorf("解析组件配置失败: %w", err)
	}
	if !HasRefs(config) {
		return raw, nil, nil
	}
	expanded, refs, err := e.ExpandConfig(ctx, config)
	if err != nil {
		return nil, nil, err
	}
	out, err := json.Marshal(expanded)
	if err != nil {
		return nil, nil, err
	}
	return out, refs, nil
}

func (e *Expander) load(ctx context.Context, configset string) (*model.ConfigSetVersion, error) {
	if v, ok := e.loaded[configset]; ok {
		return v, nil
	}
	pinned := e.pins[configset]
	key := configset + "@" + strconv.Itoa(pinned)
	if v, ok := e.cache[key]; ok {
		e.loaded[configset] = v
		return v, nil
	}
	b, v, err := e.src.GetVersion(ctx, e.spaceID, configset, pinned)
	if err != nil {
		return nil, fmt.Errorf("读取配置集 %s 失败: %w", configset, err)
	}
	if b == nil {
		return nil, newError("当前空间不存在配置集 %s", configset)
	}
	if v == nil {
		return nil, newError("配置集 %s 不存在版本 v%d", configset, pinned)
	}
	e.loaded[configset] = v
	e.cache[key] = v
	return v, nil
}

// transform 递归复制值，对引用字段调用 replace；顶层 policies / hooks 原样保留，map 的键不展开。
func transform(v any, path string, replace func(path string, ref Ref) (string, error)) (any, error) {
	switch t := v.(type) {
	case string:
		ref, ok, err := Parse(t)
		if err != nil {
			return nil, newError("字段 %s: %v", displayPath(path), err)
		}
		if !ok {
			return t, nil
		}
		return replace(path, ref)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			if _, skip := skippedKeys[k]; skip && path == "" {
				out[k] = item
				continue
			}
			child := k
			if path != "" {
				child = path + "." + k
			}
			r, err := transform(item, child, replace)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			r, err := transform(item, path+"["+strconv.Itoa(i)+"]", replace)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	default:
		return v, nil
	}
}

func displayPath(path string) string {
	if path == "" {
		return "<root>"
	}
	return path
}

func sortedRefs(used map[Ref]model.ConfigSetFileRef) model.ConfigSetRefs {
	keys := make([]Ref, 0, len(used))
	for k := range used {
		keys = append(keys, k)
	}
	sortRefs(keys)
	out := make(model.ConfigSetRefs, 0, len(keys))
	for _, k := range keys {
		out = append(out, used[k])
	}
	return out
}

// RefChange 组件已记录的文件版本与本次将使用的版本之间的正文变化。
type RefChange struct {
	ConfigSet   string
	File        string
	FromVersion int
	ToVersion   int
}

// String 形如 kingswar-game/start.sh：v3 → v5。
func (c RefChange) String() string {
	return fmt.Sprintf("%s/%s：v%d → v%d", c.ConfigSet, c.File, c.FromVersion, c.ToVersion)
}

// CompareRefs 对比已记录的 configset_refs 与本次展开得到的文件版本，列出两者都引用且正文摘要不同的文件。
func CompareRefs(recorded, next model.ConfigSetRefs) []RefChange {
	prev := make(map[Ref]model.ConfigSetFileRef, len(recorded))
	for _, r := range recorded {
		prev[Ref{ConfigSet: r.ConfigSet, File: r.File}] = r
	}
	var changes []RefChange
	for _, n := range next {
		old, ok := prev[Ref{ConfigSet: n.ConfigSet, File: n.File}]
		if !ok || old.SHA256 == n.SHA256 {
			continue
		}
		changes = append(changes, RefChange{
			ConfigSet: n.ConfigSet, File: n.File, FromVersion: old.Version, ToVersion: n.Version,
		})
	}
	return changes
}
