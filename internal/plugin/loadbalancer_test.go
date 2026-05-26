// Package plugin provides package functionality.
package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// createTestInstance 创建测试用实例
func createTestInstance(id uint64, endpoint string, weight int) *model.PluginInstance {
	inst := &model.PluginInstance{
		PluginID: 1,
		Endpoint: endpoint,
		Weight:   weight,
		Status:   InstanceStatusActive,
		Health: model.PluginInstanceHealth{
			Status: HealthStatusHealthy,
		},
	}
	inst.ID = id
	return inst
}

// ===============================
// 加权轮询负载均衡器测试
// ===============================

func TestWeightedRoundRobin_Select_EmptyInstances(t *testing.T) {
	lb := NewWeightedRoundRobin()
	result := lb.Select(nil, "")
	assert.Nil(t, result)

	result = lb.Select([]*model.PluginInstance{}, "")
	assert.Nil(t, result)
}

func TestWeightedRoundRobin_Select_SingleInstance(t *testing.T) {
	lb := NewWeightedRoundRobin()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
	}

	result := lb.Select(instances, "")
	require.NotNil(t, result)
	assert.Equal(t, uint64(1), result.ID)
}

func TestWeightedRoundRobin_Select_EqualWeights(t *testing.T) {
	lb := NewWeightedRoundRobin()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
		createTestInstance(3, "localhost:8003", 100),
	}

	// 多次选择，统计分布
	counts := make(map[uint64]int)
	for i := 0; i < 30; i++ {
		result := lb.Select(instances, "")
		require.NotNil(t, result)
		counts[result.ID]++
	}

	// 每个实例应该被选中大约 10 次（允许一定误差）
	for _, count := range counts {
		assert.Equal(t, 10, count)
	}
}

func TestWeightedRoundRobin_Select_DifferentWeights(t *testing.T) {
	lb := NewWeightedRoundRobin()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 50),  // 权重 50
		createTestInstance(2, "localhost:8002", 100), // 权重 100
	}

	// 选择 30 次
	counts := make(map[uint64]int)
	for i := 0; i < 30; i++ {
		result := lb.Select(instances, "")
		require.NotNil(t, result)
		counts[result.ID]++
	}

	// ID=2 (权重100) 应该比 ID=1 (权重50) 被选中更多次
	assert.Greater(t, counts[uint64(2)], counts[uint64(1)])
}

func TestWeightedRoundRobin_Name(t *testing.T) {
	lb := NewWeightedRoundRobin()
	assert.Equal(t, LoadBalancerWeightedRoundRobin, lb.Name())
}

// ===============================
// 最小连接数负载均衡器测试
// ===============================

func TestLeastConnections_Select_EmptyInstances(t *testing.T) {
	lb := NewLeastConnections()
	result := lb.Select(nil, "")
	assert.Nil(t, result)
}

func TestLeastConnections_Select_SingleInstance(t *testing.T) {
	lb := NewLeastConnections()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
	}

	result := lb.Select(instances, "")
	require.NotNil(t, result)
	assert.Equal(t, uint64(1), result.ID)
}

func TestLeastConnections_Select_PrefersLeastConnections(t *testing.T) {
	lb := NewLeastConnections()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
		createTestInstance(3, "localhost:8003", 100),
	}

	// 模拟实例1有5个连接
	for i := 0; i < 5; i++ {
		lb.IncrConnections(1)
	}
	// 模拟实例2有3个连接
	for i := 0; i < 3; i++ {
		lb.IncrConnections(2)
	}
	// 实例3没有连接

	// 应该选择连接数最少的实例3
	result := lb.Select(instances, "")
	require.NotNil(t, result)
	assert.Equal(t, uint64(3), result.ID)
}

func TestLeastConnections_IncrDecrConnections(t *testing.T) {
	lb := NewLeastConnections()

	// 增加连接
	lb.IncrConnections(1)
	lb.IncrConnections(1)
	lb.IncrConnections(1)

	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
	}

	// 实例1有3个连接，应该选择实例2
	result := lb.Select(instances, "")
	require.NotNil(t, result)
	assert.Equal(t, uint64(2), result.ID)

	// 减少实例1的连接
	lb.DecrConnections(1)
	lb.DecrConnections(1)
	lb.DecrConnections(1)

	// 现在两个实例连接数相同，选择哪个都可以
	result = lb.Select(instances, "")
	require.NotNil(t, result)
}

func TestLeastConnections_Name(t *testing.T) {
	lb := NewLeastConnections()
	assert.Equal(t, LoadBalancerLeastConnections, lb.Name())
}

// ===============================
// 随机负载均衡器测试
// ===============================

func TestRandomBalancer_Select_EmptyInstances(t *testing.T) {
	lb := NewRandomBalancer()
	result := lb.Select(nil, "")
	assert.Nil(t, result)
}

func TestRandomBalancer_Select_SingleInstance(t *testing.T) {
	lb := NewRandomBalancer()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
	}

	result := lb.Select(instances, "")
	require.NotNil(t, result)
	assert.Equal(t, uint64(1), result.ID)
}

func TestRandomBalancer_Select_Distribution(t *testing.T) {
	lb := NewRandomBalancer()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
	}

	// 多次选择，验证分布
	counts := make(map[uint64]int)
	for i := 0; i < 1000; i++ {
		result := lb.Select(instances, "")
		require.NotNil(t, result)
		counts[result.ID]++
	}

	// 两个实例权重相同，选择次数应该大致相等
	assert.Greater(t, counts[uint64(1)], 300)
	assert.Greater(t, counts[uint64(2)], 300)
}

func TestRandomBalancer_Select_WeightedDistribution(t *testing.T) {
	lb := NewRandomBalancer()
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100), // 权重 100
		createTestInstance(2, "localhost:8002", 200), // 权重 200
	}

	counts := make(map[uint64]int)
	for i := 0; i < 3000; i++ {
		result := lb.Select(instances, "")
		require.NotNil(t, result)
		counts[result.ID]++
	}

	// 实例2的权重是实例1的2倍，选择次数应该大约是2倍
	ratio := float64(counts[uint64(2)]) / float64(counts[uint64(1)])
	assert.InDelta(t, 2.0, ratio, 0.3)
}

func TestRandomBalancer_Name(t *testing.T) {
	lb := NewRandomBalancer()
	assert.Equal(t, LoadBalancerRandom, lb.Name())
}

// ===============================
// 一致性哈希负载均衡器测试
// ===============================

func TestConsistentHash_Select_EmptyInstances(t *testing.T) {
	lb := NewConsistentHash(150)
	result := lb.Select(nil, "key")
	assert.Nil(t, result)
}

func TestConsistentHash_Select_SingleInstance(t *testing.T) {
	lb := NewConsistentHash(150)
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
	}

	result := lb.Select(instances, "any-key")
	require.NotNil(t, result)
	assert.Equal(t, uint64(1), result.ID)
}

func TestConsistentHash_Select_Consistency(t *testing.T) {
	lb := NewConsistentHash(150)
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
		createTestInstance(3, "localhost:8003", 100),
	}

	// 相同的 key 应该总是选择相同的实例
	key := "test-component-123"
	firstResult := lb.Select(instances, key)
	require.NotNil(t, firstResult)

	for i := 0; i < 100; i++ {
		result := lb.Select(instances, key)
		assert.Equal(t, firstResult.ID, result.ID)
	}
}

func TestConsistentHash_Select_DifferentKeys(t *testing.T) {
	lb := NewConsistentHash(150)
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
		createTestInstance(3, "localhost:8003", 100),
	}

	// 不同的 key 可能会选择不同的实例
	counts := make(map[uint64]int)
	for i := 0; i < 100; i++ {
		key := "component-" + string(rune('a'+i%26))
		result := lb.Select(instances, key)
		require.NotNil(t, result)
		counts[result.ID]++
	}

	// 所有实例都应该被选中
	assert.Greater(t, len(counts), 1)
}

func TestConsistentHash_Select_EmptyKey(t *testing.T) {
	lb := NewConsistentHash(150)
	instances := []*model.PluginInstance{
		createTestInstance(1, "localhost:8001", 100),
		createTestInstance(2, "localhost:8002", 100),
	}

	// 空 key 应该退化为随机选择
	result := lb.Select(instances, "")
	require.NotNil(t, result)
}

func TestConsistentHash_Name(t *testing.T) {
	lb := NewConsistentHash(150)
	assert.Equal(t, LoadBalancerConsistentHash, lb.Name())
}

// ===============================
// 负载均衡器工厂测试
// ===============================

func TestNewLoadBalancer_WeightedRoundRobin(t *testing.T) {
	lb := NewLoadBalancer(LoadBalancerWeightedRoundRobin)
	assert.NotNil(t, lb)
	assert.Equal(t, LoadBalancerWeightedRoundRobin, lb.Name())
}

func TestNewLoadBalancer_LeastConnections(t *testing.T) {
	lb := NewLoadBalancer(LoadBalancerLeastConnections)
	assert.NotNil(t, lb)
	assert.Equal(t, LoadBalancerLeastConnections, lb.Name())
}

func TestNewLoadBalancer_Random(t *testing.T) {
	lb := NewLoadBalancer(LoadBalancerRandom)
	assert.NotNil(t, lb)
	assert.Equal(t, LoadBalancerRandom, lb.Name())
}

func TestNewLoadBalancer_ConsistentHash(t *testing.T) {
	lb := NewLoadBalancer(LoadBalancerConsistentHash)
	assert.NotNil(t, lb)
	assert.Equal(t, LoadBalancerConsistentHash, lb.Name())
}

func TestNewLoadBalancer_Unknown_DefaultsToWeightedRoundRobin(t *testing.T) {
	lb := NewLoadBalancer("unknown_strategy")
	assert.NotNil(t, lb)
	assert.Equal(t, LoadBalancerWeightedRoundRobin, lb.Name())
}

// ===============================
// 辅助函数测试
// ===============================

func TestGcdTwo(t *testing.T) {
	assert.Equal(t, 1, gcdTwo(1, 1))
	assert.Equal(t, 2, gcdTwo(2, 4))
	assert.Equal(t, 5, gcdTwo(10, 15))
	assert.Equal(t, 1, gcdTwo(17, 13))
}

func TestGcdSlice(t *testing.T) {
	assert.Equal(t, 1, gcdSlice([]int{}))
	assert.Equal(t, 5, gcdSlice([]int{5}))
	assert.Equal(t, 5, gcdSlice([]int{10, 15, 25}))
	assert.Equal(t, 1, gcdSlice([]int{7, 11, 13}))
}

func TestMaxSlice(t *testing.T) {
	assert.Equal(t, 0, maxSlice([]int{}))
	assert.Equal(t, 5, maxSlice([]int{5}))
	assert.Equal(t, 25, maxSlice([]int{10, 15, 25}))
	assert.Equal(t, 13, maxSlice([]int{7, 11, 13}))
}
