// Package fixtures provides package functionality.
package fixtures

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewSpacePayload_GeneratesUniqueNameWhenClockDoesNotAdvance(t *testing.T) {
	originalNow := randomSuffixNow
	originalCounter := randomSuffixCounter.Load()
	t.Cleanup(func() {
		randomSuffixNow = originalNow
		randomSuffixCounter.Store(originalCounter)
	})

	fixedTime := time.Unix(1773799778, 0)
	randomSuffixNow = func() time.Time {
		return fixedTime
	}
	randomSuffixCounter.Store(0)

	firstPayload := NewSpacePayload()
	secondPayload := NewSpacePayload()

	firstName, ok := firstPayload["name"].(string)
	require.True(t, ok)
	secondName, ok := secondPayload["name"].(string)
	require.True(t, ok)

	require.NotEqual(t, firstName, secondName)
}
