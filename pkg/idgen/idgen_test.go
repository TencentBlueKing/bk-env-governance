// Package idgen provides package functionality.
package idgen

import (
	"regexp"
	"testing"
)

func TestGenerate(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		want   string // regex pattern
	}{
		{
			name:   "space ID",
			prefix: PrefixSpace,
			want:   `^space-[0-9a-z]{8}$`,
		},
		{
			name:   "environment ID",
			prefix: PrefixEnvironment,
			want:   `^env-[0-9a-z]{8}$`,
		},
		{
			name:   "component ID",
			prefix: PrefixComponent,
			want:   `^cmp-[0-9a-z]{8}$`,
		},
		{
			name:   "template ID",
			prefix: PrefixTemplate,
			want:   `^tpl-[0-9a-z]{8}$`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Generate(tt.prefix)
			matched, err := regexp.MatchString(tt.want, got)
			if err != nil {
				t.Fatalf("invalid regex pattern: %v", err)
			}
			if !matched {
				t.Errorf("Generate(%q) = %q, want match %q", tt.prefix, got, tt.want)
			}
		})
	}
}

func TestGenerateWithLength(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		length int
		want   string // regex pattern
	}{
		{
			name:   "length 4",
			prefix: "test",
			length: 4,
			want:   `^test-[0-9a-z]{4}$`,
		},
		{
			name:   "length 12",
			prefix: "test",
			length: 12,
			want:   `^test-[0-9a-z]{12}$`,
		},
		{
			name:   "length 0 defaults to 8",
			prefix: "test",
			length: 0,
			want:   `^test-[0-9a-z]{8}$`,
		},
		{
			name:   "negative length defaults to 8",
			prefix: "test",
			length: -1,
			want:   `^test-[0-9a-z]{8}$`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GenerateWithLength(tt.prefix, tt.length)
			matched, err := regexp.MatchString(tt.want, got)
			if err != nil {
				t.Fatalf("invalid regex pattern: %v", err)
			}
			if !matched {
				t.Errorf("GenerateWithLength(%q, %d) = %q, want match %q", tt.prefix, tt.length, got, tt.want)
			}
		})
	}
}

func TestUniqueness(t *testing.T) {
	// Generate 10000 IDs and check for uniqueness
	const count = 10000
	ids := make(map[string]struct{}, count)

	for i := 0; i < count; i++ {
		id := SpaceID()
		if _, exists := ids[id]; exists {
			t.Errorf("duplicate ID found: %s", id)
		}
		ids[id] = struct{}{}
	}
}

func TestHelperFunctions(t *testing.T) {
	tests := []struct {
		name string
		fn   func() string
		want string // regex pattern
	}{
		{
			name: "SpaceID",
			fn:   SpaceID,
			want: `^space-[0-9a-z]{8}$`,
		},
		{
			name: "EnvironmentID",
			fn:   EnvironmentID,
			want: `^env-[0-9a-z]{8}$`,
		},
		{
			name: "ComponentID",
			fn:   ComponentID,
			want: `^cmp-[0-9a-z]{8}$`,
		},
		{
			name: "TemplateID",
			fn:   TemplateID,
			want: `^tpl-[0-9a-z]{8}$`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.fn()
			matched, err := regexp.MatchString(tt.want, got)
			if err != nil {
				t.Fatalf("invalid regex pattern: %v", err)
			}
			if !matched {
				t.Errorf("%s() = %q, want match %q", tt.name, got, tt.want)
			}
		})
	}
}

func BenchmarkGenerate(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Generate("test")
	}
}

func BenchmarkSpaceID(b *testing.B) {
	for i := 0; i < b.N; i++ {
		SpaceID()
	}
}
