package environment

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/idgen"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type applyAction string

const (
	applyActionCreate    applyAction = "CREATE"
	applyActionUpdate    applyAction = "UPDATE"
	applyActionDelete    applyAction = "DELETE"
	applyActionUnchanged applyAction = "UNCHANGED"
)

type pendingTransition string

const (
	pendingTransitionNone             pendingTransition = "none"
	pendingTransitionKeepAdd          pendingTransition = "keep_add"
	pendingTransitionDeleteDraft      pendingTransition = "delete_draft"
	pendingTransitionCancelRemove     pendingTransition = "cancel_remove"
	pendingTransitionToConfigUpdate   pendingTransition = "to_config_update"
	pendingTransitionKeepConfigUpdate pendingTransition = "keep_config_update"
)

type plannedComponent struct {
	Name              string
	ComponentID       string
	Action            applyAction
	Manifest          *ApplyManifestComponent
	Existing          *model.ComponentInstance
	Template          *model.ComponentTemplate
	DesiredConfig     model.JSON
	Dependencies      model.JSON
	ChangedBlocks     []string
	SharedRefAdds     []uint64
	SharedRefRemoves  []uint64
	PendingBefore     bool
	PendingTransition pendingTransition
}

// ApplyPlan is the immutable handoff between full preflight and ordered execution.
type ApplyPlan struct {
	SpaceID                        string
	Environment                    *model.Environment
	EnvironmentName                string
	EnvironmentMetadataWillUpdate  bool
	Creates                        []*plannedComponent
	Updates                        []*plannedComponent
	Deletes                        []*plannedComponent
	Unchanged                      []*plannedComponent
	HasDeploymentPendingAfterApply bool
}

func buildApplyPlan(
	spaceID string,
	manifest *ApplyManifest,
	environment *model.Environment,
	existing []*model.ComponentInstance,
	templates map[string]*model.ComponentTemplate,
	dependencies map[string]model.JSON,
	sharedTargets ...map[string]uint64,
) (*ApplyPlan, error) {
	if manifest == nil {
		return nil, fmt.Errorf("manifest is nil")
	}
	manifest, err := cloneApplySnapshot(manifest)
	if err != nil {
		return nil, fmt.Errorf("snapshot manifest: %w", err)
	}
	environment, err = cloneApplySnapshot(environment)
	if err != nil {
		return nil, fmt.Errorf("snapshot environment: %w", err)
	}
	snapshottedExisting := make([]*model.ComponentInstance, 0, len(existing))
	for _, instance := range existing {
		cloned, cloneErr := cloneApplySnapshot(instance)
		if cloneErr != nil {
			return nil, fmt.Errorf("snapshot existing component: %w", cloneErr)
		}
		snapshottedExisting = append(snapshottedExisting, cloned)
	}
	existing = snapshottedExisting
	snapshottedTemplates := make(map[string]*model.ComponentTemplate, len(templates))
	for name, template := range templates {
		cloned, cloneErr := cloneApplySnapshot(template)
		if cloneErr != nil {
			return nil, fmt.Errorf("snapshot template %q: %w", name, cloneErr)
		}
		snapshottedTemplates[name] = cloned
	}
	templates = snapshottedTemplates
	snapshottedDependencies := make(map[string]model.JSON, len(dependencies))
	for name, dependency := range dependencies {
		snapshottedDependencies[name] = append(model.JSON(nil), dependency...)
	}
	dependencies = snapshottedDependencies
	plan := &ApplyPlan{
		SpaceID:         spaceID,
		Environment:     environment,
		EnvironmentName: manifest.Metadata.Name,
	}
	if environment != nil {
		plan.EnvironmentMetadataWillUpdate =
			environment.DisplayName != manifest.Metadata.DisplayName ||
				environment.Description != manifest.Metadata.Description ||
				!applyStringMapsEqual(environment.Labels, manifest.Metadata.Labels) ||
				!applyStringMapsEqual(environment.Annotations, manifest.Metadata.Annotations)
	}

	existingByName := make(map[string]*model.ComponentInstance, len(existing))
	for _, instance := range existing {
		if instance != nil {
			key := strings.ToLower(strings.TrimSpace(instance.Name))
			if duplicate := existingByName[key]; duplicate != nil {
				return nil, fmt.Errorf(
					"duplicate existing component name %q conflicts with %q after normalization",
					instance.Name,
					duplicate.Name,
				)
			}
			existingByName[key] = instance
		}
	}
	declared := make(map[string]struct{}, len(manifest.Components))
	for index := range manifest.Components {
		component := &manifest.Components[index]
		key := strings.ToLower(component.Name)
		declared[key] = struct{}{}
		template := templates[component.Name]
		if template == nil {
			return nil, fmt.Errorf("component %q has no resolved template", component.Name)
		}
		desiredConfig, err := buildApplyDesiredConfig(*component)
		if err != nil {
			return nil, fmt.Errorf("component %q config: %w", component.Name, err)
		}
		item := &plannedComponent{
			Name:          component.Name,
			Manifest:      component,
			Existing:      existingByName[key],
			Template:      template,
			DesiredConfig: desiredConfig,
			Dependencies:  dependencies[component.Name],
		}
		if item.Existing == nil {
			item.ComponentID = idgen.ComponentID()
			item.Action = applyActionCreate
			item.PendingTransition = pendingTransitionKeepAdd
			plan.Creates = append(plan.Creates, item)
			plan.HasDeploymentPendingAfterApply = true
			continue
		}
		item.ComponentID = item.Existing.ComponentID
		if item.Existing.TemplateID != template.TemplateID {
			return nil, fmt.Errorf(
				"component %q template identity conflict: current=%s manifest=%s",
				component.Name,
				item.Existing.TemplateID,
				template.TemplateID,
			)
		}
		if item.Existing.InstanceType != component.InstanceType {
			return nil, fmt.Errorf(
				"component %q instanceType conflict: current=%s manifest=%s",
				component.Name,
				item.Existing.InstanceType,
				component.InstanceType,
			)
		}
		item.PendingBefore = item.Existing.HasPendingChanges
		item.ChangedBlocks = applyChangedBlocks(item.Existing, *component, desiredConfig, item.Dependencies)
		deploymentChanged := containsApplyDeploymentBlock(item.ChangedBlocks)
		switch {
		case item.Existing.IsPendingAdd():
			item.Action = applyActionCreate
			item.ChangedBlocks = nil
			item.PendingTransition = pendingTransitionKeepAdd
			plan.Creates = append(plan.Creates, item)
			plan.HasDeploymentPendingAfterApply = true
		case item.Existing.IsPendingRemove():
			item.Action = applyActionUpdate
			if deploymentChanged {
				item.PendingTransition = pendingTransitionToConfigUpdate
				plan.HasDeploymentPendingAfterApply = true
			} else {
				item.PendingTransition = pendingTransitionCancelRemove
			}
			plan.Updates = append(plan.Updates, item)
		case item.Existing.IsPendingConfigUpdate():
			item.Action = applyActionUpdate
			item.PendingTransition = pendingTransitionKeepConfigUpdate
			plan.Updates = append(plan.Updates, item)
			plan.HasDeploymentPendingAfterApply = true
		case len(item.ChangedBlocks) > 0:
			item.Action = applyActionUpdate
			if deploymentChanged {
				item.PendingTransition = pendingTransitionToConfigUpdate
				plan.HasDeploymentPendingAfterApply = true
			}
			plan.Updates = append(plan.Updates, item)
		default:
			item.Action = applyActionUnchanged
			item.PendingTransition = pendingTransitionNone
			plan.Unchanged = append(plan.Unchanged, item)
		}
	}

	nameToID := make(map[string]string, len(plan.Creates)+len(plan.Updates)+len(plan.Unchanged))
	for _, items := range [][]*plannedComponent{plan.Creates, plan.Updates, plan.Unchanged} {
		for _, item := range items {
			nameToID[strings.ToLower(item.Name)] = item.ComponentID
		}
	}
	for _, items := range [][]*plannedComponent{plan.Creates, plan.Updates, plan.Unchanged} {
		for _, item := range items {
			item.Dependencies = resolveApplyDependencyIDs(item.Dependencies, nameToID)
		}
	}
	for _, instance := range existing {
		if instance == nil {
			continue
		}
		if _, ok := declared[strings.ToLower(instance.Name)]; ok {
			continue
		}
		item := &plannedComponent{
			Name:          instance.Name,
			Action:        applyActionDelete,
			Existing:      instance,
			PendingBefore: instance.HasPendingChanges,
		}
		if instance.IsPendingAdd() {
			item.PendingTransition = pendingTransitionDeleteDraft
		} else {
			item.PendingTransition = pendingTransitionNone
			plan.HasDeploymentPendingAfterApply = true
		}
		plan.Deletes = append(plan.Deletes, item)
	}

	if len(sharedTargets) > 0 {
		planApplySharedRefChanges(plan, existing, sharedTargets[0])
	}
	sortApplyPlannedComponents(plan.Creates)
	sortApplyPlannedComponents(plan.Updates)
	sortApplyPlannedComponents(plan.Deletes)
	sortApplyPlannedComponents(plan.Unchanged)
	return plan, nil
}

func planApplySharedRefChanges(
	plan *ApplyPlan,
	_ []*model.ComponentInstance,
	sharedTargets map[string]uint64,
) {
	if plan == nil || len(sharedTargets) == 0 {
		return
	}
	for _, items := range [][]*plannedComponent{plan.Creates, plan.Updates, plan.Deletes} {
		for _, item := range items {
			before := make(map[string]struct{})
			if item.Existing != nil {
				collectApplySharedDependencyIDs(before, item.Existing.Dependencies, sharedTargets)
			}
			after := make(map[string]struct{})
			if item.Action != applyActionDelete {
				collectApplySharedDependencyIDs(after, item.Dependencies, sharedTargets)
			}
			for componentID := range after {
				item.SharedRefAdds = append(item.SharedRefAdds, sharedTargets[componentID])
			}
			for componentID := range before {
				item.SharedRefRemoves = append(item.SharedRefRemoves, sharedTargets[componentID])
			}
		}
	}
	for _, items := range [][]*plannedComponent{plan.Creates, plan.Updates, plan.Deletes, plan.Unchanged} {
		for _, item := range items {
			sort.Slice(item.SharedRefAdds, func(i, j int) bool { return item.SharedRefAdds[i] < item.SharedRefAdds[j] })
			sort.Slice(item.SharedRefRemoves, func(i, j int) bool { return item.SharedRefRemoves[i] < item.SharedRefRemoves[j] })
		}
	}
}

func collectApplySharedDependencyIDs(
	target map[string]struct{},
	data model.JSON,
	sharedTargets map[string]uint64,
) {
	var dependencies []model.ComponentDependency
	if json.Unmarshal(data, &dependencies) != nil {
		return
	}
	for _, dependency := range dependencies {
		if sharedTargets[dependency.ComponentID] != 0 {
			target[dependency.ComponentID] = struct{}{}
		}
	}
}

func cloneApplySnapshot[T any](value *T) (*T, error) {
	if value == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var cloned T
	if err := json.Unmarshal(encoded, &cloned); err != nil {
		return nil, err
	}
	return &cloned, nil
}

func applyStringMapsEqual(left, right any) bool {
	leftBytes, _ := json.Marshal(left)
	rightBytes, _ := json.Marshal(right)
	if string(leftBytes) == "null" {
		leftBytes = []byte(`{}`)
	}
	if string(rightBytes) == "null" {
		rightBytes = []byte(`{}`)
	}
	return jsonutil.SemanticEqual(leftBytes, rightBytes)
}

func containsApplyDeploymentBlock(blocks []string) bool {
	for _, block := range blocks {
		if block != "metadata" {
			return true
		}
	}
	return false
}

func sortApplyPlannedComponents(items []*plannedComponent) {
	sort.SliceStable(items, func(i, j int) bool {
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
}
