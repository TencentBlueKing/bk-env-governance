// Package plugin provides package functionality.
package plugin

import (
	"hash/crc32"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// LoadBalancer 定义负载均衡器接口
type LoadBalancer interface {
	// Select 从可用实例中选择一个
	// instances: 可用的实例列表
	// key: 可选的路由键（用于一致性哈希）
	Select(instances []*model.PluginInstance, key string) *model.PluginInstance
	// Name 返回负载均衡策略名称
	Name() string
}

// ===============================
// 加权轮询负载均衡器
// ===============================

// WeightedRoundRobin 实现加权轮询负载均衡
type WeightedRoundRobin struct {
	mu       sync.Mutex
	current  int
	gcd      int
	maxW     int
	currentW int
}

// NewWeightedRoundRobin 创建加权轮询负载均衡器
func NewWeightedRoundRobin() *WeightedRoundRobin {
	return &WeightedRoundRobin{}
}

// Name 返回策略名称
func (w *WeightedRoundRobin) Name() string {
	return LoadBalancerWeightedRoundRobin
}

// Select 使用加权轮询选择实例
func (w *WeightedRoundRobin) Select(instances []*model.PluginInstance, _ string) *model.PluginInstance {
	if len(instances) == 0 {
		return nil
	}
	if len(instances) == 1 {
		return instances[0]
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	// 计算 GCD 和最大权重
	weights := make([]int, len(instances))
	for i, inst := range instances {
		weights[i] = int(inst.Weight)
		if weights[i] <= 0 {
			weights[i] = 1
		}
	}

	gcd := gcdSlice(weights)
	maxW := maxSlice(weights)

	// 检查是否需要重置
	if w.gcd != gcd || w.maxW != maxW {
		w.gcd = gcd
		w.maxW = maxW
		w.current = -1
		w.currentW = 0
	}

	n := len(instances)
	for {
		w.current = (w.current + 1) % n
		if w.current == 0 {
			w.currentW = w.currentW - w.gcd
			if w.currentW <= 0 {
				w.currentW = w.maxW
			}
		}
		if int(instances[w.current].Weight) >= w.currentW {
			return instances[w.current]
		}
	}
}

// ===============================
// 最小连接数负载均衡器
// ===============================

// LeastConnections 实现最小连接数负载均衡
type LeastConnections struct {
	connections sync.Map // map[uint64]*int64 - 实例ID -> 连接数
}

// NewLeastConnections 创建最小连接数负载均衡器
func NewLeastConnections() *LeastConnections {
	return &LeastConnections{}
}

// Name 返回策略名称
func (l *LeastConnections) Name() string {
	return LoadBalancerLeastConnections
}

// Select 选择连接数最少的实例
func (l *LeastConnections) Select(instances []*model.PluginInstance, _ string) *model.PluginInstance {
	if len(instances) == 0 {
		return nil
	}
	if len(instances) == 1 {
		return instances[0]
	}

	var selected *model.PluginInstance
	var minConn int64 = -1

	for _, inst := range instances {
		conn := l.getConnections(inst.ID)
		// 考虑权重：有效连接数 = 实际连接数 / 权重
		weight := inst.Weight
		if weight <= 0 {
			weight = 1
		}
		effectiveConn := conn * 100 / int64(weight) // 乘100避免整数除法精度问题

		if minConn < 0 || effectiveConn < minConn {
			minConn = effectiveConn
			selected = inst
		}
	}

	return selected
}

// IncrConnections 增加实例连接数
func (l *LeastConnections) IncrConnections(instanceID uint64) {
	v, _ := l.connections.LoadOrStore(instanceID, new(int64))
	atomic.AddInt64(v.(*int64), 1)
}

// DecrConnections 减少实例连接数
func (l *LeastConnections) DecrConnections(instanceID uint64) {
	if v, ok := l.connections.Load(instanceID); ok {
		atomic.AddInt64(v.(*int64), -1)
	}
}

func (l *LeastConnections) getConnections(instanceID uint64) int64 {
	if v, ok := l.connections.Load(instanceID); ok {
		return atomic.LoadInt64(v.(*int64))
	}
	return 0
}

// ===============================
// 随机负载均衡器
// ===============================

// RandomBalancer 实现加权随机负载均衡
type RandomBalancer struct {
	rnd *rand.Rand
	mu  sync.Mutex
}

// NewRandomBalancer 创建加权随机负载均衡器
func NewRandomBalancer() *RandomBalancer {
	return &RandomBalancer{
		rnd: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Name 返回策略名称
func (r *RandomBalancer) Name() string {
	return LoadBalancerRandom
}

// Select 使用加权随机选择实例
func (r *RandomBalancer) Select(instances []*model.PluginInstance, _ string) *model.PluginInstance {
	if len(instances) == 0 {
		return nil
	}
	if len(instances) == 1 {
		return instances[0]
	}

	// 计算总权重
	var totalWeight int64
	for _, inst := range instances {
		weight := inst.Weight
		if weight <= 0 {
			weight = 1
		}
		totalWeight += int64(weight)
	}

	// 加权随机选择
	r.mu.Lock()
	randWeight := r.rnd.Int63n(totalWeight)
	r.mu.Unlock()

	var cumWeight int64
	for _, inst := range instances {
		weight := inst.Weight
		if weight <= 0 {
			weight = 1
		}
		cumWeight += int64(weight)
		if randWeight < cumWeight {
			return inst
		}
	}

	return instances[len(instances)-1]
}

// ===============================
// 一致性哈希负载均衡器
// ===============================

// ConsistentHash 实现一致性哈希负载均衡
type ConsistentHash struct {
	replicas int // 每个节点的虚拟节点数
}

// NewConsistentHash 创建一致性哈希负载均衡器
func NewConsistentHash(replicas int) *ConsistentHash {
	if replicas <= 0 {
		replicas = 150 // 默认虚拟节点数
	}
	return &ConsistentHash{
		replicas: replicas,
	}
}

// Name 返回策略名称
func (c *ConsistentHash) Name() string {
	return LoadBalancerConsistentHash
}

// Select 使用一致性哈希选择实例
func (c *ConsistentHash) Select(instances []*model.PluginInstance, key string) *model.PluginInstance {
	if len(instances) == 0 {
		return nil
	}
	if len(instances) == 1 {
		return instances[0]
	}

	// 如果没有指定 key，退化为随机选择
	if key == "" {
		return instances[rand.Intn(len(instances))]
	}

	// 构建哈希环
	var ring []virtualNode

	for _, inst := range instances {
		// 根据权重调整虚拟节点数
		weight := inst.Weight
		if weight <= 0 {
			weight = 1
		}
		nodeReplicas := c.replicas * int(weight) / 100
		if nodeReplicas < 1 {
			nodeReplicas = 1
		}

		for i := 0; i < nodeReplicas; i++ {
			vKey := hashKey(inst.Endpoint, i)
			ring = append(ring, virtualNode{
				hash:     vKey,
				instance: inst,
			})
		}
	}

	// 按哈希值排序
	sortVirtualNodes(ring)

	// 查找 key 对应的节点
	keyHash := crc32.ChecksumIEEE([]byte(key))
	idx := binarySearch(ring, keyHash)

	return ring[idx].instance
}

// ===============================
// 负载均衡器工厂
// ===============================

// NewLoadBalancer 根据策略名称创建负载均衡器
func NewLoadBalancer(strategy string) LoadBalancer {
	switch strategy {
	case LoadBalancerWeightedRoundRobin:
		return NewWeightedRoundRobin()
	case LoadBalancerLeastConnections:
		return NewLeastConnections()
	case LoadBalancerRandom:
		return NewRandomBalancer()
	case LoadBalancerConsistentHash:
		return NewConsistentHash(150)
	default:
		// 默认使用加权轮询
		return NewWeightedRoundRobin()
	}
}

// ===============================
// 辅助函数
// ===============================

// gcdTwo 计算两个数的最大公约数
func gcdTwo(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// gcdSlice 计算切片中所有数的最大公约数
func gcdSlice(nums []int) int {
	if len(nums) == 0 {
		return 1
	}
	result := nums[0]
	for i := 1; i < len(nums); i++ {
		result = gcdTwo(result, nums[i])
	}
	if result == 0 {
		return 1
	}
	return result
}

// maxSlice 返回切片中的最大值
func maxSlice(nums []int) int {
	if len(nums) == 0 {
		return 0
	}
	result := nums[0]
	for i := 1; i < len(nums); i++ {
		if nums[i] > result {
			result = nums[i]
		}
	}
	return result
}

// hashKey 计算虚拟节点哈希值
func hashKey(endpoint string, replica int) uint32 {
	key := []byte(endpoint)
	key = append(key, byte(replica>>24), byte(replica>>16), byte(replica>>8), byte(replica))
	return crc32.ChecksumIEEE(key)
}

// virtualNode 一致性哈希的虚拟节点
type virtualNode struct {
	hash     uint32
	instance *model.PluginInstance
}

// sortVirtualNodes 对虚拟节点按哈希值排序（简单插入排序）
func sortVirtualNodes(nodes []virtualNode) {
	for i := 1; i < len(nodes); i++ {
		j := i
		for j > 0 && nodes[j].hash < nodes[j-1].hash {
			nodes[j], nodes[j-1] = nodes[j-1], nodes[j]
			j--
		}
	}
}

// binarySearch 二分查找第一个 >= keyHash 的节点
func binarySearch(ring []virtualNode, keyHash uint32) int {
	lo, hi := 0, len(ring)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if ring[mid].hash < keyHash {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo >= len(ring) {
		lo = 0 // 环形查找
	}
	return lo
}
