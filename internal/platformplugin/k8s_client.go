// Package platformplugin implements the platform plugin for managing K8S resources.
package platformplugin

import (
	"context"
	"fmt"
	"sync"

	"go.uber.org/zap"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// K8SClientFactory K8S 客户端工厂接口
type K8SClientFactory interface {
	// GetClientset 获取 K8S clientset
	GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error)
	// GetDynamicClient 获取 K8S dynamic client
	GetDynamicClient(ctx context.Context, clusterID string) (dynamic.Interface, error)
	// InvalidateCache 使指定集群的缓存失效
	InvalidateCache(clusterID string)
}

// k8sClientFactory K8S 客户端工厂实现
// 通过 BCS Gateway 直连 K8s API，无需先获取 kubeconfig
type k8sClientFactory struct {
	bcsClient bcs.Client
	logger    *zap.Logger

	mu           sync.RWMutex
	clientCache  map[string]kubernetes.Interface
	dynamicCache map[string]dynamic.Interface
}

// NewK8SClientFactory 创建 K8S 客户端工厂
func NewK8SClientFactory(bcsClient bcs.Client, logger *zap.Logger) K8SClientFactory {
	return &k8sClientFactory{
		bcsClient:    bcsClient,
		logger:       logger,
		clientCache:  make(map[string]kubernetes.Interface),
		dynamicCache: make(map[string]dynamic.Interface),
	}
}

// GetClientset 获取 K8S clientset
// 通过 BCS Gateway 直连，无需先获取 kubeconfig
func (f *k8sClientFactory) GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error) {
	// 尝试从缓存获取
	f.mu.RLock()
	if client, ok := f.clientCache[clusterID]; ok {
		f.mu.RUnlock()
		return client, nil
	}
	f.mu.RUnlock()

	// 通过 BCS 客户端直接创建 K8s clientset
	clientset, err := f.bcsClient.K8sClient(clusterID)
	if err != nil {
		return nil, types.ErrClusterUnreachable(clusterID, fmt.Errorf("failed to create clientset: %w", err))
	}

	// 缓存客户端
	f.mu.Lock()
	f.clientCache[clusterID] = clientset
	f.mu.Unlock()

	f.logger.Debug("created clientset for cluster via BCS Gateway",
		zap.String("cluster_id", clusterID),
	)

	return clientset, nil
}

// GetDynamicClient 获取 K8S dynamic client
// 通过 BCS Gateway 直连，无需先获取 kubeconfig
func (f *k8sClientFactory) GetDynamicClient(ctx context.Context, clusterID string) (dynamic.Interface, error) {
	// 尝试从缓存获取
	f.mu.RLock()
	if client, ok := f.dynamicCache[clusterID]; ok {
		f.mu.RUnlock()
		return client, nil
	}
	f.mu.RUnlock()

	// 通过 BCS 客户端直接创建 dynamic client
	dynamicClient, err := f.bcsClient.DynamicClient(clusterID)
	if err != nil {
		return nil, types.ErrClusterUnreachable(clusterID, fmt.Errorf("failed to create dynamic client: %w", err))
	}

	// 缓存客户端
	f.mu.Lock()
	f.dynamicCache[clusterID] = dynamicClient
	f.mu.Unlock()

	f.logger.Debug("created dynamic client for cluster via BCS Gateway",
		zap.String("cluster_id", clusterID),
	)

	return dynamicClient, nil
}

// InvalidateCache 使指定集群的缓存失效
func (f *k8sClientFactory) InvalidateCache(clusterID string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.clientCache, clusterID)
	delete(f.dynamicCache, clusterID)

	f.logger.Debug("invalidated cache for cluster",
		zap.String("cluster_id", clusterID),
	)
}
