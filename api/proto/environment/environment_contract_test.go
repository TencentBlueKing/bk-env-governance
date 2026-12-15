package environment

import (
	"testing"

	"github.com/stretchr/testify/require"
	annotations "google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestApplyEnvironmentContractAndImportRemoval(t *testing.T) {
	t.Parallel()
	service := File_environment_environment_proto.Services().ByName("EnvironmentService")
	require.NotNil(t, service)
	apply := service.Methods().ByName("ApplyEnvironment")
	require.NotNil(t, apply)
	require.Nil(t, service.Methods().ByName("ImportEnvironment"))

	request := apply.Input()
	require.Equal(t, protoreflect.FieldNumber(1), request.Fields().ByName("spaceId").Number())
	require.Equal(t, protoreflect.FieldNumber(2), request.Fields().ByName("yamlContent").Number())
	require.Equal(t, protoreflect.FieldNumber(3), request.Fields().ByName("dryRun").Number())
	require.Equal(t, protoreflect.FieldNumber(4), request.Fields().ByName("deploy").Number())

	rule := proto.GetExtension(apply.Options(), annotations.E_Http).(*annotations.HttpRule)
	require.Equal(t, "/api/v1/spaces/{spaceId}/environments/apply", rule.GetPost())
	require.Equal(t, "*", rule.GetBody())
	require.Empty(t, rule.GetAdditionalBindings())

	diffItem := File_environment_environment_proto.Messages().ByName("ApplyEnvironmentDiffItem")
	require.NotNil(t, diffItem)
	require.Nil(t, diffItem.Fields().ByName("oldValue"))
	require.Nil(t, diffItem.Fields().ByName("newValue"))
}

func TestOrderedDeployContract(t *testing.T) {
	t.Parallel()

	file := File_environment_environment_proto
	service := file.Services().ByName("EnvironmentService")
	require.Nil(t, service.Methods().ByName("ExecuteEnvironmentWorkflow"))
	require.Nil(t, file.Messages().ByName("ExecuteEnvironmentWorkflowRequest"))
	require.Nil(t, file.Messages().ByName("EnvironmentWorkflowStep"))
	require.Nil(t, file.Messages().ByName("ExecuteEnvironmentWorkflowResponse"))

	deploy := service.Methods().ByName("DeployEnvironment")
	require.NotNil(t, deploy)
	rule := proto.GetExtension(deploy.Options(), annotations.E_Http).(*annotations.HttpRule)
	require.Equal(t, "/api/v1/spaces/{spaceId}/environments/{environmentId}/deploy", rule.GetPost())
	require.Equal(t, "*", rule.GetBody())
	require.Nil(t, deploy.Input().Fields().ByName("requestId"))

	fields := []struct {
		message     protoreflect.Name
		name        protoreflect.Name
		number      protoreflect.FieldNumber
		kind        protoreflect.Kind
		cardinality protoreflect.Cardinality
		messageType protoreflect.FullName
	}{
		{"DeployEnvironmentRequest", "orderedSteps", 8, protoreflect.MessageKind, protoreflect.Repeated, "environment.OrderedDeployStep"},
		{"OrderedDeployStep", "componentId", 1, protoreflect.StringKind, protoreflect.Optional, ""},
		{"OrderedDeployStep", "operation", 2, protoreflect.StringKind, protoreflect.Optional, ""},
		{"OrderedDeployStep", "actionParams", 3, protoreflect.MessageKind, protoreflect.Optional, "google.protobuf.Struct"},
		{"OrderedDeployStep", "deploy", 4, protoreflect.MessageKind, protoreflect.Optional, "environment.OrderedDeployOptions"},
		{"OrderedDeployStep", "timeoutSeconds", 5, protoreflect.Int32Kind, protoreflect.Optional, ""},
		{"OrderedDeployOptions", "expectedAction", 1, protoreflect.StringKind, protoreflect.Optional, ""},
		{"OrderedDeployOptions", "expectedSpecVersion", 2, protoreflect.Int64Kind, protoreflect.Optional, ""},
	}
	for _, want := range fields {
		t.Run(string(want.message)+"."+string(want.name), func(t *testing.T) {
			msg := file.Messages().ByName(want.message)
			require.NotNil(t, msg)
			field := msg.Fields().ByName(want.name)
			require.NotNil(t, field)
			require.Equal(t, want.number, field.Number())
			require.Equal(t, want.kind, field.Kind())
			require.Equal(t, want.cardinality, field.Cardinality())
			require.Equal(t, string(want.name), field.JSONName())
			if want.messageType != "" {
				require.Equal(t, want.messageType, field.Message().FullName())
			}
		})
	}
}

func TestEnvironmentHookWireContract(t *testing.T) {
	generated := File_environment_environment_proto.Messages().ByName("ComponentHookSpec")
	if generated == nil {
		t.Fatal("真实生成 descriptor 缺少 ComponentHookSpec")
	}
	expected := []struct {
		name   protoreflect.Name
		number protoreflect.FieldNumber
		kind   protoreflect.Kind
	}{
		{"name", 1, protoreflect.StringKind},
		{"hookEvent", 2, protoreflect.StringKind},
		{"orderIndex", 3, protoreflect.Int32Kind},
		{"templateRef", 4, protoreflect.StringKind},
		{"templateVersion", 5, protoreflect.StringKind},
		{"displayName", 6, protoreflect.StringKind},
		{"inputConfig", 7, protoreflect.MessageKind},
		{"required", 8, protoreflect.BoolKind},
		{"timeoutSeconds", 9, protoreflect.Int32Kind},
		{"retryCount", 10, protoreflect.Int32Kind},
	}
	if generated.Fields().Len() != len(expected) {
		t.Fatalf("ComponentHookSpec 字段数 = %d，期望 %d", generated.Fields().Len(), len(expected))
	}
	for _, want := range expected {
		field := generated.Fields().ByName(want.name)
		if field == nil {
			t.Errorf("真实生成 descriptor 缺少字段 %s", want.name)
			continue
		}
		if field.Number() != want.number || field.Kind() != want.kind || field.JSONName() != string(want.name) {
			t.Errorf(
				"ComponentHookSpec.%s = tag %d/%s/json=%q，期望 tag %d/%s/json=%q",
				want.name, field.Number(), field.Kind(), field.JSONName(),
				want.number, want.kind, want.name,
			)
		}
	}

	oldFileDescriptor, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Syntax:  proto.String("proto3"),
		Name:    proto.String("legacy_hook_wire_contract.proto"),
		Package: proto.String("wirecontract"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("ComponentHookSpec"),
			Field: []*descriptorpb.FieldDescriptorProto{{
				Name:     proto.String("hook_id"),
				JsonName: proto.String("hookId"),
				Number:   proto.Int32(1),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			}},
		}},
	}, nil)
	if err != nil {
		t.Fatalf("构造旧 schema descriptor: %v", err)
	}
	oldDescriptor := oldFileDescriptor.Messages().ByName("ComponentHookSpec")
	oldMessage := dynamicpb.NewMessage(oldDescriptor)
	oldMessage.Set(oldDescriptor.Fields().ByName("hook_id"), protoreflect.ValueOfString("legacy-hook"))
	oldPayload, err := proto.Marshal(oldMessage)
	if err != nil {
		t.Fatalf("按旧动态 descriptor 编码 payload: %v", err)
	}

	newMessage := dynamicpb.NewMessage(generated)
	if err := proto.Unmarshal(oldPayload, newMessage); err != nil {
		t.Fatalf("按新 schema 解码旧 tag 1 payload: %v", err)
	}
	nameField := generated.Fields().ByName("name")
	if got := newMessage.Get(nameField).String(); got != "legacy-hook" {
		t.Fatalf("旧 tag 1 解码后的 name = %q，期望 legacy-hook", got)
	}
}
