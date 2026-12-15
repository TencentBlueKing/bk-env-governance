package cvm

// CVMRawConfig 存储在组件实例中的运行时状态
type CVMRawConfig struct {
	// Create 阶段写入
	OrderID     int    `json:"order_id,omitempty"`
	OrderStatus string `json:"order_status,omitempty"`
	BkBizID     string `json:"bk_biz_id,omitempty"`

	// Get 阶段（申领 completed 后）写入
	AssetIDs []string `json:"asset_ids,omitempty"`
	IPs      []string `json:"ips,omitempty"`

	// Delete 阶段写入
	RecycleOrderID     int    `json:"recycle_order_id,omitempty"`
	RecycleOrderStatus string `json:"recycle_order_status,omitempty"`
}
