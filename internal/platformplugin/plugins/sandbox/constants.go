package sandbox

import "time"

// 交付与回收的模式、阶段和 Agent 状态，持久化在实例注解中。
const (
	modeDeliver = "deliver"
	modeRecycle = "recycle"
	modeDelete  = "delete"

	stageWaitingPod      = "WaitingPod"
	stageRegisteringCMDB = "RegisteringCMDB"
	stageWaitingBKCC     = "WaitingBKCC"
	stageInstalling      = "InstallingAgent"
	stageReady           = "Ready"
	stageSopsFailed      = "SopsFailed"

	stageRemovingAsset      = "RemovingAsset"
	stageWaitingBKCCRemoval = "WaitingBKCCRemoval"
	stageDeletingCR         = "DeletingCR"

	// 重置根盘：先注销旧资产，再删除实例（平台 finalizer 保留 CR 作为进度载体）、删除根盘 PVC，最后同名重建。
	modeReset              = "reset"
	stageDeletingInstance  = "DeletingInstance"
	stageDeletingRootDisk  = "DeletingRootDisk"
	phaseResettingRootDisk = "ResettingRootDisk"
	phaseExpandingDisks    = "ExpandingDisks"
	phaseRestarting        = "Restarting"

	agentPending    = "pending"
	agentInstalling = "installing"
	agentInstalled  = "installed"
	agentFailed     = "failed"
)

// 重置根盘与静态 IP 策略使用的注解与 finalizer。
const (
	// retentionRetain / retentionDelete SandboxInstance spec.retention 的取值。
	retentionRetain = "Retain"
	retentionDelete = "Delete"
	// ipClaimPolicyImmediate TKE VpcIPClaim 随 Pod 删除即时释放 IP 的策略值。
	ipClaimPolicyImmediate = "Immediate"
	// annotationRootImage 当前根盘初始化所用镜像。
	annotationRootImage = "bkenv.tencent.com/root-image"
	// finalizerRootReset 删除旧实例时保留 CR，直到根盘 PVC 删除完毕、可同名重建。
	finalizerRootReset = "bkenv.tencent.com/root-reset"
)

// maxSopsRetries 标准运维任务节点失败后在原任务上自动重试的最大次数。
const maxSopsRetries = 3

// sopsStatusCacheTTL 标准运维 get_task_status 服务端缓存窗口（10s）加安全余量。
// 调用 operate_node 重试节点后，在该窗口内若状态查询仍返回重试前的同一失败节点快照，视为命中缓存等待下一轮轮询。
const sopsStatusCacheTTL = 15 * time.Second
