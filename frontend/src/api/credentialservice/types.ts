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

/** 凭证信息（不含敏感数据） */
export interface Credential {
  /** 凭证ID */
  id?: string;
  /** 空间ID */
  spaceId?: string;
  /** 凭证名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 凭证类型 */
  type?: string;
  /** 云服务商 */
  provider?: string;
  /** 状态：active/disabled/expired */
  status?: string;
  /** 使用范围 */
  scope?: CredentialScope;
  /** 轮转配置 */
  rotation?: RotationConfig;
  /** 过期时间 */
  expiresAt?: Date;
  /** 最后使用时间 */
  lastUsedAt?: Date;
  /** 使用次数 */
  usageCount?: number;
  /** 标签 */
  labels?: Record<string, string>;
  /** 创建者 */
  createdBy?: string;
  /** 更新者 */
  updatedBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
}

/** 凭证使用范围 */
export interface CredentialScope {
  /** 范围类型：space/environment */
  type?: string;
  /** 授权的环境ID列表 */
  environmentIds?: string[];
}

/** 轮转配置 */
export interface RotationConfig {
  /** 是否启用轮转提醒 */
  enabled?: boolean;
  /** 轮转周期（天） */
  intervalDays?: number;
  /** 上次轮转时间 */
  lastRotatedAt?: Date;
  /** 下次轮转时间 */
  nextRotationAt?: Date;
  /** 提前提醒天数 */
  notifyBeforeDays?: number;
}

/** 凭证类型 */
export interface CredentialType {
  /** 类型ID */
  id?: string;
  /** 类型代码 */
  code?: string;
  /** 类型名称 */
  name?: string;
  /** 描述 */
  description?: string;
  /** 云服务商 */
  provider?: string;
  /** 字段Schema */
  schema?: Record<string, any>;
  /** 图标URL */
  icon?: string;
  /** 是否系统类型 */
  isSystem?: boolean;
}

/** 凭证引用信息 */
export interface CredentialReference {
  /** 资源类型：component/variable */
  resourceType?: string;
  /** 资源ID */
  resourceId?: string;
  /** 资源名称 */
  resourceName?: string;
  /** 环境ID */
  environmentId?: string;
  /** 环境名称 */
  environmentName?: string;
}

/** 使用记录 */
export interface UsageLog {
  /** 记录ID */
  id?: string;
  /** 凭证ID */
  credentialId?: string;
  /** 使用者 */
  userId?: string;
  /** 使用动作：read/inject/verify */
  action?: string;
  /** 资源类型 */
  resourceType?: string;
  /** 资源ID */
  resourceId?: string;
  /** 结果：success/denied/failed */
  result?: string;
  /** 错误信息 */
  errorMessage?: string;
  /** 使用时间 */
  createdAt?: Date;
}

/** 创建凭证请求 */
export interface CreateCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 凭证类型（必填） */
  type?: string;
  /** 凭证数据（必填） */
  data?: Record<string, any>;
  /** 使用范围（必填） */
  scope?: CredentialScope;
  /** 轮转配置（可选） */
  rotation?: RotationConfig;
  /** 过期时间（可选） */
  expiresAt?: Date;
  /** 标签（可选） */
  labels?: Record<string, string>;
}

/** 创建凭证响应 */
export interface CreateCredentialResponse {
  /** 创建的凭证信息 */
  credential?: Credential;
}

/** 获取凭证请求 */
export interface GetCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（二选一） */
  credentialId?: string;
  /** 凭证名称（二选一） */
  credentialName?: string;
}

/** 获取凭证响应 */
export interface GetCredentialResponse {
  /** 凭证信息 */
  credential?: Credential;
}

/** 获取凭证数据请求（含敏感数据） */
export interface GetCredentialDataRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
  /** 使用目的说明（必填，用于审计） */
  purpose?: string;
  /** 使用场景资源类型（可选） */
  resourceType?: string;
  /** 使用场景资源ID（可选） */
  resourceId?: string;
}

/** 获取凭证数据响应 */
export interface GetCredentialDataResponse {
  /** 凭证ID */
  credentialId?: string;
  /** 凭证类型 */
  type?: string;
  /** 解密后的凭证数据 */
  data?: Record<string, any>;
}

/** 更新凭证请求 */
export interface UpdateCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 凭证数据（可选，更新凭证内容） */
  data?: Record<string, any>;
  /** 使用范围（可选） */
  scope?: CredentialScope;
  /** 过期时间（可选） */
  expiresAt?: Date;
  /** 标签（可选） */
  labels?: Record<string, string>;
}

/** 更新凭证响应 */
export interface UpdateCredentialResponse {
  /** 更新后的凭证信息 */
  credential?: Credential;
}

/** 删除凭证请求 */
export interface DeleteCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
  /** 是否强制删除（忽略引用检查） */
  force?: boolean;
}

/** 查询凭证列表请求 */
export interface ListCredentialsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 类型过滤（可选） */
  type?: string;
  /** 云服务商过滤（可选） */
  provider?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 环境ID过滤（可选，获取可用于该环境的凭证） */
  environmentId?: string;
  /** 标签过滤（可选） */
  labels?: Record<string, string>;
  /** 关键字搜索（名称/描述） */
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

/** 查询凭证列表响应 */
export interface ListCredentialsResponse {
  /** 凭证列表 */
  credentials?: Credential[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 启用凭证请求 */
export interface EnableCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
}

/** 启用凭证响应 */
export interface EnableCredentialResponse {
  /** 更新后的凭证信息 */
  credential?: Credential;
}

/** 禁用凭证请求 */
export interface DisableCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
}

/** 禁用凭证响应 */
export interface DisableCredentialResponse {
  /** 更新后的凭证信息 */
  credential?: Credential;
}

/** 验证凭证请求 */
export interface VerifyCredentialRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
}

/** 验证凭证响应 */
export interface VerifyCredentialResponse {
  /** 是否有效 */
  valid?: boolean;
  /** 验证消息 */
  message?: string;
  /** 验证时间 */
  verifiedAt?: Date;
}

/** 获取凭证类型列表请求 */
export interface ListCredentialTypesRequest {
  /** 云服务商过滤（可选） */
  provider?: string;
}

/** 获取凭证类型列表响应 */
export interface ListCredentialTypesResponse {
  /** 类型列表 */
  types?: CredentialType[];
}

/** 获取凭证类型详情请求 */
export interface GetCredentialTypeRequest {
  /** 类型代码（必填） */
  typeCode?: string;
}

/** 获取凭证类型详情响应 */
export interface GetCredentialTypeResponse {
  /** 类型信息 */
  type?: CredentialType;
}

/** 更新轮转配置请求 */
export interface UpdateRotationConfigRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
  /** 轮转配置（必填） */
  rotation?: RotationConfig;
}

/** 更新轮转配置响应 */
export interface UpdateRotationConfigResponse {
  /** 更新后的凭证信息 */
  credential?: Credential;
}

/** 记录轮转完成请求 */
export interface RecordRotationRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
  /** 新的凭证数据（可选，同时更新凭证） */
  newData?: Record<string, any>;
}

/** 记录轮转完成响应 */
export interface RecordRotationResponse {
  /** 更新后的凭证信息 */
  credential?: Credential;
}

/** 获取待轮转凭证列表请求 */
export interface ListPendingRotationsRequest {
  /** 空间ID（可选，不传则查询所有空间） */
  spaceId?: string;
  /** 查询未来N天内需要轮转的凭证 */
  daysAhead?: number;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 获取待轮转凭证列表响应 */
export interface ListPendingRotationsResponse {
  /** 凭证列表 */
  credentials?: Credential[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 获取凭证引用列表请求 */
export interface ListCredentialReferencesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
}

/** 获取凭证引用列表响应 */
export interface ListCredentialReferencesResponse {
  /** 引用列表 */
  references?: CredentialReference[];
  /** 总数 */
  total?: number;
}

/** 检查凭证是否可删除请求 */
export interface CheckCredentialDeletableRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（必填） */
  credentialId?: string;
}

/** 检查凭证是否可删除响应 */
export interface CheckCredentialDeletableResponse {
  /** 是否可删除 */
  deletable?: boolean;
  /** 引用列表（不可删除时） */
  references?: CredentialReference[];
}

/** 记录凭证使用请求 */
export interface RecordUsageRequest {
  /** 凭证ID（必填） */
  credentialId?: string;
  /** 空间ID（必填） */
  spaceId?: string;
  /** 使用者ID（必填） */
  userId?: string;
  /** 使用动作（必填）：read/inject/verify */
  action?: string;
  /** 资源类型（可选） */
  resourceType?: string;
  /** 资源ID（可选） */
  resourceId?: string;
  /** 结果（必填）：success/denied/failed */
  result?: string;
  /** 错误信息（可选） */
  errorMessage?: string;
  /** IP地址（可选） */
  ipAddress?: string;
  /** User-Agent（可选） */
  userAgent?: string;
}

/** 查询使用记录请求 */
export interface ListUsageLogsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 凭证ID（可选） */
  credentialId?: string;
  /** 用户ID（可选） */
  userId?: string;
  /** 动作过滤（可选） */
  action?: string;
  /** 结果过滤（可选） */
  result?: string;
  /** 开始时间（可选） */
  startTime?: Date;
  /** 结束时间（可选） */
  endTime?: Date;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询使用记录响应 */
export interface ListUsageLogsResponse {
  /** 使用记录列表 */
  logs?: UsageLog[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}
