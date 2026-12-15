package environment

import (
	"testing"

	"github.com/stretchr/testify/require"
	annotations "google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestDestroyEnvironmentContract(t *testing.T) {
	t.Parallel()
	service := File_environment_environment_proto.Services().ByName("EnvironmentService")
	require.NotNil(t, service)
	destroy := service.Methods().ByName("DestroyEnvironment")
	require.NotNil(t, destroy)

	rule := proto.GetExtension(destroy.Options(), annotations.E_Http).(*annotations.HttpRule)
	require.Equal(t, "/api/v1/spaces/{spaceId}/environments/{environmentId}/destroy", rule.GetPost())
	require.Equal(t, "*", rule.GetBody())

	request := destroy.Input()
	require.Equal(t, protoreflect.FieldNumber(1), request.Fields().ByName("spaceId").Number())
	require.Equal(t, protoreflect.FieldNumber(2), request.Fields().ByName("environmentId").Number())
	require.Equal(t, protoreflect.FieldNumber(3), request.Fields().ByName("force").Number())
	require.Equal(t, protoreflect.FieldNumber(4), request.Fields().ByName("keepData").Number())
	require.Equal(t, protoreflect.FieldNumber(5), request.Fields().ByName("dryRun").Number())

	response := destroy.Output()
	require.Equal(t, protoreflect.FieldNumber(1), response.Fields().ByName("taskId").Number())
	require.Equal(t, protoreflect.FieldNumber(2), response.Fields().ByName("deleted").Number())
	require.Equal(t, protoreflect.FieldNumber(3), response.Fields().ByName("dryRun").Number())
	require.Equal(t, protoreflect.FieldNumber(4), response.Fields().ByName("environmentId").Number())
	require.Equal(t, protoreflect.FieldNumber(5), response.Fields().ByName("environmentName").Number())
	require.Equal(t, protoreflect.FieldNumber(6), response.Fields().ByName("componentNames").Number())
	require.Equal(t, protoreflect.FieldNumber(7), response.Fields().ByName("componentCount").Number())
}
