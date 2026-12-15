package bcs

// CreateProjectRequest 新建容器项目的平台意图。edition 差异由门面内部消化。
type CreateProjectRequest struct {
	ProjectCode string
	ProjectName string
	Description string
	BkBizID     string
}

// UpdateProjectRequest 绑定 CC 业务并启用容器服务。kind / useBKRes 由客户端写死。
type UpdateProjectRequest struct {
	ProjectID string
	BkBizID   string
}

// Product 运营产品，蓝盾创建容器项目时写入 productId/productName。零值表示省略。
type Product struct {
	ID   string
	Name string
}

// SharedCluster BCS 共享集群。
type SharedCluster struct {
	ID       string
	Name     string
	Region   string
	Provider string
}

// Project BCS 容器项目。由 authorized_projects 的 JSON 映射而来。
type Project struct {
	// ID 项目 id, 如: 01234560123456e3acc1024d6bcs44b5
	ID string
	// Code 项目 code, 如: bcs
	Code string
	// Name 项目名称, 如: TKEx-IEG研发
	Name string
	// Kind 项目类型, 如: k8s/mesos
	// k8s 表示为 容器项目，如果为空则为蓝盾项目
	Kind        string
	Description string
	// BkBizID 项目关联的 cc 业务 id, 如: 100148
	BkBizID string
	// IsOffline 项目是否启用容器服务, 和 bcs 接口参数保持命名一致
	// true: 未启用, false: 启用
	IsOffline bool
}
