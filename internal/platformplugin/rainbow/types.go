package rainbow

// CreateAppRequest is the Rainbow Admin API CreateAppReq body.
type CreateAppRequest struct {
	AppName         string `json:"app_name"`
	ProjectManagers string `json:"project_managers"`
	PullSwitch      string `json:"pull_switch"`
	Dept            string `json:"dept,omitempty"`
	Description     string `json:"description,omitempty"`
}

// CreateAppResponse is the Rainbow Admin API CreateAppReq response.
type CreateAppResponse struct {
	RetCode int      `json:"ret_code"`
	RetMsg  string   `json:"ret_msg"`
	AppInfo *AppInfo `json:"app_info,omitempty"`
}

// AppInfo is the app_info object in Rainbow Admin API responses.
type AppInfo struct {
	ID              int    `json:"id"`
	AppID           string `json:"app_id"`
	AppName         string `json:"app_name"`
	ProjectManagers string `json:"project_managers,omitempty"`
	Dept            string `json:"dept,omitempty"`
	Description     string `json:"description,omitempty"`
	Creator         string `json:"creator,omitempty"`
	CreateTime      string `json:"create_time,omitempty"`
	PullSwitch      string `json:"pull_switch,omitempty"`
	AppType         int    `json:"app_type,omitempty"`
	EnvSwitch       int    `json:"env_switch,omitempty"`
}

// AppID returns the created app_id from app_info.
func (r *CreateAppResponse) AppID() string {
	if r == nil || r.AppInfo == nil {
		return ""
	}
	return r.AppInfo.AppID
}

// OpType is the operation code for ChangeEnvInfo requests.
type OpType int

const (
	// OpTypeAdd creates an environment via ChangeEnvInfo.
	OpTypeAdd OpType = 1
	// RetCodeEnvNameExists is returned when env_name already exists under the app.
	RetCodeEnvNameExists = 1400
)

// ChangeEnvInfoRequest is the Rainbow Admin API ChangeEnvInfo body.
type ChangeEnvInfoRequest struct {
	AppID   string   `json:"app_id"`
	OpType  OpType   `json:"op_type"`
	EnvInfo *EnvInfo `json:"env_info"`
	User    string   `json:"user"`
}

// EnvType is the environment type for ChangeEnvInfo requests.
type EnvType string

const (
	// EnvTypeDevelopment is the Rainbow DEVELOPMENT environment type.
	EnvTypeDevelopment EnvType = "DEVELOPMENT"
	// EnvTypeTesting is the Rainbow TESTING environment type.
	EnvTypeTesting EnvType = "TESTING"
	// EnvTypeStaging is the Rainbow STAGING environment type.
	EnvTypeStaging EnvType = "STAGING"
	// EnvTypeProduction is the Rainbow PRODUCTION environment type.
	EnvTypeProduction EnvType = "PRODUCTION"
)

// EnvInfo carries environment fields for ChangeEnvInfo.
type EnvInfo struct {
	EnvName string  `json:"env_name"`
	EnvType EnvType `json:"env_type"`
	EnvDesc string  `json:"env_desc,omitempty"`
}

// ChangeEnvInfoResponse is the Rainbow Admin API ChangeEnvInfo response.
type ChangeEnvInfoResponse struct {
	RetCode int    `json:"ret_code"`
	RetMsg  string `json:"ret_msg"`
}

// QueryDeptListRequest is the Rainbow Admin API QueryDeptListReq body.
type QueryDeptListRequest struct {
	User string `json:"user"`
}

// DeptInfo is a department entry in QueryDeptListReq response.
type DeptInfo struct {
	DeptName string `json:"dept_name"`
	DeptID   int    `json:"dept_id"`
}

// QueryDeptListResponse is the Rainbow Admin API QueryDeptListReq response.
type QueryDeptListResponse struct {
	RetCode  int        `json:"ret_code"`
	RetMsg   string     `json:"ret_msg"`
	DeptList []DeptInfo `json:"dept_list"`
}

// FirstDeptName returns dept_list[0].dept_name, or empty string if unavailable.
func (r *QueryDeptListResponse) FirstDeptName() string {
	if r == nil || len(r.DeptList) == 0 {
		return ""
	}
	return r.DeptList[0].DeptName
}
