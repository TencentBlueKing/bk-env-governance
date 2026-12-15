package bkci

// Organization 蓝盾创建所需的组织字段。空则省略。
type Organization struct {
	BgID     string
	BgName   string
	DeptID   string
	DeptName string
}

// CreateProjectRequest 创建蓝盾项目。projectType 由客户端填入。
// 运营产品与组织仅在字段非空时写入请求体，不接受 CC 业务 ID。
type CreateProjectRequest struct {
	ProjectName  string
	EnglishName  string
	Description  string
	ProductID    string
	ProductName  string
	Organization *Organization
}
