// Package variable provides package functionality.
package variable

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/variable"
)

// ResolvedVar represents a resolved variable with source information.
type ResolvedVar struct {
	Key           string
	Value         string
	Type          string
	SourceScope   string
	SourceScopeID string
	IsOverridden  bool
	IsEncrypted   bool
}

// Resolver handles variable inheritance and resolution.
type Resolver struct {
	store      variable.VariableStore
	encryption crypto.EncryptionService
}

// NewResolver creates a new variable resolver.
func NewResolver(store variable.VariableStore, encryption crypto.EncryptionService) *Resolver {
	return &Resolver{
		store:      store,
		encryption: encryption,
	}
}

// ResolveVariables resolves variables with inheritance.
// Priority: component > environment > space
// Lower scope variables override higher scope variables with the same key.
func (r *Resolver) ResolveVariables(
	ctx context.Context,
	spaceID string,
	environmentID string,
	componentID string,
	keys []string,
	includeSecrets bool,
) (map[string]*ResolvedVar, error) {
	result := make(map[string]*ResolvedVar)
	overrideInfo := make(map[string]bool) // tracks if a key has been overridden

	// Step 1: Get space-level variables (lowest priority)
	spaceVars, err := r.store.ListSpaceVariables(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	for _, v := range spaceVars {
		if len(keys) > 0 && !containsKey(keys, v.Key) {
			continue
		}
		value, err := r.getValue(v, includeSecrets)
		if err != nil {
			return nil, err
		}
		result[v.Key] = &ResolvedVar{
			Key:           v.Key,
			Value:         value,
			Type:          v.Type,
			SourceScope:   model.ScopeTypeSpace,
			SourceScopeID: "",
			IsOverridden:  false,
			IsEncrypted:   v.IsEncrypted,
		}
	}

	// Step 2: Get environment-level variables (if environment specified)
	if environmentID != "" {
		envVars, err := r.store.ListEnvironmentVariables(ctx, spaceID, environmentID)
		if err != nil {
			return nil, err
		}
		for _, v := range envVars {
			if len(keys) > 0 && !containsKey(keys, v.Key) {
				continue
			}
			value, err := r.getValue(v, includeSecrets)
			if err != nil {
				return nil, err
			}
			// Mark previous value as overridden if exists
			if _, exists := result[v.Key]; exists {
				overrideInfo[v.Key] = true
			}
			result[v.Key] = &ResolvedVar{
				Key:           v.Key,
				Value:         value,
				Type:          v.Type,
				SourceScope:   model.ScopeTypeEnvironment,
				SourceScopeID: environmentID,
				IsOverridden:  overrideInfo[v.Key],
				IsEncrypted:   v.IsEncrypted,
			}
		}
	}

	// Step 3: Get component-level variables (if component specified, highest priority)
	if componentID != "" {
		compVars, err := r.store.ListComponentVariables(ctx, spaceID, componentID)
		if err != nil {
			return nil, err
		}
		for _, v := range compVars {
			if len(keys) > 0 && !containsKey(keys, v.Key) {
				continue
			}
			value, err := r.getValue(v, includeSecrets)
			if err != nil {
				return nil, err
			}
			// Mark previous value as overridden if exists
			if _, exists := result[v.Key]; exists {
				overrideInfo[v.Key] = true
			}
			result[v.Key] = &ResolvedVar{
				Key:           v.Key,
				Value:         value,
				Type:          v.Type,
				SourceScope:   model.ScopeTypeComponent,
				SourceScopeID: componentID,
				IsOverridden:  overrideInfo[v.Key],
				IsEncrypted:   v.IsEncrypted,
			}
		}
	}

	return result, nil
}

// ResolveToMap resolves variables and returns a simple key-value map.
// This is useful for template rendering.
func (r *Resolver) ResolveToMap(
	ctx context.Context,
	spaceID string,
	environmentID string,
	componentID string,
	includeSecrets bool,
) (map[string]string, error) {
	resolved, err := r.ResolveVariables(ctx, spaceID, environmentID, componentID, nil, includeSecrets)
	if err != nil {
		return nil, err
	}

	result := make(map[string]string)
	for k, v := range resolved {
		result[k] = v.Value
	}
	return result, nil
}

// getValue returns the variable value, decrypting if necessary.
func (r *Resolver) getValue(v *model.Variable, includeSecrets bool) (string, error) {
	if !v.IsEncrypted {
		return v.Value, nil
	}

	// If not including secrets, return masked value
	if !includeSecrets {
		return crypto.MaskSecret(v.Value), nil
	}

	// Decrypt the value
	if r.encryption == nil {
		return v.Value, nil
	}

	decrypted, err := r.encryption.Decrypt(v.Value, v.EncryptionKeyID)
	if err != nil {
		// If decryption fails, return masked value
		return crypto.MaskSecret(v.Value), nil
	}
	return decrypted, nil
}

// containsKey checks if a key is in the list.
func containsKey(keys []string, key string) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}
