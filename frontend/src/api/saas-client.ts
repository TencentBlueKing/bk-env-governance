/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import axios, { type AxiosError, type AxiosInstance, type AxiosResponse } from 'axios';
import { Message } from 'bkui-vue';

import { handleUnauthorized } from '@/utils/auth';
import { env } from '@/utils/env';

import type { AvatarTemplateBlueprint } from '@/views/workbench/avatarTemplate';

export interface AvatarTemplateDetail {
  blueprint: AvatarTemplateBlueprint;
  template: Record<string, unknown>;
}

interface AvatarTemplateEnvelope {
  data: AvatarTemplateDetail;
}

export interface VersionEntry {
  build: string;
  image: string;
  schemaNote?: string;
  schemaPath: string;
  versionLine: string;
}

export interface ScriptEntry {
  cmd: string;
  key: string;
  label: string;
}

export interface TcaplusTemplateConfig {
  appId: number;
  max: number;
  min: number;
  setId: number;
}

export interface PackSpec {
  description?: string;
  opsScripts?: ScriptEntry[];
  supportsAvatarView: boolean;
  tcaplusTemplate?: TcaplusTemplateConfig;
  versionCatalog?: VersionEntry[];
}

export interface ScenePackView {
  category: string;
  code: string;
  defaultView: 'avatar' | 'default' | string;
  enabled: boolean;
  name: string;
  packId: string;
  spec: PackSpec;
  supportsAvatarView: boolean;
  version: number;
}

export interface SpaceWorkbenchConfig {
  availablePacks: ScenePackView[];
  avatarView: boolean;
  category: string;
  defaultView: 'avatar' | 'default';
  destroyKeepZoneDefault: boolean;
  isSpaceAdmin: boolean;
  opsScripts: ScriptEntry[];
  packId: string;
  packName: string;
  spaceId: string;
  supportsAvatarView: boolean;
  tcaplusTemplate?: TcaplusTemplateConfig;
  versionCatalog: VersionEntry[];
}

export interface UpdateSpaceWorkbenchConfigRequest {
  avatarView?: boolean;
  destroyKeepZoneDefault?: boolean;
  opsScripts?: ScriptEntry[];
  packId: string;
  tcaplusTemplate?: TcaplusTemplateConfig;
  versionCatalog?: VersionEntry[];
}

export interface EnvExtension {
  bizEnvKey: string;
  currentVerLine: string;
  envId: string;
  lastTaskId: string;
  packId: string;
  spaceId: string;
  tags: string[];
  updatedAt: string;
  updatedBy: string;
}

export interface UpsertEnvExtensionRequest {
  bizEnvKey?: string;
  currentVerLine?: string;
  lastTaskId?: string;
  packId?: string;
  tags?: string[];
}

export interface ZoneReservation {
  app_id: number;
  biz_env_key: string;
  claimed_env_id?: string;
  created_at: string;
  created_by: string;
  expire_at: string;
  id?: number;
  reservation_id: string;
  schema_meta: string;
  set_id: number;
  source_env_id: string;
  space_id: string;
  status: string;
  zone_id: number;
}

export interface CreateZoneReservationRequest {
  appId: number;
  bizEnvKey: string;
  schemaMeta?: string;
  setId: number;
  sourceEnvId: string;
  zoneId: number;
}

export interface ReleaseEnvRequest {
  allowRecreate?: boolean;
  gameComponentId?: string;
  stopBeforeUpdate?: boolean;
  tcaplusComponentId?: string;
  truncate?: boolean;
  versionLine: string;
}

export interface ReleaseEnvResponse {
  orderedSteps: unknown[];
  taskId: string;
  versionLine: string;
}

export interface WorkbenchActionRequest {
  actionName?: string;
  actionType: 'clear' | 'process' | 'rebuild' | 'script' | 'truncate';
  componentId: string;
  params?: Record<string, unknown>;
  postAction?: 'reload' | 'restart';
}

export interface WorkbenchActionResponse {
  result?: Record<string, unknown>;
  taskId: string;
}

export interface SaasMetaResponse {
  bkenv_mode: string;
  database_enabled: boolean;
  external_services: string[];
  service: string;
  version: string;
}

export const saasClient: AxiosInstance = axios.create({
  baseURL: '',
  timeout: 30000,
  withCredentials: true,
  xsrfCookieName: env.csrfCookieName,
  xsrfHeaderName: env.csrfHeaderName,
  headers: {
    'Content-Type': 'application/json',
  },
});

saasClient.interceptors.request.use(config => {
  if (config.headers) {
    config.headers['X-Request-Id'] = `${Date.now()}-${Math.random().toString(36).slice(2, 11)}`;
  }
  return config;
});

saasClient.interceptors.response.use(
  (response: AxiosResponse) => response,
  (error: AxiosError<{ code?: string; message?: string }>) => {
    const status = error.response?.status ?? 0;
    const message = error.response?.data?.message || error.message || '请求失败';
    if (status === 401) {
      handleUnauthorized(message);
    } else if (status >= 400 && error.config?.headers?.['X-Silent-Error'] !== '1') {
      Message({ theme: 'error', message });
    }
    return Promise.reject(error);
  },
);

export async function getSaasMeta(): Promise<SaasMetaResponse> {
  const { data } = await saasClient.get<SaasMetaResponse>('/saas-api/v1/meta', {
    headers: { 'X-Silent-Error': '1' },
  });
  return data;
}

export async function listScenePacks(): Promise<ScenePackView[]> {
  const { data } = await saasClient.get<{ scenePacks: ScenePackView[] }>('/saas-api/v1/scene-packs');
  return data.scenePacks || [];
}

export async function getSpaceWorkbenchConfig(spaceId: string): Promise<SpaceWorkbenchConfig> {
  const { data } = await saasClient.get<SpaceWorkbenchConfig>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/config`,
    { headers: { 'X-Silent-Error': '1' } },
  );
  return data;
}

export async function updateSpaceWorkbenchConfig(
  spaceId: string,
  payload: UpdateSpaceWorkbenchConfigRequest,
): Promise<SpaceWorkbenchConfig> {
  const { data } = await saasClient.put<SpaceWorkbenchConfig>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/config`,
    payload,
  );
  return data;
}

function avatarTemplatesPath(spaceId: string, templateId?: string) {
  const path = `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/templates`;
  return templateId ? `${path}/${encodeURIComponent(templateId)}` : path;
}

const avatarTemplateRequestConfig = { headers: { 'X-Silent-Error': '1' } };

export async function getAvatarTemplate(spaceId: string, templateId: string): Promise<AvatarTemplateDetail> {
  const { data } = await saasClient.get<AvatarTemplateEnvelope>(
    avatarTemplatesPath(spaceId, templateId),
    avatarTemplateRequestConfig,
  );
  return data.data;
}

export async function createAvatarTemplate(
  spaceId: string,
  blueprint: AvatarTemplateBlueprint,
): Promise<AvatarTemplateDetail> {
  const { data } = await saasClient.post<AvatarTemplateEnvelope>(
    avatarTemplatesPath(spaceId),
    blueprint,
    avatarTemplateRequestConfig,
  );
  return data.data;
}

export async function updateAvatarTemplate(
  spaceId: string,
  templateId: string,
  blueprint: AvatarTemplateBlueprint,
): Promise<AvatarTemplateDetail> {
  const { data } = await saasClient.put<AvatarTemplateEnvelope>(
    avatarTemplatesPath(spaceId, templateId),
    blueprint,
    avatarTemplateRequestConfig,
  );
  return data.data;
}

export async function listEnvExtensions(spaceId: string): Promise<EnvExtension[]> {
  const { data } = await saasClient.get<{ extensions: EnvExtension[] }>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/extensions`,
    { headers: { 'X-Silent-Error': '1' } },
  );
  return data.extensions || [];
}

export async function upsertEnvExtension(
  spaceId: string,
  envId: string,
  payload: UpsertEnvExtensionRequest,
): Promise<EnvExtension> {
  const { data } = await saasClient.put<EnvExtension>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/environments/${encodeURIComponent(envId)}/extension`,
    payload,
  );
  return data;
}

export async function releaseWorkbenchEnvironment(
  spaceId: string,
  envId: string,
  payload: ReleaseEnvRequest,
): Promise<ReleaseEnvResponse> {
  const { data } = await saasClient.post<ReleaseEnvResponse>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/environments/${encodeURIComponent(envId)}/release`,
    payload,
  );
  return data;
}

export async function executeWorkbenchAction(
  spaceId: string,
  envId: string,
  payload: WorkbenchActionRequest,
): Promise<WorkbenchActionResponse> {
  const { data } = await saasClient.post<WorkbenchActionResponse>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/environments/${encodeURIComponent(envId)}/actions`,
    payload,
  );
  return data;
}

export async function listZoneReservations(spaceId: string): Promise<ZoneReservation[]> {
  const { data } = await saasClient.get<{ reservations: ZoneReservation[] }>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/reservations`,
    { headers: { 'X-Silent-Error': '1' } },
  );
  return data.reservations || [];
}

export async function createZoneReservation(
  spaceId: string,
  payload: CreateZoneReservationRequest,
): Promise<ZoneReservation> {
  const { data } = await saasClient.post<ZoneReservation>(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/reservations`,
    payload,
  );
  return data;
}

export async function releaseZoneReservation(spaceId: string, reservationId: string): Promise<void> {
  await saasClient.delete(
    `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench/reservations/${encodeURIComponent(reservationId)}`,
  );
}
