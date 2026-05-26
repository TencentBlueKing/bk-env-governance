// Package environment provides environment management service.
package environment

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// hasConfigChanged compares two JSON configs to detect changes.
func hasConfigChanged(current, desired model.JSON) bool {
	if current == nil && desired == nil {
		return false
	}
	if current == nil || desired == nil {
		return true
	}
	return !jsonutil.SemanticEqual(current, desired)
}

// computeConfigDiff computes the difference between two JSON configs.
func computeConfigDiff(current, desired model.JSON) []*pb.ConfigDiffItem {
	if current == nil && desired == nil {
		return nil
	}

	var currentMap, desiredMap map[string]interface{}
	if current != nil {
		_ = json.Unmarshal(current, &currentMap)
	}
	if desired != nil {
		_ = json.Unmarshal(desired, &desiredMap)
	}

	if currentMap == nil {
		currentMap = make(map[string]interface{})
	}
	if desiredMap == nil {
		desiredMap = make(map[string]interface{})
	}

	var diffs []*pb.ConfigDiffItem

	// Find added and modified fields
	for key, newVal := range desiredMap {
		oldVal, exists := currentMap[key]
		if !exists {
			diffs = append(diffs, &pb.ConfigDiffItem{
				Field:      key,
				OldValue:   "",
				NewValue:   formatValue(newVal),
				ChangeType: "added",
			})
		} else if formatValue(oldVal) != formatValue(newVal) {
			diffs = append(diffs, &pb.ConfigDiffItem{
				Field:      key,
				OldValue:   formatValue(oldVal),
				NewValue:   formatValue(newVal),
				ChangeType: "modified",
			})
		}
	}

	// Find removed fields
	for key, oldVal := range currentMap {
		if _, exists := desiredMap[key]; !exists {
			diffs = append(diffs, &pb.ConfigDiffItem{
				Field:      key,
				OldValue:   formatValue(oldVal),
				NewValue:   "",
				ChangeType: "removed",
			})
		}
	}

	return diffs
}

// formatValue formats a value as string for diff display.
func formatValue(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// GetPendingChanges returns the pending changes for an environment.
// GetPendingChanges returns the pending changes for an environment.
func (s *Service) GetPendingChanges(
	ctx context.Context,
	req *pb.GetPendingChangesRequest,
) (*pb.GetPendingChangesResponse, error) {
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	pendingInstances, err := s.componentInstanceStore.ListPendingChangesByEnvironment(ctx, env.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list pending changes: %v", err)
	}

	changes := make([]*pb.ComponentPendingChange, 0, len(pendingInstances))
	for _, inst := range pendingInstances {
		change := &pb.ComponentPendingChange{
			ComponentId:       inst.ComponentID,
			Name:              inst.Name,
			DisplayName:       inst.DisplayName,
			Category:          inst.Category,
			PendingChangeType: inst.PendingChangeType,
			LastEditedBy:      inst.LastEditedBy,
		}

		if inst.LastEditedAt != nil {
			change.LastEditedAt = timestamppb.New(*inst.LastEditedAt)
		}

		if inst.InputConfig != nil {
			var configMap map[string]interface{}
			if err := json.Unmarshal(inst.InputConfig, &configMap); err == nil {
				if structVal, err := structpb.NewStruct(configMap); err == nil {
					change.CurrentConfig = structVal
				}
			}
		}

		if inst.DesiredConfig != nil {
			var configMap map[string]interface{}
			if err := json.Unmarshal(inst.DesiredConfig, &configMap); err == nil {
				if structVal, err := structpb.NewStruct(configMap); err == nil {
					change.DesiredConfig = structVal
				}
			}
		}

		if inst.PendingChangeType == model.PendingChangeTypeConfigUpdate {
			change.Diff = computeConfigDiff(inst.InputConfig, inst.DesiredConfig)
		}

		changes = append(changes, change)
	}

	return &pb.GetPendingChangesResponse{
		HasPendingChanges: len(changes) > 0,
		PendingCount:      int32(len(changes)),
		Changes:           changes,
	}, nil
}

// DiscardConfigDraft discards pending config drafts.
// DiscardConfigDraft discards pending config drafts.
func (s *Service) DiscardConfigDraft(
	ctx context.Context,
	req *pb.DiscardConfigDraftRequest,
) (*pb.DiscardConfigDraftResponse, error) {
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	var componentsToDiscard []*model.ComponentInstance
	if len(req.ComponentIds) > 0 {
		for _, componentID := range req.ComponentIds {
			inst, err := s.componentInstanceStore.GetByComponentID(ctx, componentID)
			if err != nil || inst == nil {
				continue
			}
			if inst.EnvironmentID == nil || *inst.EnvironmentID != env.ID {
				continue
			}
			if inst.HasPendingChanges {
				componentsToDiscard = append(componentsToDiscard, inst)
			}
		}
	} else {
		componentsToDiscard, err = s.componentInstanceStore.ListPendingChangesByEnvironment(ctx, env.ID)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to list pending changes: %v", err)
		}
	}

	discardedIDs := make([]string, 0, len(componentsToDiscard))
	for _, inst := range componentsToDiscard {
		switch inst.PendingChangeType {
		case model.PendingChangeTypeAdd:
			if err := s.componentInstanceStore.Delete(ctx, inst.ID); err == nil {
				if countErr := s.adjustSpaceComponentCountBySpaceID(ctx, env.SpaceID, -1); countErr != nil {
					log.Printf(
						"failed to decrement space component count when discarding pending add %s: %v",
						inst.ComponentID,
						countErr,
					)
				}
				discardedIDs = append(discardedIDs, inst.ComponentID)
			}
		case model.PendingChangeTypeRemove, model.PendingChangeTypeConfigUpdate:
			inst.ClearPendingChanges()
			if err := s.componentInstanceStore.Update(ctx, inst); err == nil {
				discardedIDs = append(discardedIDs, inst.ComponentID)
			}
		}
	}

	return &pb.DiscardConfigDraftResponse{
		DiscardedComponentIds: discardedIDs,
		DiscardedCount:        int32(len(discardedIDs)),
	}, nil
}

// componentInstanceToEnvironmentComponentWithDraft converts with draft status.
func componentInstanceToEnvironmentComponentWithDraft(inst *model.ComponentInstance) *pb.EnvironmentComponent {
	if inst == nil {
		return nil
	}
	comp := &pb.EnvironmentComponent{
		ComponentId:       inst.ComponentID,
		Name:              inst.Name,
		Category:          inst.Category,
		Status:            inst.Status,
		HealthStatus:      inst.HealthStatus,
		HasPendingChanges: inst.HasPendingChanges,
		PendingChangeType: inst.PendingChangeType,
		LastEditedBy:      inst.LastEditedBy,
	}
	if inst.LastEditedAt != nil {
		comp.LastEditedAt = timestamppb.New(*inst.LastEditedAt)
	}
	return comp
}

// applyDraftChangesToSaveCanvas modifies SaveCanvas behavior to use drafts.
// Call this at the start of SaveCanvas to enable draft mode.
func applyDraftChangesToSaveCanvas(inst *model.ComponentInstance, desiredConfig model.JSON, userID string) {
	now := time.Now()
	inst.DesiredConfig = desiredConfig
	if hasConfigChanged(inst.InputConfig, desiredConfig) {
		inst.HasPendingChanges = true
		if len(inst.InputConfig) > 0 {
			inst.PendingChangeType = model.PendingChangeTypeConfigUpdate
		} else {
			inst.PendingChangeType = model.PendingChangeTypeAdd
		}
		inst.LastEditedAt = &now
		inst.LastEditedBy = userID
	}
}
