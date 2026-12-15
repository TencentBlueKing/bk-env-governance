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
import { beforeEach, describe, expect, it, vi } from 'vitest';

import * as saasClient from '@/api/saas-client';
import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';

vi.mock('@/api/saas-client', () => ({
  getSpaceWorkbenchConfig: vi.fn(),
  updateSpaceWorkbenchConfig: vi.fn(),
}));

describe('useSpaceWorkbench', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
  });

  it('开启 Avatar 视图后默认进入 Avatar 视图，仅空间管理员可切换并按空间记忆偏好', async () => {
    vi.mocked(saasClient.getSpaceWorkbenchConfig).mockResolvedValue({
      spaceId: 'space-qz',
      packId: 'scene-game-sandbox',
      packName: '游戏沙箱场景包',
      category: 'game',
      supportsAvatarView: true,
      avatarView: true,
      defaultView: 'avatar',
      isSpaceAdmin: true,
      destroyKeepZoneDefault: true,
      versionCatalog: [],
      opsScripts: [],
      availablePacks: [],
    });

    const wb = useSpaceWorkbench();
    await wb.loadConfig('space-qz', true);

    expect(wb.isAvatarView.value).toBe(true);
    expect(wb.canSwitchView.value).toBe(true);

    wb.setView('space-qz', 'default');
    expect(wb.isAvatarView.value).toBe(false);
    expect(localStorage.getItem('bkenv_space_view_pref:space-qz')).toBe('default');

    // 重新加载时保持空间管理员记忆的视图偏好
    await wb.loadConfig('space-qz', true);
    expect(wb.isAvatarView.value).toBe(false);
  });

  it('普通成员不可切换视图，始终跟随空间默认视图', async () => {
    vi.mocked(saasClient.getSpaceWorkbenchConfig).mockResolvedValue({
      spaceId: 'space-member',
      packId: 'scene-game-sandbox',
      packName: '游戏沙箱场景包',
      category: 'game',
      supportsAvatarView: true,
      avatarView: true,
      defaultView: 'avatar',
      isSpaceAdmin: false,
      destroyKeepZoneDefault: true,
      versionCatalog: [],
      opsScripts: [],
      availablePacks: [],
    });

    const wb = useSpaceWorkbench();
    await wb.loadConfig('space-member', true);

    expect(wb.isAvatarView.value).toBe(true);
    expect(wb.canSwitchView.value).toBe(false);

    wb.setView('space-member', 'default');
    expect(wb.isAvatarView.value).toBe(true);
  });

  it('保存配置关闭 Avatar 视图时自动回落默认视图并清理偏好', async () => {
    vi.mocked(saasClient.updateSpaceWorkbenchConfig).mockResolvedValue({
      spaceId: 'space-qz',
      packId: 'scene-standard',
      packName: '标准环境治理',
      category: 'standard',
      supportsAvatarView: false,
      avatarView: false,
      defaultView: 'default',
      isSpaceAdmin: true,
      destroyKeepZoneDefault: false,
      versionCatalog: [],
      opsScripts: [],
      availablePacks: [],
    });

    const wb = useSpaceWorkbench();
    await wb.saveConfig('space-qz', { packId: 'scene-standard', avatarView: false });

    expect(wb.isAvatarView.value).toBe(false);
    expect(wb.canSwitchView.value).toBe(false);
    expect(localStorage.getItem('bkenv_space_view_pref:space-qz')).toBeNull();
  });
});
