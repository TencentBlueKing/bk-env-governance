package task

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestTaskOrderingContract(t *testing.T) {
	t.Parallel()

	file := File_task_task_proto
	step := file.Messages().ByName("TaskStepSpec")
	require.NotNil(t, step)
	require.Nil(t, step.Fields().ByName("stepKey"))
	require.Nil(t, step.Fields().ByName("dependsOn"))
	require.True(t, step.ReservedNames().Has("stepKey"))
	require.True(t, step.ReservedNames().Has("dependsOn"))
	require.True(t, step.ReservedRanges().Has(8))
	require.True(t, step.ReservedRanges().Has(9))

	action := step.Fields().ByNumber(10)
	require.NotNil(t, action)
	require.Equal(t, "expectedAction", action.JSONName())
	require.Equal(t, protoreflect.StringKind, action.Kind())
	version := step.Fields().ByNumber(11)
	require.NotNil(t, version)
	require.Equal(t, "expectedSpecVersion", version.JSONName())
	require.Equal(t, protoreflect.Int64Kind, version.Kind())

	request := file.Messages().ByName("CreateTaskRequest")
	require.NotNil(t, request)
	ordering := request.Fields().ByNumber(11)
	require.NotNil(t, ordering)
	require.Equal(t, "ordering", ordering.JSONName())
	require.Equal(t, protoreflect.EnumKind, ordering.Kind())
	require.Equal(t, protoreflect.FullName("task.TaskOrdering"), ordering.Enum().FullName())
	require.Equal(t, protoreflect.Name("TASK_ORDERING_DEPENDENCY"), ordering.Enum().Values().ByNumber(0).Name())
	require.Equal(t, protoreflect.Name("TASK_ORDERING_SEQUENTIAL"), ordering.Enum().Values().ByNumber(1).Name())
	require.Equal(t, TaskOrdering_TASK_ORDERING_DEPENDENCY, (&CreateTaskRequest{}).GetOrdering())
}
