package tof

// Config ESB 组件接口配置。Endpoint 为 compapi 根地址，空则 NewClient 返回 nil。
type Config struct {
	Endpoint  string
	AppCode   string
	AppSecret string
}

// 组织架构类型
type orgStructureType int

const (
	ostBG orgStructureType = 6
)

// Organization 用户组织信息，供蓝盾创建项目使用。
type Organization struct {
	BgID      string
	BgName    string
	DeptID    string
	DeptName  string
	GroupID   string
	GroupName string
}

// StaffInfo 员工信息。
type StaffInfo struct {
	DeptID    string
	DeptName  string
	GroupID   string
	GroupName string
}

// DeptInfo 部门信息。
type DeptInfo struct {
	TypeID string
	ID     string
	Name   string
}
