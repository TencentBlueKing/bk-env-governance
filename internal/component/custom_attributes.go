// Package component provides component management service.
package component

import (
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	// maxCustomAttributeCount 是每个实例允许的自定义属性最大条数。
	maxCustomAttributeCount = 20
	// maxCustomAttributeNameRunes 是属性名 TrimSpace 后的最大 rune 数。
	maxCustomAttributeNameRunes = 64
	// maxCustomAttributeValueRunes 是属性值（不去空白）的最大 rune 数。
	maxCustomAttributeValueRunes = 512
)

// CustomAttributesFromProto 将 *structpb.Struct 转换为 model.JSON，并按 CMP-VAL-014 校验：
//   - nil Struct → nil JSON（表示字段缺失，不写入存储）
//   - 空 Struct → JSON `{}`（表示主动清空，与 nil 语义不同）
//   - 校验失败统一返回 ErrCustomAttributesInvalid（可携带 %w 的包装错误）
func CustomAttributesFromProto(s *structpb.Struct) (model.JSON, error) {
	if s == nil {
		return nil, nil
	}

	// 条数校验
	if len(s.Fields) > maxCustomAttributeCount {
		return nil, fmt.Errorf("%w: 属性条数 %d 超过上限 %d",
			ErrCustomAttributesInvalid, len(s.Fields), maxCustomAttributeCount)
	}

	// 按原始属性名排序遍历，换取两处确定性：多条同时非法时错误固定指向排序最靠前的一条；
	// 两个原始名 TrimSpace 后相同时（如 "foo" 与 "  foo  "）固定由排序靠后的一条胜出。
	// 直接遍历 map 会让这两者随 Go 的随机迭代序抖动。
	rawKeys := make([]string, 0, len(s.Fields))
	for rawKey := range s.Fields {
		rawKeys = append(rawKeys, rawKey)
	}
	slices.Sort(rawKeys)

	// 逐条校验并构建落库 map（key 已 TrimSpace）
	result := make(map[string]string, len(s.Fields))
	for _, rawKey := range rawKeys {
		// 值类型：只接受字符串
		sv, ok := s.Fields[rawKey].Kind.(*structpb.Value_StringValue)
		if !ok {
			return nil, fmt.Errorf("%w: 属性 %q 的值必须为文本类型（string），不支持数字、布尔、数组或嵌套对象",
				ErrCustomAttributesInvalid, rawKey)
		}
		strVal := sv.StringValue

		// 属性名：TrimSpace 后非空，且长度 ≤ 64 rune
		trimmedKey := strings.TrimSpace(rawKey)
		if trimmedKey == "" {
			return nil, fmt.Errorf("%w: 属性名不能为空（原始名 %q 去空白后为空）",
				ErrCustomAttributesInvalid, rawKey)
		}
		if utf8.RuneCountInString(trimmedKey) > maxCustomAttributeNameRunes {
			return nil, fmt.Errorf("%w: 属性名 %q 长度超过上限 %d（Unicode 字符数）",
				ErrCustomAttributesInvalid, trimmedKey, maxCustomAttributeNameRunes)
		}

		// 属性值：不去空白，长度 ≤ 512 rune
		if utf8.RuneCountInString(strVal) > maxCustomAttributeValueRunes {
			return nil, fmt.Errorf("%w: 属性 %q 的值长度超过上限 %d（Unicode 字符数）",
				ErrCustomAttributesInvalid, trimmedKey, maxCustomAttributeValueRunes)
		}

		result[trimmedKey] = strVal
	}

	// 将 map 序列化为 JSON；空 map 序列化为 `{}`
	data, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("序列化自定义属性失败: %w", err)
	}
	return model.JSON(data), nil
}

// customAttributesToProto 将 model.JSON 转换为 *structpb.Struct：
//   - nil JSON → nil（表示字段缺失，不填充响应）
//   - 空对象 JSON `{}` → 空 Struct（Fields 为空，不为 nil）
func customAttributesToProto(j model.JSON) *structpb.Struct {
	if j == nil {
		return nil
	}

	var m map[string]string
	if err := json.Unmarshal(j, &m); err != nil {
		// 落库内容不是属性名→文本的映射，只可能来自越过写入校验的外部改动。
		// 此处必须留痕：静默返回 nil 会让详情把「数据异常」显示成「暂无自定义属性」。
		log.Printf("custom_attributes 列内容无法解析为属性映射，已按 0 条返回: %v", err)
		return nil
	}

	fields := make(map[string]*structpb.Value, len(m))
	for k, v := range m {
		fields[k] = structpb.NewStringValue(v)
	}
	return &structpb.Struct{Fields: fields}
}
