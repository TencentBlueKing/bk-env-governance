package component

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestComponentInstanceStoreRequiresSoftDeleteRestoreCapability(t *testing.T) {
	storeType := reflect.TypeOf((*ComponentInstanceStore)(nil)).Elem()
	method, ok := storeType.MethodByName("RestoreDeleted")

	require.True(t, ok, "ComponentInstanceStore must make soft-delete restoration part of its contract")
	require.Equal(t, 2, method.Type.NumIn())
	require.Equal(t, 1, method.Type.NumOut())
}
