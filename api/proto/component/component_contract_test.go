package component

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

type descriptorField struct {
	number      protoreflect.FieldNumber
	kind        protoreflect.Kind
	cardinality protoreflect.Cardinality
	message     protoreflect.FullName
}

func TestComponentHookGeneratedDescriptorContract(t *testing.T) {
	messages := File_component_component_proto.Messages()
	hook := messages.ByName("ComponentHookSpec")
	if hook == nil {
		t.Fatal("生成 descriptor 缺少 ComponentHookSpec")
	}
	if hook.Fields().Len() != 10 {
		t.Fatalf("ComponentHookSpec 字段数 = %d，期望 10", hook.Fields().Len())
	}
	assertDescriptorFields(t, messages.ByName("ComponentHookSpec"), map[protoreflect.Name]descriptorField{
		"name":            {1, protoreflect.StringKind, protoreflect.Optional, ""},
		"hookEvent":       {2, protoreflect.StringKind, protoreflect.Optional, ""},
		"orderIndex":      {3, protoreflect.Int32Kind, protoreflect.Optional, ""},
		"templateRef":     {4, protoreflect.StringKind, protoreflect.Optional, ""},
		"templateVersion": {5, protoreflect.StringKind, protoreflect.Optional, ""},
		"displayName":     {6, protoreflect.StringKind, protoreflect.Optional, ""},
		"inputConfig":     {7, protoreflect.MessageKind, protoreflect.Optional, "google.protobuf.Struct"},
		"required":        {8, protoreflect.BoolKind, protoreflect.Optional, ""},
		"timeoutSeconds":  {9, protoreflect.Int32Kind, protoreflect.Optional, ""},
		"retryCount":      {10, protoreflect.Int32Kind, protoreflect.Optional, ""},
	})
	if messages.ByName("HookChanges") != nil {
		t.Fatal("HookChanges 已移除，descriptor 不得再包含该 message")
	}
	for message, fields := range map[protoreflect.Name]map[protoreflect.Name]descriptorField{
		"CreateInstanceRequest": {
			"hooks": {10, protoreflect.MessageKind, protoreflect.Repeated, "component.ComponentHookSpec"},
		},
		"UpdateInstanceRequest": {
			"hooks": {8, protoreflect.MessageKind, protoreflect.Repeated, "component.ComponentHookSpec"},
		},
		"CreateSpaceScopedComponentRequest": {
			"hooks": {7, protoreflect.MessageKind, protoreflect.Repeated, "component.ComponentHookSpec"},
		},
		"UpdateSpaceScopedComponentRequest": {
			"hooks": {6, protoreflect.MessageKind, protoreflect.Repeated, "component.ComponentHookSpec"},
		},
		"ComponentInstance": {
			"hooks":     {36, protoreflect.MessageKind, protoreflect.Repeated, "component.ComponentHookSpec"},
			"hookCount": {37, protoreflect.Int32Kind, protoreflect.Optional, ""},
		},
	} {
		assertDescriptorFields(t, messages.ByName(message), fields)
	}
}

func assertDescriptorFields(
	t *testing.T,
	message protoreflect.MessageDescriptor,
	expected map[protoreflect.Name]descriptorField,
) {
	t.Helper()
	if message == nil {
		t.Fatal("生成 descriptor 缺少目标 message")
	}
	for name, want := range expected {
		field := message.Fields().ByName(name)
		if field == nil {
			t.Errorf("%s 缺少字段 %s", message.FullName(), name)
			continue
		}
		if field.JSONName() != string(name) {
			t.Errorf("%s.%s JSONName = %q", message.FullName(), name, field.JSONName())
		}
		if field.Number() != want.number || field.Kind() != want.kind || field.Cardinality() != want.cardinality {
			t.Errorf(
				"%s.%s = tag %d/%s/%s，期望 tag %d/%s/%s",
				message.FullName(), name, field.Number(), field.Kind(), field.Cardinality(),
				want.number, want.kind, want.cardinality,
			)
		}
		if want.message != "" && field.Message().FullName() != want.message {
			t.Errorf("%s.%s message = %s，期望 %s", message.FullName(), name, field.Message().FullName(), want.message)
		}
	}
}
