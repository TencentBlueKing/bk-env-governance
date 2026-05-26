// Package component provides package functionality.
package component

import (
	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// convertProtoDepsToSimpleDeps 将 proto 的依赖转换为 depgraph.SimpleDependency
func convertProtoDepsToSimpleDeps(deps []*pb.ComponentDependency) []depgraph.SimpleDependency {
	if deps == nil {
		return nil
	}
	result := make([]depgraph.SimpleDependency, len(deps))
	for i, d := range deps {
		result[i] = depgraph.SimpleDependency{
			ID:       d.ComponentId,
			Ref:      d.ComponentRef,
			Required: d.IsRequired,
		}
	}
	return result
}

// convertProtoDepsToModelDeps 将 proto 的依赖转换为 model.ComponentDependency
func convertProtoDepsToModelDeps(deps []*pb.ComponentDependency) []model.ComponentDependency {
	if deps == nil {
		return nil
	}
	result := make([]model.ComponentDependency, len(deps))
	for i, d := range deps {
		result[i] = model.ComponentDependency{
			ComponentID:  d.ComponentId,
			ComponentRef: d.ComponentRef,
			IsRequired:   d.IsRequired,
		}
	}
	return result
}
