// Package jsonutil provides helpers for semantic JSON comparisons.
package jsonutil

import (
	"bytes"
	"encoding/json"
	"reflect"
)

// SemanticEqual reports whether two JSON byte slices are semantically equal.
// It preserves nil semantics and falls back to byte comparison on unmarshal errors.
func SemanticEqual(current, desired []byte) bool {
	if current == nil && desired == nil {
		return true
	}
	if current == nil || desired == nil {
		return false
	}

	var currentValue interface{}
	if err := json.Unmarshal(current, &currentValue); err != nil {
		return bytes.Equal(current, desired)
	}

	var desiredValue interface{}
	if err := json.Unmarshal(desired, &desiredValue); err != nil {
		return bytes.Equal(current, desired)
	}

	return reflect.DeepEqual(currentValue, desiredValue)
}
