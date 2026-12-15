package sandbox

import (
	"context"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

// packageVolumesClean 回收请求发出后继续确认对象消失，Bound PV 不代表已清理。
func packageVolumesClean(ctx context.Context, c *clients, t *target, keep []volumeSpec) (bool, error) {
	keepPVC, keepPV := make([]string, 0, len(keep)), make([]string, 0, len(keep))
	for _, volume := range keep {
		keepPVC = append(keepPVC, packagePVCName(t.ComponentID, volume.Name))
		keepPV = append(keepPV, packagePVName(t.ComponentID, volume.Name))
	}
	selector := labels.SelectorFromSet(labels.Set{
		labelComponentID: sanitizeName(t.ComponentID), labelVolumeKind: volumeKindPackage,
	}).String()
	pvcs, err := c.core.CoreV1().PersistentVolumeClaims(t.Namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return false, err
	}
	for _, pvc := range pvcs.Items {
		if !slices.Contains(keepPVC, pvc.Name) {
			return false, nil
		}
	}
	pvs, err := c.core.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return false, err
	}
	for _, pv := range pvs.Items {
		if !slices.Contains(keepPV, pv.Name) {
			return false, nil
		}
	}
	return true, nil
}
