// Package cmdb provides package functionality.
package cmdb

import "time"

// CMDBConfig 客户端配置（与 pkg/config.CMDBConfig 字段一致）
type CMDBConfig struct {
	APIURL  string
	AppID   string
	AppKey  string
	Timeout time.Duration
}

// ScrollRequest CMDB 游标查询请求体。
// ScrollID 首屏固定传 "0"，翻页时传 CMDB 返回的 scrollId。
type ScrollRequest struct {
	Condition    interface{} `json:"condition"`
	ResultColumn []string    `json:"resultColumn"`
	ScrollID     string      `json:"scrollId"`
	Size         int         `json:"size"`
}

// ConditionField 条件字段（operator + value）
type ConditionField struct {
	Operator string      `json:"operator"`
	Value    interface{} `json:"value"`
}

// OperationProductFilter 运营产品查询过滤（与 CMDB queryProductInfo 查询范围一致）。
type OperationProductFilter struct {
	OperationProductName         string
	BusinessGroupName            string
	BusinessDepartmentName       string
	BusinessGroupID              string
	InitialOperationDepartmentID string
}

// BusinessGroup 事业群
type BusinessGroup struct {
	ID   string
	Name string
}

// BusinessDepartment 业务部门
type BusinessDepartment struct {
	ID   string
	Name string
}

// OperationProduct 运营产品（queryProductInfo 全部返回字段）
type OperationProduct struct {
	OperationProductID             string
	OperationProductName           string
	BusinessGroupID                string
	BusinessGroupName              string
	BusinessDepartmentID           string
	BusinessDepartmentName         string
	PlanProductID                  string
	PlanProductName                string
	InitialOperationDepartmentID   string
	InitialOperationDepartmentName string
	VirtualBusinessGroupID         string
	VirtualBusinessGroupName       string
	IsVirtualDepartment            string
	IsAbandon                      string
	VirtualDepartmentID            string
	VirtualDepartmentName          string
}

// BusinessLevel1Filter 一级业务查询（与 CMDB queryBusinessLevel1DetailInfo 查询列一致）
type BusinessLevel1Filter struct {
	BusinessDepartmentIDs         []string
	BusinessDepartmentNames       []string
	BusinessLevel1IDs             []string
	BusinessLevel1Names           []string
	InitialOperationDepartmentIDs []string
}

// BusinessLevel1 一级业务（queryBusinessLevel1DetailInfo 全部返回字段）
type BusinessLevel1 struct {
	ID                             string
	Name                           string
	UID                            string
	Operator                       string
	BusinessDepartmentID           string
	BusinessDepartmentName         string
	BusinessLevel1Path             string
	BusinessLevel1PathKV           string
	InitialOperationDepartmentID   string
	InitialOperationDepartmentName string
	OperationProductID             string
	OperationProductName           string
	PlanProductID                  string
	PlanProductName                string
	VirtualDepartmentID            string
}

// BusinessLevel2Filter 二级业务查询（与 CMDB queryBusinessLevel2DetailInfo 查询范围一致）
type BusinessLevel2Filter struct {
	BusinessDepartmentIDs         []string
	BusinessLevel1IDs             []string
	BusinessLevel1Names           []string
	BusinessLevel2IDs             []string
	BusinessLevel2Names           []string
	InitialOperationDepartmentIDs []string
}

// BusinessLevel2 二级业务（queryBusinessLevel2DetailInfo 全部返回字段）
type BusinessLevel2 struct {
	ID                             string
	Name                           string
	UID                            string
	Operator                       string
	BusinessLevel1ID               string
	BusinessLevel1Name             string
	BusinessLevel1Operator         string
	BusinessLevel1Path             string
	BusinessLevel1PathKV           string
	BusinessLevel2Path             string
	BusinessLevel2PathKV           string
	BusinessDepartmentID           string
	BusinessDepartmentName         string
	InitialOperationDepartmentID   string
	InitialOperationDepartmentName string
	OperationProductID             string
	OperationProductName           string
	PlanProductID                  string
	PlanProductName                string
	VirtualDepartmentID            string
	VirtualDepartmentName          string
	BusinessLevel1UID              string
}
