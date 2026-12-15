/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { computed, reactive, ref } from 'vue';

import {
  type UpdateSpaceWorkbenchConfigRequest,
  getSpaceWorkbenchConfig,
  updateSpaceWorkbenchConfig,
} from '@/api/saas-client';

import type { ArtifactBindings, AvatarConfig as SpaceWorkbenchConfig } from '@/views/workbench/release';

export type WorkbenchViewMode = 'avatar' | 'default';

const VIEW_PREF_PREFIX = 'bkenv_space_view_pref:';

const configBySpace = reactive<Record<string, SpaceWorkbenchConfig>>({});
const viewBySpace = reactive<Record<string, WorkbenchViewMode>>({});
const loadingBySpace = reactive<Record<string, boolean>>({});
const currentSpaceIdRef = ref('');

export function useSpaceWorkbench() {
  const currentConfig = computed<null | SpaceWorkbenchConfig>(() => {
    const id = currentSpaceIdRef.value;
    return id ? (configBySpace[id] ?? null) : null;
  });

  const activeView = computed<WorkbenchViewMode>(() => {
    const id = currentSpaceIdRef.value;
    if (!id) return 'default';
    return viewBySpace[id] ?? computeEntryView(id, configBySpace[id]);
  });

  const isAvatarView = computed(() => {
    return activeView.value === 'avatar' && Boolean(currentConfig.value?.avatarView);
  });

  const canSwitchView = computed(() => {
    return Boolean(currentConfig.value?.avatarView && currentConfig.value?.isSpaceAdmin);
  });

  const loading = computed(() => {
    const id = currentSpaceIdRef.value;
    return id ? Boolean(loadingBySpace[id]) : false;
  });

  async function loadConfig(spaceId: string, force = false): Promise<null | SpaceWorkbenchConfig> {
    const id = spaceId.trim();
    currentSpaceIdRef.value = id;
    if (!id) return null;
    if (!force && configBySpace[id]) {
      if (!viewBySpace[id]) {
        viewBySpace[id] = computeEntryView(id, configBySpace[id]);
      }
      return configBySpace[id];
    }

    loadingBySpace[id] = true;
    try {
      const cfg = await getSpaceWorkbenchConfig(id);
      configBySpace[id] = cfg;
      viewBySpace[id] = computeEntryView(id, cfg);
      return cfg;
    } catch {
      // SaaS 接口不可达时平滑降级为标准默认视图，不阻塞现有平台功能
      viewBySpace[id] = 'default';
      return null;
    } finally {
      loadingBySpace[id] = false;
    }
  }

  async function saveConfig(
    spaceId: string,
    payload: ArtifactBindings & UpdateSpaceWorkbenchConfigRequest,
  ): Promise<SpaceWorkbenchConfig> {
    const id = spaceId.trim();
    currentSpaceIdRef.value = id;
    const prevAvatarOn = Boolean(configBySpace[id]?.avatarView);
    const updated = await updateSpaceWorkbenchConfig(id, payload);
    configBySpace[id] = updated;
    if (!updated.avatarView) {
      writeStoredPref(id, null);
      viewBySpace[id] = 'default';
    } else if (!prevAvatarOn) {
      writeStoredPref(id, null);
      viewBySpace[id] = 'avatar';
    } else {
      viewBySpace[id] = computeEntryView(id, updated);
    }
    return updated;
  }

  function setView(spaceId: string, mode: WorkbenchViewMode): void {
    const id = spaceId.trim();
    const cfg = configBySpace[id];
    if (!cfg || !cfg.avatarView || !cfg.isSpaceAdmin) return;
    const next: WorkbenchViewMode = mode === 'avatar' ? 'avatar' : 'default';
    viewBySpace[id] = next;
    writeStoredPref(id, next);
  }

  function getConfigForSpace(spaceId: string): null | SpaceWorkbenchConfig {
    return configBySpace[spaceId] ?? null;
  }

  return {
    activeView,
    canSwitchView,
    currentConfig,
    getConfigForSpace,
    isAvatarView,
    loadConfig,
    loading,
    saveConfig,
    setView,
  };
}

function computeEntryView(spaceId: string, cfg: SpaceWorkbenchConfig | undefined): WorkbenchViewMode {
  if (!cfg?.avatarView) return 'default';
  if (cfg.isSpaceAdmin) {
    return readStoredPref(spaceId) ?? 'avatar';
  }
  return 'avatar';
}

function readStoredPref(spaceId: string): null | WorkbenchViewMode {
  try {
    const val = localStorage.getItem(`${VIEW_PREF_PREFIX}${spaceId}`);
    if (val === 'avatar' || val === 'default') return val;
  } catch {
    // 忽略浏览器存储受限场景
  }
  return null;
}

function writeStoredPref(spaceId: string, mode: null | WorkbenchViewMode): void {
  try {
    const key = `${VIEW_PREF_PREFIX}${spaceId}`;
    if (!mode) {
      localStorage.removeItem(key);
    } else {
      localStorage.setItem(key, mode);
    }
  } catch {
    // 忽略浏览器存储受限场景
  }
}
