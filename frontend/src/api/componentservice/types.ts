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
// Message Interfaces
// ========================================

/** 组件模板 */
export interface ComponentTemplate {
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
  /** 分类：infrastructure/middleware/config/access/observability/application */
  category?: string;
  /** 组件提供者（system/DBM/Tencent） */
  provider?: string;
  /** 组件类型（如 mysql、redis） */
  componentType?: string;
  /** 图标URL */
  icon?: string;
  /** 输入Schema */
  inputSchema?: Record<string, any>;
  /** 输出Schema */
  outputSchema?: Record<string, any>;
  /** 生命周期定义 */
  lifecycle?: LifecycleDefinition;
  /** 状态：draft/published/deprecated */
  status?: string;
  /** 是否启用 */
  enabled?: boolean;
  /** 标签列表 */
  tags?: string[];
  /** 元数据 */
  metadata?: Record<string, any>;
  /** 创建者 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** 组件类型依赖约束 */
  componentTypeDependencies?: string[];
  /** 实例类型定义（新），key为instance_type名称（如managed/imported/derived） */
  instanceTypes?: Record<string, InstanceTypeDefinition>;
}

/** 实例类型定义（新） */
export interface InstanceTypeDefinition {
  title?: string;
  description?: string;
  lifecycle?: InstanceLifecycle;
}

/** 实例生命周期定义（新） */
export interface InstanceLifecycle {
  create?: ActionDefinitionV2;
  update?: ActionDefinitionV2;
  delete?: ActionDefinitionV2;
  get?: ActionDefinitionV2;
  healthCheck?: ActionDefinitionV2;
}

/** 操作定义V2（新，带 input/output schema） */
export interface ActionDefinitionV2 {
  action?: string;
  description?: string;
  timeoutSeconds?: number;
  retryCount?: number;
  inputSchema?: Record<string, any>;
  outputSchema?: Record<string, any>;
}

/** 生命周期定义 */
export interface LifecycleDefinition {
  /** Create操作，创建新资源 */
  create?: ActionDefinition;
  /** Update操作 */
  update?: ActionDefinition;
  /** Delete操作 */
  delete?: ActionDefinition;
  /** HealthCheck操作 */
  healthCheck?: ActionDefinition;
  /** 自定义扩展操作 */
  customActions?: CustomAction[];
  /** Get操作，获取实例状态以判断是否正常 */
  get?: ActionDefinition;
}

/** 操作定义 */
export interface ActionDefinition {
  /** 操作名称 */
  action?: string;
  /** 操作配置 */
  config?: Record<string, any>;
  /** 超时时间（秒） */
  timeoutSeconds?: number;
  /** 重试次数 */
  retryCount?: number;
}

/** 自定义扩展操作 */
export interface CustomAction {
  /** Action名称 */
  name?: string;
  /** 描述 */
  description?: string;
  /** 输入Schema */
  inputSchema?: Record<string, any>;
  /** 输出Schema */
  outputSchema?: Record<string, any>;
  /** 是否需要审批 */
  requiresApproval?: boolean;
  /** 适用的组件状态 */
  applicableStatus?: string[];
}

/** 组件实例 */
export interface ComponentInstance {
  /** 实例ID */
  id?: string;
  /** 组件业务ID */
  componentId?: string;
  /** 空间ID */
  spaceId?: string;
  /** 环境ID（空表示共享组件） */
  environmentId?: string;
  /** 组件引用别名，用于环境内变量引用 */
  componentRef?: string;
  /** 模板ID */
  templateId?: string;
  /** 模板版本 */
  templateVersion?: string;
  /** 实例名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 实例类型：managed/imported/derived */
  instanceType?: string;
  /** 分类 */
  category?: string;
  /** 组件提供者（system/DBM/Tencent） */
  provider?: string;
  /** 组件类型（如 mysql、redis） */
  componentType?: string;
  /** 输入配置 */
  inputConfig?: Record<string, any>;
  /** 输出值 */
  outputValues?: Record<string, any>;
  /** 状态：creating/running/updating/stopped/failed/deleting/degraded */
  status?: string;
  /** 健康状态：healthy/unhealthy/unknown */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 上次健康检查时间 */
  lastHealthCheckAt?: Date;
  /** 额外的资源信息 */
  externalInfo?: Record<string, any>;
  /** 元数据 */
  metadata?: Record<string, any>;
  /** 依赖列表 */
  dependencies?: ComponentDependency[];
  /** 共享引用列表 */
  sharedRefs?: string[];
  /** 派生实例专属字段 派生信息（instance_type=derived时有值） */
  derivation?: DerivationInfo;
  /** 从此组件派生的实例列表 */
  derivedInstances?: DerivedInstanceRef[];
  /** 创建者 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** 配置草稿相关字段 期望配置（草稿） */
  desiredConfig?: Record<string, any>;
  /** 是否有待部署变更 */
  hasPendingChanges?: boolean;
  /** 变更类型：config_update/add/remove */
  pendingChangeType?: string;
  /** 最后编辑时间 */
  lastEditedAt?: Date;
  /** 最后编辑人 */
  lastEditedBy?: string;
  /** 状态描述（失败时记录错误原因，成功时清空） */
  statusMessage?: string;
}

/** 派生信息 */
export interface DerivationInfo {
  /** 源共享组件ID */
  sourceComponentId?: string;
  /** 派生配置（隔离参数） */
  config?: Record<string, any>;
  /** 派生时间 */
  derivedAt?: Date;
}

/** 派生实例引用 */
export interface DerivedInstanceRef {
  /** 派生实例组件ID */
  componentId?: string;
  /** 派生实例所属环境 */
  environmentId?: string;
  /** 派生配置 */
  derivationConfig?: Record<string, any>;
  /** 派生时间 */
  derivedAt?: Date;
}

/** 组件依赖 */
export interface ComponentDependency {
  /** 依赖的组件ID */
  componentId?: string;
  /** 组件引用别名，用于变量表达式（如 mysql、redis） */
  componentRef?: string;
  /** 是否必需 */
  isRequired?: boolean;
}

/** 注册模板请求 */
export interface RegisterTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 版本号（必填） */
  version?: string;
  /** 分类（必填） */
  category?: string;
  /** 组件提供者（必填，如 system/DBM/Tencent） */
  provider?: string;
  /** 组件类型（必填，如 mysql、redis） */
  componentType?: string;
  /** 图标URL（可选） */
  icon?: string;
  /** 输入Schema（必填） */
  inputSchema?: Record<string, any>;
  /** 输出Schema（必填） */
  outputSchema?: Record<string, any>;
  /** 生命周期定义（必填） */
  lifecycle?: LifecycleDefinition;
  /** 标签列表（可选） */
  tags?: string[];
  /** 元数据（可选） */
  metadata?: Record<string, any>;
  /** 组件类型依赖约束（可选） */
  componentTypeDependencies?: string[];
  /** 实例类型定义（新），key为instance_type名称（如managed/imported/derived） */
  instanceTypes?: Record<string, InstanceTypeDefinition>;
}

/** 注册模板响应 */
export interface RegisterTemplateResponse {
  /** 注册的模板 */
  template?: ComponentTemplate;
}

/** 更新模板请求 */
export interface UpdateTemplateRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入Schema（可选） */
  inputSchema?: Record<string, any>;
  /** 输出Schema（可选） */
  outputSchema?: Record<string, any>;
  /** 生命周期定义（可选） */
  lifecycle?: LifecycleDefinition;
  /** 标签列表（可选） */
  tags?: string[];
  /** 元数据（可选） */
  metadata?: Record<string, any>;
  /** 实例类型定义（新），key为instance_type名称（如managed/imported/derived） */
  instanceTypes?: Record<string, InstanceTypeDefinition>;
  /** 分类（可选，如 infrastructure/middleware/application） */
  category?: string;
}

/** 更新模板响应 */
export interface UpdateTemplateResponse {
  /** 更新后的模板 */
  template?: ComponentTemplate;
}

/** 获取模板请求 */
export interface GetTemplateRequest {
  /** 模板ID（必填） */
  templateId?: string;
}

/** 获取模板响应 */
export interface GetTemplateResponse {
  /** 模板信息 */
  template?: ComponentTemplate;
}

/** 查询模板列表请求 */
export interface ListTemplatesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 分类过滤（可选） */
  category?: string;
  /** 组件提供者过滤（可选） */
  provider?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 启用状态过滤（可选） */
  enabled?: boolean;
  /** 标签过滤（可选） */
  tags?: string[];
  /** 关键词搜索（可选，搜索name和description） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
}

/** 查询模板列表响应 */
export interface ListTemplatesResponse {
  /** 模板列表 */
  templates?: ComponentTemplate[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 设置模板启用状态请求 */
export interface SetTemplateEnabledRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 是否启用（必填） */
  enabled?: boolean;
}

/** 设置模板状态请求 */
export interface SetTemplateStatusRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 状态：draft/published/deprecated（必填） */
  status?: string;
}

/** 删除模板请求 */
export interface DeleteTemplateRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 是否强制删除（默认false，有实例时不允许删除） */
  force?: boolean;
}

/** 创建实例请求 */
export interface CreateInstanceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选，不填表示创建共享组件） */
  environmentId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 组件引用别名（可选，用于环境内变量引用） */
  componentRef?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（必填） */
  inputConfig?: Record<string, any>;
  /** 依赖列表（可选） */
  dependencies?: ComponentDependency[];
}

/** 创建实例响应 */
export interface CreateInstanceResponse {
  /** 创建的实例 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 更新实例请求 */
export interface UpdateInstanceRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 组件引用别名（可选，传入非空值则更新） */
  componentRef?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（可选） */
  inputConfig?: Record<string, any>;
  /** 依赖列表（可选） */
  dependencies?: ComponentDependency[];
  /** 是否自动生成 ComponentRef（可选，true 时忽略 component_ref 字段） */
  autoGenerateComponentRef?: boolean;
}

/** 更新实例响应 */
export interface UpdateInstanceResponse {
  /** 更新后的实例 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 获取实例请求 */
export interface GetInstanceRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 获取实例响应 */
export interface GetInstanceResponse {
  /** 实例信息 */
  instance?: ComponentInstance;
}

/** 查询实例列表请求 */
export interface ListInstancesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选，不填表示查询所有） */
  environmentId?: string;
  /** 模板ID（可选） */
  templateId?: string;
  /** 分类过滤（可选） */
  category?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 组件提供者过滤（可选） */
  provider?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 健康状态过滤（可选） */
  healthStatus?: string;
  /** 实例类型过滤（可选） */
  instanceType?: string;
  /** 仅查询共享组件（可选） */
  sharedOnly?: boolean;
  /** 关键词搜索（可选） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
}

/** 查询实例列表响应 */
export interface ListInstancesResponse {
  /** 实例列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 删除实例请求 */
export interface DeleteInstanceRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 是否强制删除（默认false） */
  force?: boolean;
  /** 是否跳过清理动作（保留外部资源） */
  skipCleanup?: boolean;
}

/** 导入实例请求 */
export interface ImportInstanceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选） */
  environmentId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 额外的资源信息（必填） */
  externalInfo?: Record<string, any>;
  /** 输入配置（可选） */
  inputConfig?: Record<string, any>;
}

/** 导入实例响应 */
export interface ImportInstanceResponse {
  /** 导入的实例 */
  instance?: ComponentInstance;
}

/** 同步状态请求 */
export interface SyncInstanceStatusRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 同步状态响应 */
export interface SyncInstanceStatusResponse {
  /** 同步后的状态 */
  status?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 状态描述（失败时记录错误原因） */
  statusMessage?: string;
}

/** 健康检查请求 */
export interface HealthCheckRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 健康检查响应 */
export interface HealthCheckResponse {
  /** 健康状态 */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 检查时间 */
  checkedAt?: Date;
}

/** 批量健康检查请求 */
export interface BatchHealthCheckRequest {
  /** 组件ID列表（必填） */
  componentIds?: string[];
}

/** 批量健康检查响应 */
export interface BatchHealthCheckResponse {
  /** 检查结果列表 */
  results?: HealthCheckResult[];
}

/** 健康检查结果 */
export interface HealthCheckResult {
  /** 组件ID */
  componentId?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 检查时间 */
  checkedAt?: Date;
}

/** 更新输出值请求 */
export interface UpdateOutputValuesRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 输出值（必填） */
  outputValues?: Record<string, any>;
}

/** 获取输出值请求 */
export interface GetOutputValuesRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 获取输出值响应 */
export interface GetOutputValuesResponse {
  /** 输出值 */
  outputValues?: Record<string, any>;
}

/** 执行扩展操作请求 */
export interface ExecuteActionRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** Action名称（必填） */
  actionName?: string;
  /** 输入参数（必填） */
  inputParams?: Record<string, any>;
}

/** 执行扩展操作响应 */
export interface ExecuteActionResponse {
  /** 是否成功 */
  success?: boolean;
  /** 输出结果 */
  output?: Record<string, any>;
  /** 错误码 */
  errorCode?: string;
  /** 错误消息 */
  errorMessage?: string;
  /** 关联的任务ID */
  taskId?: string;
}

/** 查询可用操作请求 */
export interface ListAvailableActionsRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 查询可用操作响应 */
export interface ListAvailableActionsResponse {
  /** 可用操作列表 */
  actions?: CustomAction[];
}

/** 创建共享组件请求 */
export interface CreateSharedInstanceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（必填） */
  inputConfig?: Record<string, any>;
}

/** 创建共享组件响应 */
export interface CreateSharedInstanceResponse {
  /** 创建的共享组件 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 引用共享组件请求 */
export interface ReferenceSharedInstanceRequest {
  /** 共享组件ID（必填） */
  componentId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 取消引用共享组件请求 */
export interface UnreferenceSharedInstanceRequest {
  /** 共享组件ID（必填） */
  componentId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 查询共享组件列表请求 */
export interface ListSharedInstancesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 关键词搜索（可选） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
}

/** 查询共享组件列表响应 */
export interface ListSharedInstancesResponse {
  /** 共享组件列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 创建派生实例请求 */
export interface CreateDerivedInstanceRequest {
  /** 源共享组件ID（必填） */
  sourceComponentId?: string;
  /** 目标环境ID（必填） */
  environmentId?: string;
  /** 派生实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 派生配置/隔离参数（必填） */
  derivationConfig?: Record<string, any>;
}

/** 创建派生实例响应 */
export interface CreateDerivedInstanceResponse {
  /** 创建的派生实例 */
  instance?: ComponentInstance;
  /** 派生动作的任务ID */
  taskId?: string;
}

/** 更新派生配置请求 */
export interface UpdateDerivedConfigRequest {
  /** 派生实例组件ID（必填） */
  componentId?: string;
  /** 新的派生配置（必填） */
  derivationConfig?: Record<string, any>;
}

/** 更新派生配置响应 */
export interface UpdateDerivedConfigResponse {
  /** 更新后的派生实例 */
  instance?: ComponentInstance;
  /** 更新任务ID */
  taskId?: string;
}

/** 删除派生实例请求 */
export interface DeleteDerivedInstanceRequest {
  /** 派生实例组件ID（必填） */
  componentId?: string;
  /** 是否强制删除（忽略清理动作失败） */
  force?: boolean;
  /** 是否跳过清理动作（保留隔离资源） */
  skipCleanup?: boolean;
}

/** 查询派生实例列表请求 */
export interface ListDerivedInstancesRequest {
  /** 源共享组件ID（必填） */
  sourceComponentId?: string;
  /** 环境ID过滤（可选） */
  environmentId?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询派生实例列表响应 */
export interface ListDerivedInstancesResponse {
  /** 派生实例列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询可派生的共享组件请求 */
export interface ListDerivableComponentsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 分类过滤（可选） */
  category?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询可派生的共享组件响应 */
export interface ListDerivableComponentsResponse {
  /** 可派生的共享组件列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}
