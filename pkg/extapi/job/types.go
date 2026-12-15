package job

// 作业与步骤状态（JOB run_status）。
const (
	StatusPending          = 1
	StatusRunning          = 2
	StatusSuccess          = 3
	StatusFailed           = 4
	StatusSkipped          = 5
	StatusIgnoreError      = 6
	StatusWaitingUser      = 7
	StatusTerminated       = 8
	StatusAbnormal         = 9
	StatusForceStopping    = 10
	StatusForceStopSuccess = 11
	StatusForceStopFailed  = 12
)

// HostStatusSuccess 主机任务执行成功；其余终态均视为失败。
const HostStatusSuccess = 9

// 主机任务超时类状态。
const (
	HostStatusTaskTimeout   = 13
	HostStatusScriptTimeout = 102
	HostStatusFileTimeout   = 303
)

// hostStatusTexts 主机任务状态说明（JOB step_ip_result.status）。
var hostStatusTexts = map[int]string{
	0: "未知错误", 1: "Agent 异常", 2: "无效的执行对象", 3: "上次已成功", 5: "等待执行", 7: "正在执行",
	9: "执行成功", 11: "执行失败", 12: "任务下发失败", 13: "任务超时", 15: "任务日志错误",
	16: "GSE 脚本日志超时", 17: "GSE 文件日志超时", 18: "Agent 未安装",
	101: "脚本执行失败", 102: "脚本执行超时", 103: "脚本执行被终止", 104: "脚本返回码非零",
	202: "文件传输失败", 203: "源文件不存在", 301: "文件任务系统错误", 303: "文件任务超时",
	310: "Agent 异常", 311: "用户不存在", 312: "用户密码错误", 320: "文件获取失败", 321: "文件超出限制",
	329: "文件传输错误", 399: "任务执行出错", 403: "任务强制终止成功", 404: "任务强制终止失败",
}

// HostStatusText 主机任务状态的中文说明；未收录的状态返回「未知状态」。
func HostStatusText(status int) string {
	if s, ok := hostStatusTexts[status]; ok {
		return s
	}
	return "未知状态"
}

// Host 目标主机：HostID 大于 0 时按 bk_host_id 寻址，否则按 {bk_cloud_id, ip}。
type Host struct {
	HostID  int64
	CloudID int64
	IP      string
}

// ScriptRequest fast_execute_script 请求：Script 为明文，由客户端 base64 编码。
type ScriptRequest struct {
	BizID    int64
	TaskName string
	Script   string
	Timeout  int
	Account  string
	Hosts    []Host
}

// FileSource 分发源：FileSourceCode 非空时为 JOB 文件源（如 bkrepo），否则为源主机 Server 上的文件。
type FileSource struct {
	FileSourceCode string
	Server         *Host
	Account        string
	Path           string
}

// TransferRequest fast_transfer_file 请求。
type TransferRequest struct {
	BizID      int64
	TaskName   string
	Timeout    int
	Account    string
	TargetPath string
	Source     FileSource
	Hosts      []Host
}

// ConfigFile push_config_file 的单个文件：Content 为明文，由客户端 base64 编码。
type ConfigFile struct {
	Name    string
	Content []byte
}

// PushConfigRequest push_config_file 请求：同一目标目录下的一组文件。
type PushConfigRequest struct {
	BizID      int64
	TaskName   string
	Account    string
	TargetPath string
	Files      []ConfigFile
	Hosts      []Host
}

// JobInstance 已提交的作业实例。
type JobInstance struct {
	JobInstanceID  int64
	Name           string
	StepInstanceID int64
	Status         int
	CreateTime     int64
}

// HostResult 单台主机在步骤中的执行结果。
type HostResult struct {
	HostID   int64
	CloudID  int64
	IP       string
	Status   int
	ExitCode int
}

// Succeeded 主机是否执行成功。
func (r HostResult) Succeeded() bool { return r.Status == HostStatusSuccess }

// TimedOut 主机任务是否因超时结束。
func (r HostResult) TimedOut() bool {
	switch r.Status {
	case HostStatusTaskTimeout, HostStatusScriptTimeout, HostStatusFileTimeout:
		return true
	}
	return false
}

// StepStatus 作业内单个步骤的状态。
type StepStatus struct {
	StepInstanceID int64
	Status         int
	Hosts          []HostResult
}

// InstanceStatus get_job_instance_status 结果。
type InstanceStatus struct {
	Finished bool
	Status   int
	Steps    []StepStatus
}

// Succeeded 作业是否已结束且成功。
func (s *InstanceStatus) Succeeded() bool { return s.Finished && s.Status == StatusSuccess }

// HostLog 单台主机的脚本输出。
type HostLog struct {
	HostID  int64
	CloudID int64
	IP      string
	Content string
}

// ListRequest get_job_instance_list 请求：按作业名查询时间窗口内的实例（毫秒时间戳）。
type ListRequest struct {
	BizID     int64
	Name      string
	StartTime int64
	EndTime   int64
}
