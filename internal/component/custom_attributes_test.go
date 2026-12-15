// Package component provides package functionality.
package component

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// buildStruct 从 key→value(string) 的 map 构造 *structpb.Struct，测试辅助函数。
func buildStruct(kv map[string]string) *structpb.Struct {
	fields := make(map[string]*structpb.Value, len(kv))
	for k, v := range kv {
		fields[k] = structpb.NewStringValue(v)
	}
	return &structpb.Struct{Fields: fields}
}

// buildStructWithValue 构造含单个指定类型 Value 的 Struct，用于测试非字符串值。
func buildStructWithValue(key string, val *structpb.Value) *structpb.Struct {
	return &structpb.Struct{Fields: map[string]*structpb.Value{key: val}}
}

// makeNAttr 生成 n 条属性的 *structpb.Struct，key 格式为 "a<i>"，确保每条 key 唯一。
func makeNAttr(n int) *structpb.Struct {
	fields := make(map[string]*structpb.Value, n)
	for i := range n {
		key := "a" + strings.Repeat("x", i%10) + string(rune('a'+i/10))
		fields[key] = structpb.NewStringValue("")
	}
	return &structpb.Struct{Fields: fields}
}

// repeatRune 返回由 r 重复 n 次组成的字符串。
func repeatRune(r rune, n int) string {
	s := make([]rune, n)
	for i := range s {
		s[i] = r
	}
	return string(s)
}

// ─── nil / empty Struct 区分 ───────────────────────────────────────────────

func TestCustomAttributesFromProto_Nil(t *testing.T) {
	j, err := CustomAttributesFromProto(nil)
	if err != nil {
		t.Fatalf("nil Struct 不应报错，got: %v", err)
	}
	if j != nil {
		t.Fatalf("nil Struct 应返回 nil JSON，got: %v", j)
	}
}

func TestCustomAttributesFromProto_EmptyStruct(t *testing.T) {
	j, err := CustomAttributesFromProto(&structpb.Struct{})
	if err != nil {
		t.Fatalf("空 Struct 不应报错，got: %v", err)
	}
	if j == nil {
		t.Fatalf("空 Struct 应返回非 nil JSON（空对象），got nil")
	}
	// 应能解析为 map，且 map 为空
	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		t.Fatalf("解析空 Struct JSON 失败: %v", err)
	}
	if len(m) != 0 {
		t.Fatalf("空 Struct JSON 应为空对象，got: %v", m)
	}
}

// ─── 条数限制 ────────────────────────────────────────────────────────────────

func TestCustomAttributesFromProto_20Items_OK(t *testing.T) {
	s := makeNAttr(20)
	_, err := CustomAttributesFromProto(s)
	if err != nil {
		t.Fatalf("20 条属性应合法，got: %v", err)
	}
}

func TestCustomAttributesFromProto_21Items_Rejected(t *testing.T) {
	s := makeNAttr(21)
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("21 条属性应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "20") {
		t.Errorf("错误消息应包含上限 '20'，got: %s", msg)
	}
}

// ─── 属性名长度（rune 计数）────────────────────────────────────────────────

func TestCustomAttributesFromProto_Name64Runes_OK(t *testing.T) {
	name := repeatRune('a', 64)
	s := buildStruct(map[string]string{name: "val"})
	if _, err := CustomAttributesFromProto(s); err != nil {
		t.Fatalf("64 rune 名称应合法，got: %v", err)
	}
}

func TestCustomAttributesFromProto_Name65Runes_Rejected(t *testing.T) {
	name := repeatRune('a', 65)
	s := buildStruct(map[string]string{name: "val"})
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("65 rune 名称应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "64") {
		t.Errorf("错误消息应包含上限 '64'，got: %s", msg)
	}
}

// ─── 属性值长度（rune 计数，不去空白）────────────────────────────────────

func TestCustomAttributesFromProto_Value512Runes_OK(t *testing.T) {
	val := repeatRune('v', 512)
	s := buildStruct(map[string]string{"key": val})
	if _, err := CustomAttributesFromProto(s); err != nil {
		t.Fatalf("512 rune 值应合法，got: %v", err)
	}
}

func TestCustomAttributesFromProto_Value513Runes_Rejected(t *testing.T) {
	val := repeatRune('v', 513)
	s := buildStruct(map[string]string{"key": val})
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("513 rune 值应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "512") {
		t.Errorf("错误消息应包含上限 '512'，got: %s", msg)
	}
}

// ─── 属性名去空白后为空 ───────────────────────────────────────────────────

func TestCustomAttributesFromProto_WhitespaceOnlyName_Rejected(t *testing.T) {
	s := buildStruct(map[string]string{"   ": "val"})
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("纯空白名称应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	msg := err.Error()
	// 应提示"为空"或"不能为空"
	if !strings.Contains(msg, "为空") && !strings.Contains(msg, "不能为空") {
		t.Errorf("错误消息应包含'为空'或'不能为空'，got: %s", msg)
	}
}

// ─── 属性名去空白后落库 ───────────────────────────────────────────────────

func TestCustomAttributesFromProto_NameTrimmed_PersistedWithoutSpaces(t *testing.T) {
	s := buildStruct(map[string]string{"  维护者  ": "张三"})
	j, err := CustomAttributesFromProto(s)
	if err != nil {
		t.Fatalf("含空白前后缀的名称应被 trim 后合法，got: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		t.Fatalf("解析结果 JSON 失败: %v", err)
	}
	if _, ok := m["  维护者  "]; ok {
		t.Errorf("落库 JSON 中不应含带空格的原始 key")
	}
	if v, ok := m["维护者"]; !ok || v != "张三" {
		t.Errorf("落库 JSON 中应含 key='维护者', value='张三'，got: %v", m)
	}
}

// 两个原始名去空白后同名时落库为一条，且胜出的值必须稳定：
// 按原始属性名排序后靠后的一条胜出（"foo" 排在 "  foo  " 之后）。
func TestCustomAttributesFromProto_TrimmedNamesAreTheSameKey(t *testing.T) {
	for range 50 {
		s := buildStruct(map[string]string{
			"foo":     "unpadded-wins",
			"  foo  ": "padded-loses",
		})
		j, err := CustomAttributesFromProto(s)
		if err != nil {
			t.Fatalf("去空白后视为同一属性名，不应拒绝，got: %v", err)
		}
		var m map[string]string
		if err := json.Unmarshal(j, &m); err != nil {
			t.Fatalf("解析 JSON 失败: %v", err)
		}
		if len(m) != 1 {
			t.Fatalf("去空白后应落库为 1 条，got: %v", m)
		}
		if v, ok := m["foo"]; !ok || v != "unpadded-wins" {
			t.Fatalf("同名归并的胜出值必须稳定，got: %v", m)
		}
	}
}

// 一次提交中多条同时非法时，错误必须稳定指向排序最靠前的一条，
// 否则同一份请求重试两次会拿到不同的错误信息。
func TestCustomAttributesFromProto_MultipleInvalid_ErrorIsDeterministic(t *testing.T) {
	for range 50 {
		s := buildStruct(map[string]string{
			"a-name": strings.Repeat("v", maxCustomAttributeValueRunes+1),
			"z-name": strings.Repeat("v", maxCustomAttributeValueRunes+1),
		})
		_, err := CustomAttributesFromProto(s)
		if err == nil {
			t.Fatal("两条值均超长，应被拒绝")
		}
		if !strings.Contains(err.Error(), `"a-name"`) {
			t.Fatalf("错误应稳定指向排序最靠前的 a-name，got: %v", err)
		}
	}
}

// ─── 值为空字符串合法且不去空白 ──────────────────────────────────────────

func TestCustomAttributesFromProto_EmptyStringValue_OK(t *testing.T) {
	s := buildStruct(map[string]string{"key": ""})
	j, err := CustomAttributesFromProto(s)
	if err != nil {
		t.Fatalf("空字符串值应合法，got: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		t.Fatalf("解析 JSON 失败: %v", err)
	}
	if v := m["key"]; v != "" {
		t.Errorf("空字符串值应原样保存为空串，got: %q", v)
	}
}

func TestCustomAttributesFromProto_SpacesOnlyValue_NotTrimmed(t *testing.T) {
	s := buildStruct(map[string]string{"key": "  "})
	j, err := CustomAttributesFromProto(s)
	if err != nil {
		t.Fatalf("纯空白值应合法（值不去空白），got: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		t.Fatalf("解析 JSON 失败: %v", err)
	}
	if v := m["key"]; v != "  " {
		t.Errorf("纯空白值应原样保存（不 trim），got: %q", v)
	}
}

// ─── 非字符串值拒绝 ───────────────────────────────────────────────────────

func TestCustomAttributesFromProto_NumberValue_Rejected(t *testing.T) {
	s := buildStructWithValue("key", structpb.NewNumberValue(42))
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("数字值应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	if !strings.Contains(err.Error(), "文本") {
		t.Errorf("错误消息应包含'文本'，got: %s", err.Error())
	}
}

func TestCustomAttributesFromProto_BoolValue_Rejected(t *testing.T) {
	s := buildStructWithValue("key", structpb.NewBoolValue(true))
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("布尔值应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	if !strings.Contains(err.Error(), "文本") {
		t.Errorf("错误消息应包含'文本'，got: %s", err.Error())
	}
}

func TestCustomAttributesFromProto_ArrayValue_Rejected(t *testing.T) {
	listVal, _ := structpb.NewList([]any{"a", "b"})
	s := buildStructWithValue("key", structpb.NewListValue(listVal))
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("数组值应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	if !strings.Contains(err.Error(), "文本") {
		t.Errorf("错误消息应包含'文本'，got: %s", err.Error())
	}
}

func TestCustomAttributesFromProto_NestedObjectValue_Rejected(t *testing.T) {
	nested, _ := structpb.NewStruct(map[string]any{"x": 1})
	s := buildStructWithValue("key", structpb.NewStructValue(nested))
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("嵌套对象值应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
	if !strings.Contains(err.Error(), "文本") {
		t.Errorf("错误消息应包含'文本'，got: %s", err.Error())
	}
}

// ─── 中文属性名按 rune 计数 ───────────────────────────────────────────────

func TestCustomAttributesFromProto_ChineseName22Runes_OK(t *testing.T) {
	// 22 个汉字 = 66 字节，但 rune 数 = 22，应通过
	name := repeatRune('中', 22)
	if utf8.RuneCountInString(name) != 22 {
		t.Fatalf("测试前提：'中'×22 应为 22 rune")
	}
	s := buildStruct(map[string]string{name: "val"})
	if _, err := CustomAttributesFromProto(s); err != nil {
		t.Fatalf("22 个汉字名称（22 rune）应合法，got: %v", err)
	}
}

func TestCustomAttributesFromProto_ChineseName65Runes_Rejected(t *testing.T) {
	name := repeatRune('中', 65)
	s := buildStruct(map[string]string{name: "val"})
	_, err := CustomAttributesFromProto(s)
	if !errors.Is(err, ErrCustomAttributesInvalid) {
		t.Fatalf("65 个汉字名称（65 rune）应返回 ErrCustomAttributesInvalid，got: %v", err)
	}
}

// ─── customAttributesToProto 转换测试 ─────────────────────────────────────

func TestCustomAttributesToProto_NilJSON(t *testing.T) {
	s := customAttributesToProto(nil)
	if s != nil {
		t.Fatalf("nil JSON 应返回 nil Struct，got: %v", s)
	}
}

func TestCustomAttributesToProto_EmptyObject(t *testing.T) {
	// 空对象 JSON → 空 Struct（非 nil）
	j := model.JSON([]byte("{}"))
	s := customAttributesToProto(j)
	if s == nil {
		t.Fatalf("空对象 JSON 应返回非 nil Struct")
		return
	}
	if len(s.Fields) != 0 {
		t.Fatalf("空对象 JSON 应返回 Fields 为空的 Struct，got: %v", s.Fields)
	}
}

func TestCustomAttributesToProto_RoundTrip(t *testing.T) {
	// 空 Struct → 空 JSON → 空 Struct（不得变成 nil）
	j, err := CustomAttributesFromProto(&structpb.Struct{})
	if err != nil || j == nil {
		t.Fatalf("空 Struct 转换失败: err=%v, j=%v", err, j)
	}
	s := customAttributesToProto(j)
	if s == nil {
		t.Fatalf("空对象 JSON 回转应为非 nil Struct")
		return
	}
	if len(s.Fields) != 0 {
		t.Fatalf("空对象往返后 Fields 应仍为空，got: %v", s.Fields)
	}
}

func TestCustomAttributesToProto_WithData(t *testing.T) {
	input := buildStruct(map[string]string{"env": "prod", "owner": "alice"})
	j, err := CustomAttributesFromProto(input)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	out := customAttributesToProto(j)
	if out == nil {
		t.Fatalf("含数据的 JSON 应返回非 nil Struct")
	}
	for _, k := range []string{"env", "owner"} {
		v, ok := out.Fields[k]
		if !ok {
			t.Errorf("Struct 应含 key=%s", k)
			continue
		}
		if _, ok := v.Kind.(*structpb.Value_StringValue); !ok {
			t.Errorf("key=%s 的值应为字符串类型", k)
		}
	}
}
