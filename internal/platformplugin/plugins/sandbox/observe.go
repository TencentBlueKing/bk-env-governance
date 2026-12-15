package sandbox

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// 资源阶段与交付阶段分开聚合，组件完成态仍为 Running。
const (
	phaseCreating = "Creating"
	phaseRunning  = "Running"
	phaseFailed   = "Failed"
	phaseDeleted  = "Deleted"
)

// hostView 单个沙箱实例的资源视图（不含集群、命名空间、宿主节点等底层信息）。
type hostView struct {
	Name        string
	IP          string
	Phase       string
	Ready       bool
	AssetID     string
	TaskID      string
	TaskURL     string
	AgentStatus string
}

// observation 一次资源状态观测的结论。
type observation struct {
	Hosts   []hostView
	Phase   string
	Ready   bool
	Failed  bool
	Message string
}

func viewsFromInstances(items []unstructured.Unstructured) []hostView {
	views := make([]hostView, 0, len(items))
	for i := range items {
		views = append(views, viewFromInstance(&items[i]))
	}
	return views
}

// viewFromInstance 单个实例的资源视图。
func viewFromInstance(obj *unstructured.Unstructured) hostView {
	view := hostView{Name: obj.GetName()}
	view.Phase, _, _ = unstructured.NestedString(obj.Object, "status", "phase")
	view.IP, _, _ = unstructured.NestedString(obj.Object, "status", "sandboxIP")
	conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	for _, raw := range conditions {
		cond, ok := raw.(map[string]any)
		if ok && cond["type"] == "Ready" {
			view.Ready = cond["status"] == "True"
		}
	}
	view.Ready = view.Ready && view.Phase == phaseRunning && view.IP != ""
	if obj.GetDeletionTimestamp() != nil {
		view.Ready = false
		view.Phase = "Terminating"
	}
	// 控制器尚未处理最新 spec 时，旧 Ready 条件不能代表本次更新已完成。
	if !specObserved(obj) {
		view.Ready = false
		view.Phase = "Updating"
	}
	if view.Phase == "" {
		view.Phase = "Pending"
	}
	return view
}

// specObserved 控制器是否已处理最新 spec（无 observedGeneration 时视为已处理）。
func specObserved(obj *unstructured.Unstructured) bool {
	observed, found, _ := unstructured.NestedInt64(obj.Object, "status", "observedGeneration")
	return !found || observed >= obj.GetGeneration()
}

// observeInstances 仅根据 CR 聚合资源就绪；标准运维后续从 ips 输出取得 SSH 安装目标。
func observeInstances(items []unstructured.Unstructured, replicas int) observation {
	views := viewsFromInstances(items)
	obs := observation{Hosts: views}
	readyCount := 0
	for i := range views {
		if strings.EqualFold(views[i].Phase, phaseFailed) {
			obs.Phase, obs.Failed = phaseFailed, true
			obs.Message = fmt.Sprintf("沙箱实例 %s 进入 Failed 状态，请在集群中查看事件", views[i].Name)
			return obs
		}
		if views[i].Ready {
			readyCount++
		}
	}
	if len(views) != replicas || readyCount < replicas {
		obs.Phase = phaseCreating
		obs.Message = fmt.Sprintf("沙箱资源就绪 %d/%d", readyCount, replicas)
		return obs
	}
	obs.Phase, obs.Ready = phaseRunning, true
	obs.Message = fmt.Sprintf("沙箱实例已就绪，共 %d 台", len(views))
	return obs
}
