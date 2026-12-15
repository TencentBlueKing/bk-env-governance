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

/** 配置集文件 */
export interface ConfigSetFile {
  /** 文件名，匹配 ^[A-Za-z0-9._-]{1,128}$，配置集内唯一 */
  name?: string;
  /** 文件正文（UTF-8 纯文本；列表接口不返回） */
  content?: string;
  /** 正文摘要（只读，服务端计算） */
  sha256?: string;
  /** 文件描述 */
  description?: string;
  /** 正文字节数（只读） */
  size?: number;
  /** 文件分组（选填，仅用于页面分组展示） */
  group?: string;
}

/** 配置集 */
export interface ConfigSet {
  /** 业务 ID（configset-xxxxxxxx） */
  configSetId?: string;
  /** 空间 ID */
  spaceId?: string;
  /** 名称（kebab-case，空间内唯一） */
  name?: string;
  /** 展示名 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 当前编辑修订号 */
  latestVersion?: number;
  /** 本次返回的文件所属版本号 */
  version?: number;
  /** 文件列表 */
  files?: ConfigSetFile[];
  /** 文件数 */
  fileCount?: number;
  /** 文件总字节数 */
  totalBytes?: number;
  /** 本版本变更说明 */
  memo?: string;
  /** 引用该配置集的组件数（仅列表接口返回） */
  referenceCount?: number;
  /** 创建者 */
  createdBy?: string;
  /** 最后更新者 */
  updatedBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** 本版本创建者 */
  versionCreatedBy?: string;
  /** 本版本创建时间 */
  versionCreatedAt?: Date;
}

/** 创建配置集请求 */
export interface CreateConfigSetRequest {
  /** 空间 ID（必填） */
  spaceId?: string;
  /** 名称（必填，kebab-case） */
  name?: string;
  /** 展示名 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 文件列表（至少一个） */
  files?: ConfigSetFile[];
  /** 变更说明 */
  memo?: string;
}

/** 创建配置集响应 */
export interface CreateConfigSetResponse {
  configSet?: ConfigSet;
}

/** 更新配置集请求 */
export interface UpdateConfigSetRequest {
  /** 空间 ID（必填） */
  spaceId?: string;
  /** 名称（必填，不可修改） */
  name?: string;
  /** 期望的当前编辑修订号（必填，不一致时拒绝） */
  expectedVersion?: number;
  /** 展示名 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 全量文件列表；与当前版本一致时不新增版本 */
  files?: ConfigSetFile[];
  /** 变更说明 */
  memo?: string;
}

/** 更新配置集响应 */
export interface UpdateConfigSetResponse {
  configSet?: ConfigSet;
  /** 是否新增了版本 */
  versionCreated?: boolean;
  /** 本次文件变化 */
  changes?: ConfigSetFileChange[];
}

/** 配置集文件变化 */
export interface ConfigSetFileChange {
  /** added / modified / removed */
  op?: string;
  /** 文件名 */
  name?: string;
  /** 变更前摘要 */
  fromSha256?: string;
  /** 变更后摘要 */
  toSha256?: string;
}

/** 查询配置集请求 */
export interface GetConfigSetRequest {
  /** 空间 ID（必填） */
  spaceId?: string;
  /** 名称（必填） */
  name?: string;
}

/** 查询配置集响应 */
export interface GetConfigSetResponse {
  configSet?: ConfigSet;
}

/** 配置集列表请求 */
export interface ListConfigSetsRequest {
  /** 空间 ID（必填） */
  spaceId?: string;
  /** 页码，从 1 开始 */
  page?: number;
  /** 每页数量，默认 20，最大 100 */
  pageSize?: number;
  /** 按名称或展示名模糊搜索 */
  keyword?: string;
}

/** 配置集列表响应 */
export interface ListConfigSetsResponse {
  configSets?: ConfigSet[];
  total?: number;
  page?: number;
  pageSize?: number;
}

/** 删除配置集请求 */
export interface DeleteConfigSetRequest {
  /** 空间 ID（必填） */
  spaceId?: string;
  /** 名称（必填） */
  name?: string;
}

/** 查询配置集引用请求 */
export interface ListConfigSetReferencesRequest {
  /** 空间 ID（必填） */
  spaceId?: string;
  /** 名称（必填） */
  name?: string;
}

/** 配置集引用方 */
export interface ConfigSetReference {
  /** 环境业务 ID（空间级公共组件为空） */
  environmentId?: string;
  /** 环境名称（空间级公共组件为空） */
  environmentName?: string;
  /** 组件 ID */
  componentId?: string;
  /** 组件名称 */
  componentName?: string;
}

/** 查询配置集引用响应 */
export interface ListConfigSetReferencesResponse {
  references?: ConfigSetReference[];
}

/** 发布预览中的配置集文件版本变化 */
export interface ConfigSetFileVersionChange {
  /** 配置集名 */
  configSet?: string;
  /** 文件名 */
  file?: string;
  /** 当前生效配置记录的版本 */
  fromVersion?: number;
  /** 本次发布将使用的版本 */
  toVersion?: number;
}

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
  /** 引用的 BCS 容器项目标识，空即未指定（创建后只读） */
  bcsProjectCode?: string;
  /** 环境编号状态与分配结果（普通环境为空） */
  numbering?: EnvironmentNumbering;
}

/** 环境编号申请声明，供创建环境时指定需要分配的连续编号数量 */
export interface EnvironmentNumberingSpec {
  /** 申请的连续正整数环境编号数量（>= 1，不超过空间 max_count） */
  count?: number;
}

/** 环境编号状态与分配结果 */
export interface EnvironmentNumbering {
  /** PENDING（待分配）/ BOUND（已绑定） */
  status?: string;
  /** 申请的连续编号数量 */
  requested_count?: number;
  /** 主编号（首次发布绑定后有值，待分配时省略） */
  number?: number;
  /** 完整连续编号列表（从小到大，第 0 项等于 number） */
  numbers?: number[];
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
  /** [已废弃] 实例级字段，请使用 name；响应恒为空 */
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
  /** 环境声明 v2 YAML */
  manifestYaml?: string;
  /** 组件数 */
  componentCount?: number;
  /** 更新人 */
  updatedBy?: string;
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
  /** 引用的 BCS 容器项目（可选，省略即不指定） */
  bcsProject?: BcsProjectRef;
  /** 环境编号申请声明（可选，省略按普通环境创建） */
  numbering?: EnvironmentNumberingSpec;
}

/** 创建环境响应 */
export interface CreateEnvironmentResponse {
  /** 创建的环境 */
  environment?: Environment;
  /** 关联任务ID */
  taskId?: string;
  /** 是否为预检 */
  dryRun?: boolean;
  /** 脱敏后的渲染结果 */
  renderedYaml?: string;
  /** 组件变更 */
  diff?: ApplyEnvironmentDiff;
  /** 变更摘要 */
  summary?: ApplyEnvironmentSummary;
  /** 环境已创建时的发布错误 */
  deployError?: string;
  /** 关联删除任务 ID */
  deleteTaskId?: string;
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
  /** 预检不写入 */
  dryRun?: boolean;
  /** 是否发布，省略时使用 autoDeploy */
  deploy?: boolean;
  /** 目标环境关联的 BCS 容器项目 */
  bcsProject?: BcsProjectRef;
  /** 目标环境编号申请 */
  numbering?: EnvironmentNumberingSpec;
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
  /** 本体操作：none/create/update/recreate/delete（仅声明策略的组件） */
  baseOp?: string;
  /** 子资源逐项操作计划（仅声明策略的组件） */
  subPlan?: SubResourceOperation[];
  /** 子资源规划失败原因（规划失败时发布会阻断该组件） */
  planError?: string;
  /** 组件类型 */
  componentType?: string;
  /** 待发布变更类型 */
  pendingChangeType?: string;
  /** 本次发布带入的配置集文件版本变化 */
  configSetChanges?: ConfigSetFileVersionChange[];
}

/** 子资源逐项操作 */
export interface SubResourceOperation {
  /** create/update/recreate/delete */
  op?: string;
  /** 子资源类型 */
  subType?: string;
  /** 身份键 */
  slotKey?: string;
  /** 上级子资源类型 */
  parentType?: string;
  /** 上级子资源身份键 */
  parentKey?: string;
  /** 来源策略条目 key */
  policyKey?: string;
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
  /** 环境编号预览状态（已绑定展示原编号，待分配展示申请数量） */
  numbering?: EnvironmentNumbering;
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
  /** 方式3：按给定顺序执行部署和组件自定义动作 有序部署步骤列表（可选，为空时使用原有部署方式） */
  orderedSteps?: OrderedDeployStep[];
}

/** 有序部署步骤 */
export interface OrderedDeployStep {
  /** 目标组件 ID（必填，须属于该环境） */
  componentId?: string;
  /** 组件自定义动作名，与 deploy 二选一 */
  operation?: string;
  /** 自定义动作输入参数（仅与 operation 一起使用） */
  actionParams?: Record<string, any>;
  /** 组件部署选项，与 operation 二选一 */
  deploy?: OrderedDeployOptions;
  /** 单步超时（秒，0 表示默认） */
  timeoutSeconds?: number;
}

/** 有序步骤的组件部署选项 */
export interface OrderedDeployOptions {
  /** 预期部署动作断言，不匹配则拒绝 */
  expectedAction?: string;
  /** 预期组件规格版本，不匹配则拒绝（0 表示未指定） */
  expectedSpecVersion?: number;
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

/** 销毁环境请求（完整拆除：先删环境内组件，成功后再删环境） */
export interface DestroyEnvironmentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 保留字段；完整拆除不依赖此开关 */
  force?: boolean;
  /** 保留字段；本期忽略 */
  keepData?: boolean;
  /** 只预览，零写入零任务 */
  dryRun?: boolean;
}

/** 销毁环境响应 */
export interface DestroyEnvironmentResponse {
  /** 有组件异步拆除时非空 */
  taskId?: string;
  /** 空环境短路同步删除后为 true */
  deleted?: boolean;
  /** 回显是否 dry-run */
  dryRun?: boolean;
  /** 环境业务 ID */
  environmentId?: string;
  /** 环境 name */
  environmentName?: string;
  /** 环境内组件名（稳定排序，不含空间级） */
  componentNames?: string[];
  /** 环境内组件数 */
  componentCount?: number;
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
  /** 环境声明 v2 YAML */
  manifestYaml?: string;
  /** 省略时启用 */
  enabled?: boolean;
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
  /** 环境声明 v2 YAML */
  manifestYaml?: string;
  /** 模板版本号 */
  version?: string;
  /** 模板名称 */
  name?: string;
  /** 启用状态 */
  enabled?: boolean;
  /** 为 true 时以 variables 替换已有定义（含空列表） */
  replaceVariables?: boolean;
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
  /** 启用状态过滤，省略时返回全部 */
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
  /** 从导出 YAML 提取模板变量定义 */
  extractVariables?: boolean;
  /** 仅预览模板内容 */
  dryRun?: boolean;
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
  /** 画布兼容别名：name 优先，仅 name 为空时用于变量引用与依赖解析 */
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
  /** 生命周期 Hook 配置 */
  hooks?: ComponentHookSpec[];
  /** 自定义属性（与 input 正交的平台侧元数据；字段缺失=不改，空对象=清空，非空=全量替换） */
  customAttributes?: Record<string, any>;
}

/** 生命周期 Hook 配置（内嵌在组件配置中） */
export interface ComponentHookSpec {
  /** Hook 稳定名称（保留 tag 1 wire 兼容） */
  name?: string;
  /** beforeCreate / afterCreate / beforeUpdate / afterUpdate / beforeDelete / afterDelete */
  hookEvent?: string;
  /** 同触发点内顺序 */
  orderIndex?: number;
  /** Hook 模板引用 */
  templateRef?: string;
  /** Hook 模板版本 */
  templateVersion?: string;
  /** 显示名称 */
  displayName?: string;
  /** Hook 输入配置 */
  inputConfig?: Record<string, any>;
  /** 是否必需 */
  required?: boolean;
  /** 超时时间 */
  timeoutSeconds?: number;
  /** 重试次数 */
  retryCount?: number;
}

/** 列出生命周期 Hook 模板请求 */
export interface ListLifecycleHookTemplatesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 宿主组件类型（必填），如 mysql、clb */
  componentType?: string;
  /** 触发点（可选）；为空则返回支持任意触发点的模板（仍按组件类型过滤） */
  hookEvent?: string;
}

/** 单个 Hook 模板定义（供前端渲染） */
export interface LifecycleHookTemplateItem {
  /** 模板稳定名（template_ref） */
  name?: string;
  /** 展示名 */
  displayName?: string;
  /** 专属组件类型；空表示通用模板 */
  componentType?: string;
  /** 支持的触发点 */
  supportedEvents?: string[];
  /** 后端实现标识 */
  implementation?: string;
  /** JSON Schema（object），用于表单渲染 */
  inputSchema?: Record<string, any>;
  /** 默认绑定（模板字符串） */
  defaultBindings?: Record<string, any>;
  /** 可编辑字段；空表示全部可编辑 */
  allowUserEditFields?: string[];
  /** 模板版本 */
  version?: string;
}

/** 列出生命周期 Hook 模板响应 */
export interface ListLifecycleHookTemplatesResponse {
  templates?: LifecycleHookTemplateItem[];
}

/** 空间已关联的 BCS 容器项目 */
export interface BcsProject {
  /** 项目英文标识 */
  projectCode?: string;
  /** 关联时记录的展示名快照，可能与 BCS 侧当前名称不一致 */
  projectName?: string;
}

/** 环境对空间已挂 BCS 容器项目的引用 */
export interface BcsProjectRef {
  /** 必须已存在于该空间的关联列表 */
  projectCode?: string;
}

/** 列出空间已挂 BCS 容器项目请求 */
export interface ListBcsProjectsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
}

/** 列出空间已挂 BCS 容器项目响应 */
export interface ListBcsProjectsResponse {
  projects?: BcsProject[];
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
  /** 导出的 YAML 版本："2"（默认，按模板层级分 resources / components / applications 三段）/ "1"（单一 components 列表） */
  manifestVersion?: string;
}

/** 导出环境为 YAML 响应 */
export interface ExportEnvironmentResponse {
  /** manifest YAML 文本 */
  yamlContent?: string;
}

/** 声明式应用环境请求 */
export interface ApplyEnvironmentRequest {
  /** 目标空间 ID（必填） */
  spaceId?: string;
  /** manifest YAML 文本（必填） */
  yamlContent?: string;
  /** 只预览部署漂移 */
  dryRun?: boolean;
  /** 保存后发起部署；dryRun 时忽略 */
  deploy?: boolean;
}

/** 声明式应用环境响应 */
export interface ApplyEnvironmentResponse {
  environmentId?: string;
  environmentName?: string;
  dryRun?: boolean;
  environmentMetadataWillUpdate?: boolean;
  diff?: ApplyEnvironmentDiff;
  summary?: ApplyEnvironmentSummary;
  deleteTaskId?: string;
  taskId?: string;
}

export interface ApplyEnvironmentDiff {
  create?: ApplyEnvironmentDiffItem[];
  update?: ApplyEnvironmentDiffItem[];
  delete?: ApplyEnvironmentDiffItem[];
  unchanged?: ApplyEnvironmentDiffItem[];
}

export interface ApplyEnvironmentDiffItem {
  name?: string;
  pending?: boolean;
  changedBlocks?: string[];
}

export interface ApplyEnvironmentSummary {
  create?: number;
  update?: number;
  delete?: number;
  unchanged?: number;
  environmentMetadataWillUpdate?: boolean;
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
  /** 保存结果回显的变量命名空间（与 name 一致） */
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
