// Package environment provides package functionality.
package environment

import (
	"encoding/json"
	"fmt"
	"strconv"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// EnvironmentToProto converts model.Environment to pb.Environment.
func EnvironmentToProto(m *model.Environment) *pb.Environment {
	if m == nil {
		return nil
	}

	return &pb.Environment{
		Id:              fmt.Sprintf("%d", m.ID),
		EnvironmentId:   m.EnvironmentID,
		SpaceId:         m.SpaceID, // SpaceID is now a business ID string
		Name:            m.Name,
		DisplayName:     m.DisplayName,
		Description:     m.Description,
		Type:            m.Type,
		Status:          m.Status,
		TemplateId:      m.TemplateID,
		TemplateVersion: m.TemplateVersion,
		SourceEnvId:     m.SourceEnvID,
		BcsProjectCode:  m.BcsProjectCode,
		Config:          EnvironmentConfigToProto(&m.Config),
		Statistics:      EnvironmentStatisticsToProto(&m.Statistics),
		Metadata:        EnvironmentMetadataToProto(m),
		Labels:          m.Labels,
		Annotations:     m.Annotations,
		CreatedBy:       m.CreatedBy,
		CreatedAt:       timestamppb.New(m.CreatedAt),
		UpdatedAt:       timestamppb.New(m.UpdatedAt),
		ActiveTasks:     activeTasksToProto(m.ActiveTasks),
	}
}

// activeTasksToProto converts model.ActiveTaskSlice to proto ActiveTask list.
func activeTasksToProto(tasks model.ActiveTaskSlice) []*pb.ActiveTask {
	if len(tasks) == 0 {
		return nil
	}
	result := make([]*pb.ActiveTask, len(tasks))
	for i, t := range tasks {
		result[i] = &pb.ActiveTask{
			TaskId:   t.TaskID,
			TaskType: t.TaskType,
		}
	}
	return result
}

// EnvironmentConfigToProto converts model.EnvironmentConfig to pb.EnvironmentConfig.
func EnvironmentConfigToProto(m *model.EnvironmentConfig) *pb.EnvironmentConfig {
	if m == nil {
		return nil
	}

	config := &pb.EnvironmentConfig{
		Namespace: m.Namespace,
		ClusterId: m.ClusterID,
		Region:    m.Region,
	}

	// Parse ResourceQuota from JSON if present
	if m.ResourceQuota != nil {
		var quota map[string]interface{}
		if err := json.Unmarshal(m.ResourceQuota, &quota); err == nil {
			config.ResourceQuota = &pb.ResourceQuota{}
			if v, ok := quota["max_cpu"].(string); ok {
				config.ResourceQuota.MaxCpu = v
			}
			if v, ok := quota["max_memory"].(string); ok {
				config.ResourceQuota.MaxMemory = v
			}
			if v, ok := quota["max_storage"].(string); ok {
				config.ResourceQuota.MaxStorage = v
			}
			if v, ok := quota["max_components"].(float64); ok {
				config.ResourceQuota.MaxComponents = int32(v)
			}
		}
	}

	return config
}

// EnvironmentStatisticsToProto converts model.EnvironmentStatistics to pb.EnvironmentStatistics.
func EnvironmentStatisticsToProto(m *model.EnvironmentStatistics) *pb.EnvironmentStatistics {
	if m == nil {
		return nil
	}
	return &pb.EnvironmentStatistics{
		TotalComponents:   int32(m.TotalComponents),
		RunningComponents: int32(m.RunningComponents),
		FailedComponents:  int32(m.FailedComponents),
		HealthScore:       int32(m.HealthScore),
	}
}

// EnvironmentConfigFromProto converts pb.EnvironmentConfig to model.EnvironmentConfig.
func EnvironmentConfigFromProto(p *pb.EnvironmentConfig) model.EnvironmentConfig {
	if p == nil {
		return model.EnvironmentConfig{}
	}

	config := model.EnvironmentConfig{
		Namespace: p.Namespace,
		ClusterID: p.ClusterId,
		Region:    p.Region,
	}

	// Convert ResourceQuota to JSON if present
	if p.ResourceQuota != nil {
		quota := map[string]interface{}{
			"max_cpu":        p.ResourceQuota.MaxCpu,
			"max_memory":     p.ResourceQuota.MaxMemory,
			"max_storage":    p.ResourceQuota.MaxStorage,
			"max_components": p.ResourceQuota.MaxComponents,
		}
		if data, err := json.Marshal(quota); err == nil {
			config.ResourceQuota = data
		}
	}

	return config
}

// EnvironmentTemplateToProto converts model.EnvironmentTemplate to pb.EnvironmentTemplate.
func EnvironmentTemplateToProto(m *model.EnvironmentTemplate) *pb.EnvironmentTemplate {
	if m == nil {
		return nil
	}

	return &pb.EnvironmentTemplate{
		Id:          fmt.Sprintf("%d", m.ID),
		TemplateId:  m.TemplateID,
		SpaceId:     m.SpaceID, // SpaceID is now a business ID string
		Name:        m.Name,
		DisplayName: m.DisplayName,
		Description: m.Description,
		Version:     m.Version,
		Category:    m.Category,
		Icon:        m.Icon,
		Status:      m.Status,
		Enabled:     m.Enabled,
		Tags:        m.Tags,
		UsageCount:  int32(m.UsageCount),
		CreatedBy:   m.CreatedBy,
		CreatedAt:   timestamppb.New(m.CreatedAt),
		UpdatedAt:   timestamppb.New(m.UpdatedAt),
	}
}

// ParseID parses a string ID to uint64.
func ParseID(id string) (uint64, error) {
	if id == "" {
		return 0, fmt.Errorf("empty ID")
	}
	result, err := strconv.ParseUint(id, 10, 64)
	if err != nil || result == 0 {
		return 0, fmt.Errorf("invalid ID: %s", id)
	}
	return result, nil
}

// EnvironmentMetadataToProto converts deployment tracking fields from model.Environment to pb.EnvironmentMetadata.
func EnvironmentMetadataToProto(m *model.Environment) *pb.EnvironmentMetadata {
	if m == nil {
		return nil
	}
	meta := &pb.EnvironmentMetadata{
		LastDeployedBy: m.LastDeployedBy,
		DeployCount:    int32(m.DeployCount),
	}
	if m.LastDeployedAt != nil {
		meta.LastDeployedAt = timestamppb.New(*m.LastDeployedAt)
	}
	return meta
}

// computeStatisticsFromInstances computes real-time environment statistics from component instances.
func computeStatisticsFromInstances(instances []*model.ComponentInstance) *pb.EnvironmentStatistics {
	stats := &pb.EnvironmentStatistics{}
	total := int32(len(instances))
	var running, failed int32
	for _, inst := range instances {
		switch inst.Status {
		case model.StatusRunning:
			running++
		case model.StatusFailed:
			failed++
		}
	}
	stats.TotalComponents = total
	stats.RunningComponents = running
	stats.FailedComponents = failed
	if total > 0 {
		stats.HealthScore = int32((float64(running) / float64(total)) * 100)
	}
	return stats
}
