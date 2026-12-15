package environment

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestResolveApplyTemplateUsesSpaceLayerThenPublicFallback(t *testing.T) {
	t.Parallel()
	store := newMockComponentTemplateStore()
	store.templates["space"] = &model.ComponentTemplate{
		TemplateID: "space", SpaceID: "space-1", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	store.templates["public"] = &model.ComponentTemplate{
		TemplateID: "public", SpaceID: "", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}

	got, err := resolveApplyTemplate(context.Background(), store, "space-1", "system", "mysql")
	require.NoError(t, err)
	require.Equal(t, "space", got.TemplateID)

	got, err = resolveApplyTemplate(context.Background(), store, "space-2", "system", "mysql")
	require.NoError(t, err)
	require.Equal(t, "public", got.TemplateID)
}

func TestResolveApplyTemplateRejectsAmbiguousOrUnavailableSelectedLayer(t *testing.T) {
	t.Parallel()
	store := newMockComponentTemplateStore()
	store.templates["one"] = &model.ComponentTemplate{
		TemplateID: "one", SpaceID: "space-1", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	store.templates["two"] = &model.ComponentTemplate{
		TemplateID: "two", SpaceID: "space-1", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	_, err := resolveApplyTemplate(context.Background(), store, "space-1", "system", "mysql")
	require.ErrorContains(t, err, "ambiguous")

	store = newMockComponentTemplateStore()
	store.templates["disabled"] = &model.ComponentTemplate{
		TemplateID: "disabled", SpaceID: "space-1", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: false,
	}
	store.templates["public"] = &model.ComponentTemplate{
		TemplateID: "public", SpaceID: "", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	_, err = resolveApplyTemplate(context.Background(), store, "space-1", "system", "mysql")
	require.ErrorContains(t, err, "not enabled and published")
}

func TestResolveApplyTemplatesRejectsAmbiguousBoundTemplateForUndeclaredComponent(t *testing.T) {
	store := newMockComponentTemplateStore()
	store.templates["bound"] = &model.ComponentTemplate{
		TemplateID: "bound", SpaceID: "space-1", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	store.templates["duplicate"] = &model.ComponentTemplate{
		TemplateID: "duplicate", SpaceID: "space-1", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	service := NewService(WithComponentTemplateStore(store))

	_, err := service.resolveApplyTemplates(
		context.Background(),
		"space-1",
		&ApplyManifest{Metadata: ApplyManifestMetadata{Name: "demo"}, ComponentsPresent: true},
		[]*model.ComponentInstance{{
			ComponentID: "cmp-delete", Name: "old", TemplateID: "bound",
		}},
	)

	require.ErrorContains(t, err, "ambiguous")
	require.ErrorContains(t, err, "old")
}

func TestResolveApplyTemplateEscapesUnsafeIdentityInErrors(t *testing.T) {
	t.Parallel()
	store := newMockComponentTemplateStore()
	unsafeProvider := "sys\x1b[31m"
	unsafeRef := "mysql\nref\u202e"
	_, err := resolveApplyTemplate(context.Background(), store, "space-1", unsafeProvider, unsafeRef)
	require.Error(t, err)
	message := err.Error()
	require.NotContains(t, message, "\x1b")
	require.NotContains(t, message, "\n")
	require.NotContains(t, message, "\u202e")
	require.True(t,
		strings.Contains(message, `\x1b`) || strings.Contains(message, `\u001b`),
		"expected ESC to be escaped in %q", message,
	)
	require.Contains(t, message, `\n`)
}
