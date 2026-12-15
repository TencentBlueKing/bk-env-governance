package model

import (
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestComponentHookNameJSON(t *testing.T) {
	hook := ComponentHook{HookEvent: HookEventAfterCreate}
	value := reflect.ValueOf(&hook).Elem()
	nameField := value.FieldByName("Name")
	if !nameField.IsValid() {
		t.Error("ComponentHook 缺少 Name 字段")
	} else {
		nameField.SetString("notify-after-create")
	}
	data, err := json.Marshal(hook)
	if err != nil {
		t.Fatalf("序列化 ComponentHook: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, `"name":"notify-after-create"`) {
		t.Fatalf("缺少 name: %s", text)
	}
	if strings.Contains(text, "hookId") {
		t.Fatalf("不应序列化旧 hookId: %s", text)
	}

	var legacy ComponentHook
	if err := json.Unmarshal([]byte(`{"hookId":"legacy","hookEvent":"afterCreate"}`), &legacy); err != nil {
		t.Fatalf("解析旧键负例: %v", err)
	}
	legacyName := reflect.ValueOf(legacy).FieldByName("Name")
	if legacyName.IsValid() && legacyName.String() != "" {
		t.Fatalf("旧 hookId 不得填充 Name，实际 %q", legacyName.String())
	}

	instance := &ComponentInstance{
		HasPendingChanges: true,
		DesiredConfig:     JSON(`{"hooks":[{"name":"desired","hookEvent":"afterCreate"}]}`),
		InputConfig:       JSON(`{"hooks":[{"name":"input","hookEvent":"afterCreate"}]}`),
	}
	hooks := instance.GetDesiredHooks()
	effectiveJSON, err := json.Marshal(hooks)
	if err != nil {
		t.Fatalf("序列化有效草稿 Hook: %v", err)
	}
	if !strings.Contains(string(effectiveJSON), `"name":"desired"`) {
		t.Fatalf("有效草稿 Hook = %s，期望 name=desired", effectiveJSON)
	}

	parsed, err := schema.Parse(&HookExecutionLog{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("解析 GORM schema: %v", err)
	}
	field := parsed.LookUpField("HookName")
	if field == nil || field.DBName != "hook_name" {
		t.Fatalf("HookName GORM 列 = %#v，期望 hook_name", field)
	}
	if parsed.LookUpField("HookID") != nil {
		t.Fatal("HookExecutionLog 不得保留 HookID 字段")
	}
}
