/**
 * Auto-generated TypeScript type definitions
 * Generated from proto files
 * DO NOT EDIT MANUALLY
 */

// Well-known types
export namespace google {
  export namespace protobuf {
    /** Empty message (equivalent to void) */
    export interface Empty {}
  }
}

// ========================================
// Enums
// ========================================

/** 画布操作类型 */
export enum CanvasOperation {
  CANVAS_OPERATION_UNSPECIFIED = 0,
  /** 新增 */
  CANVAS_OPERATION_CREATE = 1,
  /** 更新 */
  CANVAS_OPERATION_UPDATE = 2,
  /** 删除 */
  CANVAS_OPERATION_DELETE = 3,
  /** 未变更 */
  CANVAS_OPERATION_UNCHANGED = 4,
}

// ========================================
// Message Interfaces
// ========================================

/** 环境 */
export interface Environment {
  /** 环境ID */
  id?: string;
  /** 环境业务ID */
  environmentId?: string;
  /** 空间ID */
  spaceId?: string;
  /** 环境名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 环境类型：blank/template/cloned */
  type?: string;
  /** 环境状态 */
  status?: string;
  /** 来源模板ID */
  templateId?: string;
  /** 模板版本 */
  templateVersion?: string;
  /** 克隆来源环境ID */
  sourceEnvId?: string;
  /** 环境配置 */
  config?: EnvironmentConfig;
  /** 组件列表快照 */
  components?: EnvironmentComponent[];
  /** 统计信息 */
  statistics?: EnvironmentStatistics;
  /** 标签 */
  labels?: Record<string, string>;
  /** 注解 */
  annotations?: Record<string, string>;
  /** 元数据 */
  metadata?: EnvironmentMetadata;
  /** 创建者 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** 当前活跃的任务列表 */
  activeTasks?: ActiveTask[];
}

/** 环境关联的活跃任务 */
export interface ActiveTask {
  /** 任务ID */
  taskId?: string;
  /** 任务类型："delete" | "sync" */
  taskType?: string;
}

/** 环境配置 */
export interface EnvironmentConfig {
  /** K8S Namespace */
  namespace?: string;
  /** 集群ID */
  clusterId?: string;
  /** 地域 */
  region?: string;
  /** 资源配额 */
  resourceQuota?: ResourceQuota;
}

/** 资源配额 */
export interface ResourceQuota {
  /** CPU上限 */
  maxCpu?: string;
  /** 内存上限 */
  maxMemory?: string;
  /** 存储上限 */
  maxStorage?: string;
  /** 最大组件数 */
  maxComponents?: number;
}

/** 环境组件（快照） */
export interface EnvironmentComponent {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  name?: string;
  /** 组件分类 */
  category?: string;
  /** 组件状态 */
  status?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 显示名称 */
  displayName?: string;
  /** 模板ID */
  templateId?: string;
  /** 组件提供者（system/DBM/Tencent） */
  provider?: string;
  /** 组件类型 */
  componentType?: string;
  /** 组件引用别名 */
  componentRef?: string;
  /** 组件描述 */
  description?: string;
  /** 草稿状态字段 是否有待部署变更 */
  hasPendingChanges?: boolean;
  /** 变更类型：config_update/add/remove */
  pendingChangeType?: string;
  /** 最后编辑时间 */
  lastEditedAt?: Date;
  /** 最后编辑人 */
  lastEditedBy?: string;
}

/** 环境统计 */
export interface EnvironmentStatistics {
  /** 组件总数 */
  totalComponents?: number;
  /** 运行中组件数 */
  runningComponents?: number;
  /** 失败组件数 */
  failedComponents?: number;
  /** 健康评分 */
  healthScore?: number;
}

/** 环境元数据 */
export interface EnvironmentMetadata {
  /** 上次部署时间 */
  lastDeployedAt?: Date;
  /** 上次部署者 */
  lastDeployedBy?: string;
  /** 部署次数 */
  deployCount?: number;
}

/** 环境模板 */
export interface EnvironmentTemplate {
  /** 模板ID */
  id?: string;
  /** 模板业务ID */
  templateId?: string;
  /** 空间ID */
  spaceId?: string;
  /** 模板名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 版本号 */
  version?: string;
  /** 分类 */
  category?: string;
  /** 图标URL */
  icon?: string;
  /** 模板状态 */
  status?: string;
  /** 是否启用 */
  enabled?: boolean;
  /** 配置Schema */
  configSchema?: Record<string, any>;
  /** 默认配置 */
  defaultConfig?: Record<string, any>;
  /** 组件定义 */
  components?: TemplateComponent[];
  /** 变量定义 */
  variables?: TemplateVariable[];
  /** 标签列表 */
  tags?: string[];
  /** 元数据 */
  metadata?: TemplateMetadata;
  /** 使用次数 */
  usageCount?: number;
  /** 创建者 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
}

/** 模板组件定义 */
export interface TemplateComponent {
  /** 引用名 */
  refName?: string;
  /** 组件模板ID */
  templateId?: string;
  /** 组件模板版本 */
  templateVersion?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 分类 */
  category?: string;
  /** 是否必需 */
  required?: boolean;
  /** 默认值 */
  defaultValues?: Record<string, any>;
  /** 可覆盖参数 */
  valueOverrides?: Record<string, any>;
  /** 依赖关系 */
  dependencies?: ComponentDependency[];
}

/** 组件依赖定义 */
export interface ComponentDependency {
  /** 依赖的组件引用名 */
  refName?: string;
  /** 输出到输入映射 */
  mapping?: Record<string, string>;
  /** 是否必需依赖 */
  required?: boolean;
}

/** 模板变量定义 */
export interface TemplateVariable {
  /** 变量名 */
  name?: string;
  /** 描述 */
  description?: string;
  /** 类型 */
  type?: string;
  /** 默认值 */
  defaultValue?: string;
  /** 是否必填 */
  required?: boolean;
  /** 是否敏感 */
  sensitive?: boolean;
}

/** 模板元数据 */
export interface TemplateMetadata {
  /** 作者 */
  author?: string;
  /** 仓库地址 */
  repository?: string;
  /** 文档地址 */
  documentation?: string;
}

/** 环境拓扑 */
export interface EnvironmentTopology {
  /** 环境ID */
  environmentId?: string;
  /** 拓扑节点 */
  nodes?: TopologyNode[];
  /** 拓扑边 */
  edges?: TopologyEdge[];
  /** 拓扑层级 */
  levels?: TopologyLevel[];
}

/** 拓扑节点 */
export interface TopologyNode {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  name?: string;
  /** 分类 */
  category?: string;
  /** 状态 */
  status?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 层级 */
  level?: number;
}

/** 拓扑边 */
export interface TopologyEdge {
  /** 源组件ID */
  fromComponentId?: string;
  /** 目标组件ID */
  toComponentId?: string;
  /** 是否必需依赖 */
  required?: boolean;
}

/** 拓扑层级 */
export interface TopologyLevel {
  /** 层级 */
  level?: number;
  /** 该层级的组件ID列表 */
  componentIds?: string[];
}

/** 创建环境请求 */
export interface CreateEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 环境配置（可选） */
  config?: EnvironmentConfig;
  /** 标签（可选） */
  labels?: Record<string, string>;
}

/** 创建环境响应 */
export interface CreateEnvironmentResponse {
  /** 创建的环境 */
  environment?: Environment;
  /** 关联任务ID */
  taskId?: string;
}

/** 基于模板创建环境请求 */
export interface CreateEnvironmentFromTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 模板版本（可选） */
  templateVersion?: string;
  /** 环境配置覆盖（可选） */
  config?: EnvironmentConfig;
  /** 变量值（可选） */
  variables?: Record<string, string>;
  /** 组件配置覆盖 */
  componentOverrides?: Record<string, Record<string, any>>;
  /** 标签（可选） */
  labels?: Record<string, string>;
  /** 是否自动部署 */
  autoDeploy?: boolean;
}

/** 克隆环境请求 */
export interface CloneEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 源环境ID（必填） */
  sourceEnvId?: string;
  /** 新环境名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 环境配置覆盖（可选） */
  config?: EnvironmentConfig;
  /** 标签（可选） */
  labels?: Record<string, string>;
  /** 是否克隆数据 */
  cloneData?: boolean;
  /** 是否自动部署 */
  autoDeploy?: boolean;
}

/** 获取环境请求 */
export interface GetEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 是否包含组件详情 */
  includeComponents?: boolean;
  /** 是否包含拓扑信息 */
  includeTopology?: boolean;
}

/** 获取环境响应 */
export interface GetEnvironmentResponse {
  /** 环境信息 */
  environment?: Environment;
  /** 拓扑信息（可选） */
  topology?: EnvironmentTopology;
}

/** 更新环境请求 */
export interface UpdateEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 环境配置（可选） */
  config?: EnvironmentConfig;
  /** 标签（可选） */
  labels?: Record<string, string>;
  /** 注解（可选） */
  annotations?: Record<string, string>;
}

/** 更新环境响应 */
export interface UpdateEnvironmentResponse {
  /** 更新后的环境 */
  environment?: Environment;
}

/** 删除环境请求 */
export interface DeleteEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 是否强制删除 */
  force?: boolean;
}

/** 查询环境列表请求 */
export interface ListEnvironmentsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 状态过滤 */
  status?: string;
  /** 类型过滤 */
  type?: string;
  /** 模板ID过滤 */
  templateId?: string;
  /** 标签过滤 */
  labels?: Record<string, string>;
  /** 关键词搜索 */
  keyword?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
  /** 排序字段 */
  sortBy?: string;
  /** 排序方向 */
  sortOrder?: string;
}

/** 查询环境列表响应 */
export interface ListEnvironmentsResponse {
  /** 环境列表 */
  environments?: Environment[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 组件配置变更 */
export interface ComponentChange {
  /** 组件ID（必填） */
  componentId?: string;
  /** 新的输入配置（必填） */
  inputConfig?: Record<string, any>;
}

/** 配置差异项 */
export interface ConfigDiffItem {
  /** 字段路径（如 resources.cpu） */
  field?: string;
  /** 原值 */
  oldValue?: string;
  /** 新值 */
  newValue?: string;
  /** 变更类型：added/removed/modified */
  changeType?: string;
}

/** 获取环境待部署变更请求 */
export interface GetPendingChangesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 获取环境待部署变更响应 */
export interface GetPendingChangesResponse {
  /** 是否有待部署变更 */
  hasPendingChanges?: boolean;
  /** 待部署变更数量 */
  pendingCount?: number;
  /** 变更列表 */
  changes?: ComponentPendingChange[];
}

/** 组件待部署变更详情 */
export interface ComponentPendingChange {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 组件分类 */
  category?: string;
  /** 变更类型：config_update/add/remove */
  pendingChangeType?: string;
  /** 当前配置（已部署） */
  currentConfig?: Record<string, any>;
  /** 期望配置（草稿） */
  desiredConfig?: Record<string, any>;
  /** 配置差异列表 */
  diff?: ConfigDiffItem[];
  /** 最后编辑人 */
  lastEditedBy?: string;
  /** 最后编辑时间 */
  lastEditedAt?: Date;
}

/** 丢弃配置草稿请求 */
export interface DiscardConfigDraftRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 组件ID列表（可选，为空则丢弃全部） */
  componentIds?: string[];
}

/** 丢弃配置草稿响应 */
export interface DiscardConfigDraftResponse {
  /** 已丢弃的组件ID列表 */
  discardedComponentIds?: string[];
  /** 丢弃数量 */
  discardedCount?: number;
}

/** 组件变更预览 */
export interface ComponentChangePreview {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 组件分类 */
  category?: string;
  /** 配置差异列表 */
  diff?: ConfigDiffItem[];
}

/** 部署层级 */
export interface DeployLevel {
  /** 层级编号 */
  level?: number;
  /** 该层级的组件ID列表 */
  componentIds?: string[];
}

/** 预览部署请求 */
export interface PreviewDeployRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 组件配置变更列表（必填） */
  changes?: ComponentChange[];
}

/** 预览部署响应 */
export interface PreviewDeployResponse {
  /** 变更预览列表 */
  changes?: ComponentChangePreview[];
  /** 部署顺序 */
  deployOrder?: DeployLevel[];
  /** 受影响的依赖组件ID列表 */
  affectedDependents?: string[];
}

/** 部署环境请求 */
export interface DeployEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 方式1：配置变更部署 组件配置变更列表（可选） */
  changes?: ComponentChange[];
  /** 部署说明（可选） */
  deployMessage?: string;
  /** 方式2：重新部署（使用当前配置） 组件ID列表（可选，为空则部署全部） */
  componentIds?: string[];
  /** 是否包含依赖（默认true） */
  includeDependencies?: boolean;
  /** 是否强制部署（默认false） */
  force?: boolean;
}

/** 部署环境响应 */
export interface DeployEnvironmentResponse {
  /** DAG 任务ID */
  taskId?: string;
  /** 环境信息 */
  environment?: Environment;
  /** 删除任务ID（可选，无删除时为空） */
  deleteTaskId?: string;
}

/** 停止环境请求 */
export interface StopEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 组件ID列表 */
  componentIds?: string[];
  /** 是否优雅停止 */
  graceful?: boolean;
}

/** 停止环境响应 */
export interface StopEnvironmentResponse {
  /** 关联的任务ID */
  taskId?: string;
  /** 环境信息 */
  environment?: Environment;
}

/** 重启环境请求 */
export interface RestartEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 组件ID列表 */
  componentIds?: string[];
  /** 是否滚动重启 */
  rolling?: boolean;
}

/** 重启环境响应 */
export interface RestartEnvironmentResponse {
  /** 关联的任务ID */
  taskId?: string;
  /** 环境信息 */
  environment?: Environment;
}

/** 销毁环境请求 */
export interface DestroyEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 是否强制销毁 */
  force?: boolean;
  /** 是否保留数据 */
  keepData?: boolean;
}

/** 销毁环境响应 */
export interface DestroyEnvironmentResponse {
  /** 关联的任务ID */
  taskId?: string;
}

/** 归档环境请求 */
export interface ArchiveEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 恢复归档环境请求 */
export interface UnarchiveEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 获取环境组件列表请求 */
export interface ListEnvironmentComponentsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 分类过滤 */
  category?: string;
  /** 状态过滤 */
  status?: string;
}

/** 获取环境组件列表响应 */
export interface ListEnvironmentComponentsResponse {
  /** 组件列表 */
  components?: EnvironmentComponentDetail[];
  /** 总数 */
  total?: number;
}

/** 环境组件详情 */
export interface EnvironmentComponentDetail {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 分类 */
  category?: string;
  /** 模板ID */
  templateId?: string;
  /** 状态 */
  status?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 输出值 */
  outputValues?: Record<string, any>;
  /** 依赖组件ID列表 */
  dependencies?: string[];
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
}

/** 获取环境拓扑请求 */
export interface GetEnvironmentTopologyRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 获取环境拓扑响应 */
export interface GetEnvironmentTopologyResponse {
  /** 拓扑信息 */
  topology?: EnvironmentTopology;
}

/** 同步环境状态请求 */
export interface SyncEnvironmentStatusRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 同步环境状态响应 */
export interface SyncEnvironmentStatusResponse {
  /** 同步后的环境 */
  environment?: Environment;
  /** 更新的组件数 */
  updatedComponents?: number;
}

/** 获取环境统计请求 */
export interface GetEnvironmentStatisticsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选） */
  environmentId?: string;
}

/** 获取环境统计响应 */
export interface GetEnvironmentStatisticsResponse {
  /** 环境总数 */
  totalEnvironments?: number;
  /** 运行中环境数 */
  runningEnvironments?: number;
  /** 已停止环境数 */
  stoppedEnvironments?: number;
  /** 失败环境数 */
  failedEnvironments?: number;
  /** 按类型统计 */
  environmentsByType?: Record<string, number>;
  /** 按状态统计 */
  environmentsByStatus?: Record<string, number>;
  /** 单个环境统计 */
  envStatistics?: EnvironmentStatistics;
}

/** 注册模板请求 */
export interface RegisterTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 版本号（必填） */
  version?: string;
  /** 分类 */
  category?: string;
  /** 图标URL */
  icon?: string;
  /** 配置Schema */
  configSchema?: Record<string, any>;
  /** 默认配置 */
  defaultConfig?: Record<string, any>;
  /** 组件定义（必填） */
  components?: TemplateComponent[];
  /** 变量定义 */
  variables?: TemplateVariable[];
  /** 标签列表 */
  tags?: string[];
  /** 元数据 */
  metadata?: TemplateMetadata;
}

/** 注册模板响应 */
export interface RegisterTemplateResponse {
  /** 注册的模板 */
  template?: EnvironmentTemplate;
}

/** 更新模板请求 */
export interface UpdateTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 分类 */
  category?: string;
  /** 图标URL */
  icon?: string;
  /** 配置Schema */
  configSchema?: Record<string, any>;
  /** 默认配置 */
  defaultConfig?: Record<string, any>;
  /** 组件定义 */
  components?: TemplateComponent[];
  /** 变量定义 */
  variables?: TemplateVariable[];
  /** 标签列表 */
  tags?: string[];
  /** 元数据 */
  metadata?: TemplateMetadata;
}

/** 更新模板响应 */
export interface UpdateTemplateResponse {
  /** 更新后的模板 */
  template?: EnvironmentTemplate;
}

/** 获取模板请求 */
export interface GetTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
}

/** 获取模板响应 */
export interface GetTemplateResponse {
  /** 模板信息 */
  template?: EnvironmentTemplate;
}

/** 查询模板列表请求 */
export interface ListTemplatesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 状态过滤 */
  status?: string;
  /** 分类过滤 */
  category?: string;
  /** 启用状态过滤 */
  enabled?: boolean;
  /** 标签过滤 */
  tags?: string[];
  /** 关键词搜索 */
  keyword?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询模板列表响应 */
export interface ListTemplatesResponse {
  /** 模板列表 */
  templates?: EnvironmentTemplate[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 发布模板请求 */
export interface PublishTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
}

/** 废弃模板请求 */
export interface DeprecateTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 废弃原因 */
  reason?: string;
}

/** 删除模板请求 */
export interface DeleteTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 是否强制删除 */
  force?: boolean;
}

/** 设置模板启用状态请求 */
export interface SetTemplateEnabledRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 是否启用（必填） */
  enabled?: boolean;
}

/** 将环境保存为模板请求 */
export interface SaveEnvironmentAsTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 模板名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 版本号（必填） */
  version?: string;
  /** 分类 */
  category?: string;
  /** 标签列表 */
  tags?: string[];
}

/** 将环境保存为模板响应 */
export interface SaveEnvironmentAsTemplateResponse {
  /** 保存的模板 */
  template?: EnvironmentTemplate;
}

/** 画布保存请求 - 全量提交模式 */
export interface SaveCanvasRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 画布上的所有组件（全量） */
  components?: CanvasComponentSpec[];
}

/** 画布组件规格（用于提交） */
export interface CanvasComponentSpec {
  /** 组件ID（新增时为空，更新时必填） */
  componentId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 组件引用别名（用于变量引用） */
  componentRef?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 输入配置 */
  inputConfig?: Record<string, any>;
  /** 依赖列表 */
  dependencies?: CanvasDependency[];
  /** 提供方（如 system/DBM 等），前端选择后透传 */
  provider?: string;
  /** 实例类型（如 managed/imported/derived） */
  instanceType?: string;
}

/** 画布依赖定义（简化版，支持通过 ref 引用） */
export interface CanvasDependency {
  /** 依赖的组件ID（可选，已有组件） */
  componentId?: string;
  /** 依赖的组件引用别名（可选，新增组件用） */
  componentRef?: string;
  /** 是否必需 */
  isRequired?: boolean;
}

/** 画布保存响应 */
export interface SaveCanvasResponse {
  /** 保存后的完整组件列表 */
  components?: EnvironmentComponent[];
  /** 每个组件的操作结果 */
  results?: CanvasSaveResult[];
  /** 保存汇总 */
  summary?: CanvasSaveSummary;
  /** 待部署状态 环境是否有待部署变更 */
  hasPendingChanges?: boolean;
  /** 待部署变更数量 */
  pendingChangesCount?: number;
}

/** 导出环境为 YAML 请求 */
export interface ExportEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境业务 ID（必填） */
  environmentId?: string;
}

/** 导出环境为 YAML 响应 */
export interface ExportEnvironmentResponse {
  /** manifest YAML 文本 */
  yamlContent?: string;
}

/** 从 YAML 导入创建环境请求 */
export interface ImportEnvironmentRequest {
  /** 目标空间 ID（必填） */
  spaceId?: string;
  /** manifest YAML 文本（必填） */
  yamlContent?: string;
  /** 可选：覆盖 manifest 中的环境名称 */
  name?: string;
  /** 可选：覆盖 manifest 中的显示名称 */
  displayName?: string;
}

/** 从 YAML 导入创建环境响应 */
export interface ImportEnvironmentResponse {
  /** 创建的环境 */
  environment?: Environment;
}

/** 画布保存汇总 */
export interface CanvasSaveSummary {
  /** 新增数量 */
  createdCount?: number;
  /** 更新数量 */
  updatedCount?: number;
  /** 删除数量 */
  deletedCount?: number;
  /** 未变更数量 */
  unchangedCount?: number;
  /** 总组件数量 */
  totalCount?: number;
}

/** 单个组件的保存结果 */
export interface CanvasSaveResult {
  /** 组件ID（新增的会返回生成的ID） */
  componentId?: string;
  /** 组件引用 */
  componentRef?: string;
  /** 组件名称 */
  name?: string;
  /** 执行的操作 */
  operation?: CanvasOperation;
  /** 是否成功 */
  success?: boolean;
  /** 错误信息（失败时） */
  error?: string;
}
