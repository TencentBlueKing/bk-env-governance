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

/** 变量信息 */
export interface Variable {
  /** 变量ID */
  id?: string;
  /** 空间ID */
  spaceId?: string;
  /** 作用域：space/environment/component */
  scope?: string;
  /** 作用域资源ID */
  scopeId?: string;
  /** 变量键名 */
  key?: string;
  /** 变量值（敏感类型为掩码） */
  value?: string;
  /** 变量类型：plain/secret/file/json/reference */
  type?: string;
  /** 描述 */
  description?: string;
  /** 是否加密 */
  isEncrypted?: boolean;
  /** 默认值 */
  defaultValue?: string;
  /** 校验规则 */
  validation?: VariableValidation;
  /** 标签 */
  labels?: Record<string, string>;
  /** 版本号 */
  version?: number;
  /** 创建者 */
  createdBy?: string;
  /** 更新者 */
  updatedBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
}

/** 变量校验规则 */
export interface VariableValidation {
  /** 是否必填 */
  required?: boolean;
  /** 正则模式 */
  pattern?: string;
  /** 最小长度 */
  minLength?: number;
  /** 最大长度 */
  maxLength?: number;
  /** 枚举值 */
  enumValues?: string[];
}

/** 解析后的变量（含来源信息） */
export interface ResolvedVariable {
  /** 变量键名 */
  key?: string;
  /** 变量值 */
  value?: string;
  /** 变量类型 */
  type?: string;
  /** 来源作用域 */
  sourceScope?: string;
  /** 来源作用域资源ID */
  sourceScopeId?: string;
  /** 是否被覆盖 */
  isOverridden?: boolean;
  /** 是否加密 */
  isEncrypted?: boolean;
}

/** 变量历史记录 */
export interface VariableHistoryRecord {
  /** 记录ID */
  id?: string;
  /** 变量ID */
  variableId?: string;
  /** 版本号 */
  version?: number;
  /** 键名 */
  key?: string;
  /** 值（敏感类型为掩码） */
  value?: string;
  /** 类型 */
  type?: string;
  /** 变更类型：create/update/delete */
  changeType?: string;
  /** 变更者 */
  changedBy?: string;
  /** 变更时间 */
  changedAt?: Date;
  /** 变更原因 */
  changeReason?: string;
}

/** 创建变量请求 */
export interface CreateVariableRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 作用域（必填） */
  scope?: string;
  /** 作用域资源ID（环境/组件级必填） */
  scopeId?: string;
  /** 变量键名（必填） */
  key?: string;
  /** 变量值（必填） */
  value?: string;
  /** 变量类型（必填） */
  type?: string;
  /** 描述（可选） */
  description?: string;
  /** 默认值（可选） */
  defaultValue?: string;
  /** 校验规则（可选） */
  validation?: VariableValidation;
  /** 标签（可选） */
  labels?: Record<string, string>;
}

/** 创建变量响应 */
export interface CreateVariableResponse {
  /** 创建的变量信息 */
  variable?: Variable;
}

/** 获取变量请求 */
export interface GetVariableRequest {
  /** 空间ID */
  spaceId?: string;
  /** 变量ID（方式一） */
  variableId?: string;
  /** 作用域（方式二，与key组合使用） */
  scope?: string;
  /** 作用域资源ID */
  scopeId?: string;
  /** 变量键名 */
  key?: string;
}

/** 获取变量响应 */
export interface GetVariableResponse {
  /** 变量信息 */
  variable?: Variable;
}

/** 更新变量请求 */
export interface UpdateVariableRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID（必填） */
  variableId?: string;
  /** 新变量值（可选） */
  value?: string;
  /** 新描述（可选） */
  description?: string;
  /** 新默认值（可选） */
  defaultValue?: string;
  /** 新校验规则（可选） */
  validation?: VariableValidation;
  /** 新标签（可选） */
  labels?: Record<string, string>;
  /** 变更原因（可选） */
  changeReason?: string;
}

/** 更新变量响应 */
export interface UpdateVariableResponse {
  /** 更新后的变量信息 */
  variable?: Variable;
}

/** 删除变量请求 */
export interface DeleteVariableRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID（必填） */
  variableId?: string;
  /** 删除原因（可选） */
  changeReason?: string;
}

/** 查询变量列表请求 */
export interface ListVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 作用域过滤（可选） */
  scope?: string;
  /** 作用域资源ID过滤（可选） */
  scopeId?: string;
  /** 类型过滤（可选） */
  type?: string;
  /** 关键字搜索（键名/描述） */
  keyword?: string;
  /** 标签过滤（可选） */
  labels?: Record<string, string>;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
  /** 排序字段 */
  sortBy?: string;
  /** 排序方向 */
  sortOrder?: string;
}

/** 查询变量列表响应 */
export interface ListVariablesResponse {
  /** 变量列表 */
  variables?: Variable[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 批量创建变量请求 */
export interface BatchCreateVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 作用域（必填） */
  scope?: string;
  /** 作用域资源ID（可选） */
  scopeId?: string;
  /** 变量列表 */
  variables?: CreateVariableItem[];
}

/** 创建变量项 */
export interface CreateVariableItem {
  /** 变量键名 */
  key?: string;
  /** 变量值 */
  value?: string;
  /** 变量类型 */
  type?: string;
  /** 描述 */
  description?: string;
}

/** 批量创建变量响应 */
export interface BatchCreateVariablesResponse {
  /** 成功数量 */
  successCount?: number;
  /** 失败数量 */
  failedCount?: number;
  /** 详细结果 */
  results?: BatchVariableResult[];
}

/** 批量变量操作结果 */
export interface BatchVariableResult {
  /** 变量键名 */
  key?: string;
  /** 是否成功 */
  success?: boolean;
  /** 错误码 */
  errorCode?: string;
  /** 错误信息 */
  errorMessage?: string;
  /** 变量信息（成功时） */
  variable?: Variable;
}

/** 批量更新变量请求 */
export interface BatchUpdateVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量更新列表 */
  variables?: UpdateVariableItem[];
  /** 变更原因 */
  changeReason?: string;
}

/** 更新变量项 */
export interface UpdateVariableItem {
  /** 变量ID */
  variableId?: string;
  /** 新值 */
  value?: string;
}

/** 批量更新变量响应 */
export interface BatchUpdateVariablesResponse {
  /** 成功数量 */
  successCount?: number;
  /** 失败数量 */
  failedCount?: number;
  /** 详细结果 */
  results?: BatchVariableResult[];
}

/** 批量删除变量请求 */
export interface BatchDeleteVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID列表 */
  variableIds?: string[];
  /** 删除原因 */
  changeReason?: string;
}

/** 批量删除变量响应 */
export interface BatchDeleteVariablesResponse {
  /** 成功数量 */
  successCount?: number;
  /** 失败数量 */
  failedCount?: number;
  /** 详细结果 */
  results?: BatchDeleteResult[];
}

/** 批量删除结果 */
export interface BatchDeleteResult {
  /** 变量ID */
  variableId?: string;
  /** 是否成功 */
  success?: boolean;
  /** 错误码 */
  errorCode?: string;
  /** 错误信息 */
  errorMessage?: string;
}

/** 解析变量请求 */
export interface ResolveVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选） */
  environmentId?: string;
  /** 组件实例ID（可选） */
  componentId?: string;
  /** 指定变量键名（可选，空则获取全部） */
  keys?: string[];
  /** 是否包含解密的敏感变量 */
  includeSecrets?: boolean;
}

/** 解析变量响应 */
export interface ResolveVariablesResponse {
  /** 解析后的变量列表 */
  variables?: ResolvedVariable[];
}

/** 渲染模板请求 */
export interface RenderTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选） */
  environmentId?: string;
  /** 组件实例ID（可选） */
  componentId?: string;
  /** 模板内容（必填） */
  template?: string;
  /** 额外变量（可选） */
  extraVars?: Record<string, string>;
}

/** 渲染模板响应 */
export interface RenderTemplateResponse {
  /** 渲染结果 */
  rendered?: string;
  /** 缺失的变量 */
  missingVars?: string[];
  /** 使用的变量 */
  usedVars?: string[];
}

/** 校验变量值请求 */
export interface ValidateVariableRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID（方式一） */
  variableId?: string;
  /** 校验规则（方式二） */
  validation?: VariableValidation;
  /** 待校验的值 */
  value?: string;
}

/** 校验变量值响应 */
export interface ValidateVariableResponse {
  /** 是否有效 */
  valid?: boolean;
  /** 错误列表 */
  errors?: string[];
}

/** 导出变量请求 */
export interface ExportVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 作用域过滤（可选） */
  scope?: string;
  /** 作用域资源ID过滤（可选） */
  scopeId?: string;
  /** 导出格式：json/yaml/env */
  format?: string;
  /** 是否包含敏感变量（脱敏） */
  includeSecrets?: boolean;
}

/** 导出变量响应 */
export interface ExportVariablesResponse {
  /** 导出内容 */
  content?: string;
  /** 格式 */
  format?: string;
  /** 变量数量 */
  variableCount?: number;
}

/** 导入变量请求 */
export interface ImportVariablesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 作用域（必填） */
  scope?: string;
  /** 作用域资源ID（可选） */
  scopeId?: string;
  /** 导入内容（必填） */
  content?: string;
  /** 导入格式：json/yaml/env */
  format?: string;
  /** 冲突策略：skip/overwrite/error */
  conflictStrategy?: string;
}

/** 导入变量响应 */
export interface ImportVariablesResponse {
  /** 新建数量 */
  createdCount?: number;
  /** 更新数量 */
  updatedCount?: number;
  /** 跳过数量 */
  skippedCount?: number;
  /** 失败数量 */
  failedCount?: number;
  /** 详细结果 */
  results?: ImportVariableResult[];
}

/** 导入变量结果 */
export interface ImportVariableResult {
  /** 变量键名 */
  key?: string;
  /** 操作：created/updated/skipped/failed */
  action?: string;
  /** 错误信息（失败时） */
  errorMessage?: string;
}

/** 获取变量历史请求 */
export interface GetVariableHistoryRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID（必填） */
  variableId?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 获取变量历史响应 */
export interface GetVariableHistoryResponse {
  /** 历史记录列表 */
  records?: VariableHistoryRecord[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 回滚变量请求 */
export interface RollbackVariableRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID（必填） */
  variableId?: string;
  /** 目标版本号（必填） */
  targetVersion?: number;
  /** 回滚原因（可选） */
  changeReason?: string;
}

/** 回滚变量响应 */
export interface RollbackVariableResponse {
  /** 回滚后的变量信息 */
  variable?: Variable;
}

/** 获取解密值请求 */
export interface GetSecretValueRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 变量ID（必填） */
  variableId?: string;
  /** 用途说明（必填，用于审计） */
  purpose?: string;
}

/** 获取解密值响应 */
export interface GetSecretValueResponse {
  /** 解密后的值 */
  value?: string;
}

/** 轮转加密密钥请求 */
export interface RotateEncryptionKeyRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 新密钥ID（可选，不指定则自动生成） */
  newKeyId?: string;
}

/** 轮转加密密钥响应 */
export interface RotateEncryptionKeyResponse {
  /** 新密钥ID */
  newKeyId?: string;
  /** 轮转的变量数量 */
  rotatedCount?: number;
}
