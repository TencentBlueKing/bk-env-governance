/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 *
 * License for 蓝鲸智云PaaS平台 (BlueKing PaaS):
 *
 * ---------------------------------------------------
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated
 * documentation files (the "Software"), to deal in the Software without restriction, including without limitation
 * the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and
 * to permit persons to whom the Software is furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or substantial portions of
 * the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO
 * THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF
 * CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */
export type StatusTheme = '' | 'danger' | 'default' | 'info' | 'success' | 'warning';

export const THEME_COLORS: Record<StatusTheme, string> = {
  success: '#2dcb56',
  warning: '#ff9c01',
  danger: '#ea3636',
  default: '#979ba5',
  info: '#3a84ff',
  '': '#3a84ff',
};

export const DEFAULT_STATUS_COLORS: Record<string, string> = {
  running: THEME_COLORS.success,
  deployed: THEME_COLORS.success,
  partial_running: THEME_COLORS.warning,
  creating: THEME_COLORS.warning,
  deploying: THEME_COLORS.warning,
  delete_failed: THEME_COLORS.danger,
  deleting: THEME_COLORS.warning,
  out_of_sync: THEME_COLORS.warning,
  failed: THEME_COLORS.danger,
  error: THEME_COLORS.danger,
  stopped: THEME_COLORS.default,
  archived: THEME_COLORS.default,
  undeployed: THEME_COLORS.info,
  pending: THEME_COLORS.warning,
  pending_remove: THEME_COLORS.danger,
  unknown: '#c4c6cc',
};

export const FALLBACK_COLOR = '#c4c6cc';

export const STATUS_TEXT_KEYS: Record<string, string> = {
  creating: '创建中',
  deploying: '部署中',
  running: '运行中',
  partial_running: '部分运行',
  stopped: '已停止',
  failed: '失败',
  delete_failed: '删除失败',
  deleting: '删除中',
  archived: '已归档',
  undeployed: '未部署',
  out_of_sync: '未同步',
  deployed: '已部署',
  error: '异常',
  pending: '待部署',
  pending_remove: '待删除',
  unknown: '未知',
};

export const STATUS_COLOR_CLASS: Record<string, string> = {
  running: 'text-[#2dcb56]',
  deployed: 'text-[#2dcb56]',
  partial_running: 'text-[#ff9c01]',
  creating: 'text-[#ff9c01]',
  deploying: 'text-[#ff9c01]',
  deleting: 'text-[#ff9c01]',
  out_of_sync: 'text-[#ff9c01]',
  failed: 'text-[#ea3636]',
  error: 'text-[#ea3636]',
  stopped: 'text-[#979ba5]',
  archived: 'text-[#979ba5]',
  undeployed: 'text-[#3a84ff]',
  pending: 'text-[#3a84ff]',
  pending_remove: 'text-[#ea3636]',
  unknown: 'text-[#c4c6cc]',
};

export const STATUS_THEME_MAP: Record<string, StatusTheme> = {
  creating: 'warning',
  deploying: 'warning',
  running: 'success',
  partial_running: 'warning',
  stopped: 'default',
  failed: 'danger',
  deleting: 'warning',
  archived: 'default',
  undeployed: 'info',
  out_of_sync: 'warning',
  deployed: 'success',
  error: 'danger',
  pending: 'warning',
  pending_remove: 'danger',
  unknown: 'info',
};

export function resolveStatusColor(status: string, colorMap?: Record<string, string>, theme?: StatusTheme): string {
  if (theme) return THEME_COLORS[theme];
  const map = colorMap ?? DEFAULT_STATUS_COLORS;
  return map[status.toLowerCase()] ?? FALLBACK_COLOR;
}

export function resolveStatusColorClass(status: string | undefined): string {
  const key = (status || 'unknown').toLowerCase();
  return STATUS_COLOR_CLASS[key] || 'text-[#3a84ff]';
}

export function resolveStatusText(status: string | undefined, t: (key: string) => string = k => k): string {
  const key = (status || 'unknown').toLowerCase();
  return t(STATUS_TEXT_KEYS[key] ?? t('未知'));
}

export function resolveStatusTheme(status: string | undefined): StatusTheme {
  const key = (status || '').toLowerCase();
  return STATUS_THEME_MAP[key] ?? 'info';
}
