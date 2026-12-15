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

import { CreateSpace } from '@/api/spaceservice/api';
import { BCS_SOURCE_BIND, BCS_SOURCE_CREATE } from '@/constants/bcs';

import type { CreateSpaceBcsProject, CreateSpaceRequest, CreateSpaceResponse } from '@/api/spaceservice/types';

export { BCS_SOURCE_BIND, BCS_SOURCE_CREATE, BCS_SOURCE_NONE } from '@/constants/bcs';

/** 创建空间可同步轮询 BCS，须长于后端轮询超时、短于网关 WriteTimeout（120s）。 */
export const CREATE_SPACE_TIMEOUT_MS = 110_000;

export function buildCreatedBcsProjectCode(spaceName: string): string {
  return `bkenv-${spaceName}`;
}

export function buildCreateSpaceBcsProject(sourceType: string, projectCode: string): CreateSpaceBcsProject | undefined {
  if (!projectCode) {
    return undefined;
  }
  if (sourceType === BCS_SOURCE_BIND) {
    return { projectCode, sourceType: BCS_SOURCE_BIND };
  }
  if (sourceType === BCS_SOURCE_CREATE) {
    return { projectCode, sourceType: BCS_SOURCE_CREATE };
  }
  return undefined;
}

export async function submitCreateSpace(request: CreateSpaceRequest): Promise<CreateSpaceResponse> {
  return CreateSpace(request, {
    timeout: CREATE_SPACE_TIMEOUT_MS,
    // 中断会留下已建好但未绑定的 BCS 项目，同名重试被 AlreadyExists 卡死，故不随路由取消。
    cancelOnRouteChange: false,
  });
}
