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

/** 成员信息 */
export interface Member {
  /** 成员记录ID */
  id?: string;
  /** 空间ID */
  spaceId?: string;
  /** 用户ID */
  userId?: string;
  /** 用户名称 */
  userName?: string;
  /** 用户邮箱 */
  userEmail?: string;
  /** 角色代码 */
  role?: string;
  /** 权限范围 */
  scope?: MemberScope;
  /** 成员状态 */
  status?: string;
  /** 邀请人 */
  invitedBy?: string;
  /** 加入时间 */
  joinedAt?: Date;
  /** 过期时间 */
  expiresAt?: Date;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
}

/** 成员权限范围 */
export interface MemberScope {
  /** 范围类型：space/environment */
  type?: string;
  /** 授权的环境ID列表 */
  environmentIds?: string[];
}

/** 角色信息 */
export interface Role {
  /** 角色ID */
  id?: string;
  /** 角色代码 */
  code?: string;
  /** 角色名称 */
  name?: string;
  /** 角色描述 */
  description?: string;
  /** 适用范围类型 */
  scopeType?: string;
  /** 权限列表 */
  permissions?: string[];
  /** 是否系统角色 */
  isSystem?: boolean;
}

/** 添加成员请求 */
export interface AddMemberRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
  /** 用户名称（必填） */
  userName?: string;
  /** 用户邮箱（可选） */
  userEmail?: string;
  /** 角色代码（必填） */
  role?: string;
  /** 权限范围（必填） */
  scope?: MemberScope;
  /** 过期时间（可选，用于临时授权） */
  expiresAt?: Date;
}

/** 添加成员响应 */
export interface AddMemberResponse {
  /** 添加的成员信息 */
  member?: Member;
}

/** 移除成员请求 */
export interface RemoveMemberRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
}

/** 获取成员请求 */
export interface GetMemberRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
}

/** 获取成员响应 */
export interface GetMemberResponse {
  /** 成员信息 */
  member?: Member;
}

/** 更新成员请求 */
export interface UpdateMemberRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
  /** 新角色代码（可选） */
  role?: string;
  /** 新权限范围（可选） */
  scope?: MemberScope;
  /** 新过期时间（可选） */
  expiresAt?: Date;
}

/** 更新成员响应 */
export interface UpdateMemberResponse {
  /** 更新后的成员信息 */
  member?: Member;
}

/** 查询成员列表请求 */
export interface ListMembersRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 角色过滤（可选） */
  role?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 环境ID过滤（可选，查询有权访问该环境的成员） */
  environmentId?: string;
  /** 关键字搜索（用户名/邮箱） */
  keyword?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询成员列表响应 */
export interface ListMembersResponse {
  /** 成员列表 */
  members?: Member[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 批量添加成员请求 */
export interface BatchAddMembersRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 待添加的成员列表 */
  members?: AddMemberItem[];
}

/** 批量添加成员项 */
export interface AddMemberItem {
  /** 用户ID */
  userId?: string;
  /** 用户名称 */
  userName?: string;
  /** 用户邮箱 */
  userEmail?: string;
  /** 角色代码 */
  role?: string;
  /** 权限范围 */
  scope?: MemberScope;
}

/** 批量添加成员响应 */
export interface BatchAddMembersResponse {
  /** 成功数量 */
  successCount?: number;
  /** 失败数量 */
  failedCount?: number;
  /** 详细结果 */
  results?: BatchAddMemberResult[];
}

/** 批量添加结果项 */
export interface BatchAddMemberResult {
  /** 用户ID */
  userId?: string;
  /** 是否成功 */
  success?: boolean;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误信息（失败时） */
  errorMessage?: string;
  /** 成员信息（成功时） */
  member?: Member;
}

/** 批量移除成员请求 */
export interface BatchRemoveMembersRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID列表 */
  userIds?: string[];
}

/** 批量移除成员响应 */
export interface BatchRemoveMembersResponse {
  /** 成功数量 */
  successCount?: number;
  /** 失败数量 */
  failedCount?: number;
  /** 详细结果 */
  results?: BatchRemoveMemberResult[];
}

/** 批量移除结果项 */
export interface BatchRemoveMemberResult {
  /** 用户ID */
  userId?: string;
  /** 是否成功 */
  success?: boolean;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误信息（失败时） */
  errorMessage?: string;
}

/** 获取角色列表请求 */
export interface ListRolesRequest {
  /** 范围类型过滤（可选）：space/environment */
  scopeType?: string;
}

/** 获取角色列表响应 */
export interface ListRolesResponse {
  /** 角色列表 */
  roles?: Role[];
}

/** 获取角色详情请求 */
export interface GetRoleRequest {
  /** 角色代码（必填） */
  roleCode?: string;
}

/** 获取角色详情响应 */
export interface GetRoleResponse {
  /** 角色信息 */
  role?: Role;
}

/** 权限校验请求 */
export interface CheckPermissionRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
  /** 权限代码（必填） */
  permission?: string;
  /** 资源类型（可选）：space/environment/component */
  resourceType?: string;
  /** 资源ID（可选） */
  resourceId?: string;
}

/** 权限校验响应 */
export interface CheckPermissionResponse {
  /** 是否允许 */
  allowed?: boolean;
  /** 用户角色 */
  role?: string;
  /** 拒绝原因（不允许时） */
  deniedReason?: string;
}

/** 批量权限校验请求 */
export interface BatchCheckPermissionsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
  /** 待检查的权限列表 */
  checks?: PermissionCheckItem[];
}

/** 权限检查项 */
export interface PermissionCheckItem {
  /** 权限代码 */
  permission?: string;
  /** 资源类型 */
  resourceType?: string;
  /** 资源ID */
  resourceId?: string;
}

/** 批量权限校验响应 */
export interface BatchCheckPermissionsResponse {
  /** 检查结果列表 */
  results?: PermissionCheckResult[];
}

/** 权限检查结果 */
export interface PermissionCheckResult {
  /** 权限代码 */
  permission?: string;
  /** 资源类型 */
  resourceType?: string;
  /** 资源ID */
  resourceId?: string;
  /** 是否允许 */
  allowed?: boolean;
}

/** 获取用户权限列表请求 */
export interface GetUserPermissionsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
  /** 环境ID（可选，获取特定环境的权限） */
  environmentId?: string;
}

/** 获取用户权限列表响应 */
export interface GetUserPermissionsResponse {
  /** 用户角色 */
  role?: string;
  /** 权限范围 */
  scope?: MemberScope;
  /** 权限列表 */
  permissions?: string[];
}

/** 获取用户所属空间列表请求 */
export interface ListUserSpacesRequest {
  /** 用户ID（必填） */
  userId?: string;
  /** 角色过滤（可选） */
  role?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 获取用户所属空间列表响应 */
export interface ListUserSpacesResponse {
  /** 空间列表 */
  spaces?: UserSpaceInfo[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 用户空间信息 */
export interface UserSpaceInfo {
  /** 空间ID */
  spaceId?: string;
  /** 空间名称 */
  spaceName?: string;
  /** 用户角色 */
  role?: string;
  /** 权限范围 */
  scope?: MemberScope;
  /** 加入时间 */
  joinedAt?: Date;
}

/** 获取用户可访问环境列表请求 */
export interface ListUserEnvironmentsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 用户ID（必填） */
  userId?: string;
}

/** 获取用户可访问环境列表响应 */
export interface ListUserEnvironmentsResponse {
  /** 环境列表 */
  environments?: UserEnvironmentInfo[];
}

/** 用户环境信息 */
export interface UserEnvironmentInfo {
  /** 环境ID */
  environmentId?: string;
  /** 环境名称 */
  environmentName?: string;
  /** 该环境的权限列表 */
  permissions?: string[];
}
