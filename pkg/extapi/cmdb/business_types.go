// Package cmdb provides package functionality.
package cmdb

// SearchBusinessesResult 业务搜索结果。
type SearchBusinessesResult struct {
	Count      int64
	Businesses []CMDBBusinessInfo
}

// CMDBBusinessInfo 蓝鲸 CMDB 业务信息。
type CMDBBusinessInfo struct {
	BkBizID           int64  `json:"bk_biz_id"`
	BkBizName         string `json:"bk_biz_name"`
	BkBizMaintainer   string `json:"bk_biz_maintainer"`
	BkBizProductor    string `json:"bk_biz_productor"`
	BkBizDeveloper    string `json:"bk_biz_developer"`
	BkBizTester       string `json:"bk_biz_tester"`
	TimeZone          string `json:"time_zone"`
	Language          string `json:"language"`
	BkSupplierAccount string `json:"bk_supplier_account"`
	CreateTime        string `json:"create_time"`
	LastTime          string `json:"last_time"`
	Default           int64  `json:"default"`
	Operator          string `json:"operator"`
	LifeCycle         string `json:"life_cycle"`
	BkCreatedAt       string `json:"bk_created_at"`
	BkUpdatedAt       string `json:"bk_updated_at"`
	BkCreatedBy       string `json:"bk_created_by"`
}
