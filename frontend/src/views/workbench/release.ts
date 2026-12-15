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
import axios from 'axios';

import { saasClient } from '@/api/saas-client';

import type { EnvExtension, SpaceWorkbenchConfig } from '@/api/saas-client';

export interface ArtifactBindings {
  bkrepo?: { bkBizId: number; credentialId: string; project: string; repo: string };
  imagePullCredentialId?: string;
}

export type AvatarConfig = ArtifactBindings & SpaceWorkbenchConfig;

export interface AvatarManifest {
  bk_biz_id: number;
  branch: string;
  git_commit: string;
  image?: { url: string };
  package?: { artifacts: { bkrepo_path: string; name: string }[]; cfs_path: string; pack_mode: string };
  remark: string;
  tcaplus?: { bkrepo_path: string };
  version: string;
}

export interface ReleaseExtension extends EnvExtension {
  currentBuild?: string;
  releaseStatus?: string;
  releaseSyncError?: string;
  releaseTaskId?: string;
  targetBranch?: string;
  targetVersion?: string;
}

interface ArtifactPage {
  nodes: { name: string }[];
  pageNumber: number;
  pageSize: number;
  total: number;
}

export async function getArtifactManifest(spaceId: string, branch: string, version: string, signal: AbortSignal) {
  const { data } = await saasClient.get<AvatarManifest>(`${workbenchPath(spaceId)}/artifacts/manifest`, {
    params: { branch, version },
    signal,
    headers: { 'X-Silent-Error': '1' },
  });
  return data;
}

export async function listArtifactNames(spaceId: string, branch: string | undefined, signal: AbortSignal) {
  const path = `${workbenchPath(spaceId)}/artifacts/${branch ? 'versions' : 'branches'}`;
  const names = new Set<string>();
  for (let pageNumber = 1; ; pageNumber++) {
    const { data } = await saasClient.get<ArtifactPage>(path, {
      params: { branch, pageNumber, pageSize: 100 },
      signal,
      headers: { 'X-Silent-Error': '1' },
    });
    for (const node of data.nodes || []) names.add(node.name);
    if (pageNumber * data.pageSize >= data.total || !data.pageSize) return [...names];
  }
}

export function releaseErrorMessage(error: unknown) {
  if (axios.isAxiosError(error)) return String(error.response?.data?.message || error.message);
  return error instanceof Error ? error.message : String(error);
}

export async function submitAvatarRelease(
  spaceId: string,
  envId: string,
  payload: {
    allowRecreate: boolean;
    artifactName?: string;
    branch: string;
    confirmRootReset: boolean;
    gameComponentId?: string;
    sandboxComponentId?: string;
    stopBeforeUpdate: boolean;
    tcaplusComponentId?: string;
    truncate: boolean;
    version: string;
  },
) {
  const { data } = await saasClient.post<{ taskId: string; warning?: string }>(
    `${workbenchPath(spaceId)}/environments/${encodeURIComponent(envId)}/release`,
    payload,
    { headers: { 'X-Silent-Error': '1' } },
  );
  return data;
}

function workbenchPath(spaceId: string) {
  return `/saas-api/v1/spaces/${encodeURIComponent(spaceId)}/workbench`;
}
