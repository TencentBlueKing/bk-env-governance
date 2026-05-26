// Package variable provides package functionality.
package variable

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// newTestResolver creates a Resolver with mock store and encryption.
func newTestResolver() (*Resolver, *MockVariableStore) {
	mockStore := new(MockVariableStore)
	encryption := crypto.NewSimpleEncryption()
	resolver := NewResolver(mockStore, encryption)
	return resolver, mockStore
}

func TestResolver_SpaceLevelOverriddenByEnvironment(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "LOG_LEVEL", Value: "info", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1

	envVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeEnvironment, ScopeID: "env-1",
			Key: "LOG_LEVEL", Value: "debug", Type: model.VariableTypePlain,
		},
	}
	envVars[0].ID = 2

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)
	mockStore.On("ListEnvironmentVariables", ctx, "1", "env-1").Return(envVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "env-1", "", nil, true)

	require.NoError(t, err)
	assert.Len(t, result, 1)
	assert.Equal(t, "debug", result["LOG_LEVEL"].Value)
	assert.Equal(t, model.ScopeTypeEnvironment, result["LOG_LEVEL"].SourceScope)
	assert.Equal(t, "env-1", result["LOG_LEVEL"].SourceScopeID)
	assert.True(t, result["LOG_LEVEL"].IsOverridden)
	mockStore.AssertExpectations(t)
}

func TestResolver_EnvironmentLevelOverriddenByComponent(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "HOST", Value: "space-host", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1

	envVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeEnvironment, ScopeID: "env-1",
			Key: "HOST", Value: "env-host", Type: model.VariableTypePlain,
		},
	}
	envVars[0].ID = 2

	compVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeComponent, ScopeID: "comp-1",
			Key: "HOST", Value: "comp-host", Type: model.VariableTypePlain,
		},
	}
	compVars[0].ID = 3

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)
	mockStore.On("ListEnvironmentVariables", ctx, "1", "env-1").Return(envVars, nil)
	mockStore.On("ListComponentVariables", ctx, "1", "comp-1").Return(compVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "env-1", "comp-1", nil, true)

	require.NoError(t, err)
	assert.Equal(t, "comp-host", result["HOST"].Value)
	assert.Equal(t, model.ScopeTypeComponent, result["HOST"].SourceScope)
	assert.Equal(t, "comp-1", result["HOST"].SourceScopeID)
	assert.True(t, result["HOST"].IsOverridden)
	mockStore.AssertExpectations(t)
}

func TestResolver_SameNameVariablePriority(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	// Same key at all three levels - component wins
	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "KEY", Value: "space", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1

	envVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeEnvironment, ScopeID: "env-1",
			Key: "KEY", Value: "env", Type: model.VariableTypePlain,
		},
	}
	envVars[0].ID = 2

	compVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeComponent, ScopeID: "comp-1",
			Key: "KEY", Value: "component", Type: model.VariableTypePlain,
		},
	}
	compVars[0].ID = 3

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)
	mockStore.On("ListEnvironmentVariables", ctx, "1", "env-1").Return(envVars, nil)
	mockStore.On("ListComponentVariables", ctx, "1", "comp-1").Return(compVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "env-1", "comp-1", nil, true)

	require.NoError(t, err)
	assert.Equal(t, "component", result["KEY"].Value)
	mockStore.AssertExpectations(t)
}

func TestResolver_InheritanceChain_SpaceToEnvironmentToComponent(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	// Space: A, B. Env: B override, C new. Component: A override, D new.
	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "A", Value: "a-space", Type: model.VariableTypePlain},
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "B", Value: "b-space", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1
	spaceVars[1].ID = 2

	envVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeEnvironment, ScopeID: "env-1",
			Key: "B", Value: "b-env", Type: model.VariableTypePlain,
		},
		{
			SpaceID: "1", Scope: model.ScopeTypeEnvironment, ScopeID: "env-1",
			Key: "C", Value: "c-env", Type: model.VariableTypePlain,
		},
	}
	envVars[0].ID = 3
	envVars[1].ID = 4

	compVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeComponent, ScopeID: "comp-1",
			Key: "A", Value: "a-comp", Type: model.VariableTypePlain,
		},
		{
			SpaceID: "1", Scope: model.ScopeTypeComponent, ScopeID: "comp-1",
			Key: "D", Value: "d-comp", Type: model.VariableTypePlain,
		},
	}
	compVars[0].ID = 5
	compVars[1].ID = 6

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)
	mockStore.On("ListEnvironmentVariables", ctx, "1", "env-1").Return(envVars, nil)
	mockStore.On("ListComponentVariables", ctx, "1", "comp-1").Return(compVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "env-1", "comp-1", nil, true)

	require.NoError(t, err)
	assert.Equal(t, "a-comp", result["A"].Value)
	assert.Equal(t, "b-env", result["B"].Value)
	assert.Equal(t, "c-env", result["C"].Value)
	assert.Equal(t, "d-comp", result["D"].Value)
	mockStore.AssertExpectations(t)
}

func TestResolver_NoParentVariables_SpaceOnly(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "ONLY_SPACE", Value: "space-val", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)
	// No env, no component - only ListSpaceVariables called

	result, err := resolver.ResolveVariables(ctx, "1", "", "", nil, true)

	require.NoError(t, err)
	assert.Len(t, result, 1)
	assert.Equal(t, "space-val", result["ONLY_SPACE"].Value)
	assert.Equal(t, model.ScopeTypeSpace, result["ONLY_SPACE"].SourceScope)
	assert.False(t, result["ONLY_SPACE"].IsOverridden)
	mockStore.AssertExpectations(t)
}

func TestResolver_NoParentVariables_EmptySpace(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	mockStore.On("ListSpaceVariables", ctx, "1").Return([]*model.Variable{}, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "", "", nil, true)

	require.NoError(t, err)
	assert.Empty(t, result)
	mockStore.AssertExpectations(t)
}

func TestResolver_SecretVariablePriority(t *testing.T) {
	t.Parallel()

	encryption := crypto.NewSimpleEncryption()
	encryptedVal, keyID, _ := encryption.Encrypt("secret-from-component")

	mockStore := new(MockVariableStore)
	resolver := NewResolver(mockStore, encryption)
	ctx := context.Background()

	// Space has plain, env has secret, component has secret - component wins
	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "API_KEY", Value: "plain-space", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1

	envEncrypted, envKeyID, _ := encryption.Encrypt("secret-from-env")
	envVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeEnvironment, ScopeID: "env-1",
			Key: "API_KEY", Value: envEncrypted, Type: model.VariableTypeSecret,
			IsEncrypted: true, EncryptionKeyID: envKeyID,
		},
	}
	envVars[0].ID = 2

	compVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeComponent, ScopeID: "comp-1",
			Key: "API_KEY", Value: encryptedVal, Type: model.VariableTypeSecret,
			IsEncrypted: true, EncryptionKeyID: keyID,
		},
	}
	compVars[0].ID = 3

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)
	mockStore.On("ListEnvironmentVariables", ctx, "1", "env-1").Return(envVars, nil)
	mockStore.On("ListComponentVariables", ctx, "1", "comp-1").Return(compVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "env-1", "comp-1", nil, true)

	require.NoError(t, err)
	assert.Equal(t, "secret-from-component", result["API_KEY"].Value)
	assert.True(t, result["API_KEY"].IsEncrypted)
	assert.Equal(t, model.ScopeTypeComponent, result["API_KEY"].SourceScope)
	mockStore.AssertExpectations(t)
}

func TestResolver_SecretVariable_MaskedWhenIncludeSecretsFalse(t *testing.T) {
	t.Parallel()

	encryption := crypto.NewSimpleEncryption()
	encryptedVal, keyID, _ := encryption.Encrypt("my-secret")

	mockStore := new(MockVariableStore)
	resolver := NewResolver(mockStore, encryption)
	ctx := context.Background()

	spaceVars := []*model.Variable{
		{
			SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "SECRET",
			Value: encryptedVal, Type: model.VariableTypeSecret,
			IsEncrypted: true, EncryptionKeyID: keyID,
		},
	}
	spaceVars[0].ID = 1

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "", "", nil, false)

	require.NoError(t, err)
	assert.Equal(t, crypto.MaskSecret("my-secret"), result["SECRET"].Value)
	assert.True(t, result["SECRET"].IsEncrypted)
	mockStore.AssertExpectations(t)
}

func TestResolver_KeysFilter(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "A", Value: "a", Type: model.VariableTypePlain},
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "B", Value: "b", Type: model.VariableTypePlain},
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "C", Value: "c", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1
	spaceVars[1].ID = 2
	spaceVars[2].ID = 3

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)

	result, err := resolver.ResolveVariables(ctx, "1", "", "", []string{"A", "C"}, true)

	require.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Contains(t, result, "A")
	assert.Contains(t, result, "C")
	assert.NotContains(t, result, "B")
	mockStore.AssertExpectations(t)
}

func TestResolver_ResolveToMap(t *testing.T) {
	t.Parallel()

	resolver, mockStore := newTestResolver()
	ctx := context.Background()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: model.ScopeTypeSpace, Key: "X", Value: "x", Type: model.VariableTypePlain},
	}
	spaceVars[0].ID = 1

	mockStore.On("ListSpaceVariables", ctx, "1").Return(spaceVars, nil)

	m, err := resolver.ResolveToMap(ctx, "1", "", "", true)

	require.NoError(t, err)
	assert.Equal(t, "x", m["X"])
	mockStore.AssertExpectations(t)
}
