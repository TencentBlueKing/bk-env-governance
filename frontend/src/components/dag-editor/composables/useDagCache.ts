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

import { onBeforeUnmount, ref } from 'vue';

import { hasServerId, normalizeDagNodeSizeForHooks } from './helpers';
import { hasDagTopologyDifference } from '@/utils/dag/cacheCompare';

import type { DagEdge, DagEditorCache, DagNode, ViewportState } from '../types';
import type { DagEditorContext } from './context';

const CACHE_KEY_PREFIX = 'dag_editor_cache_';
const CACHE_FORMAT_VERSION = 3;
const DEFAULT_CACHE_TTL_MS = 7 * 24 * 60 * 60 * 1000;

const buildCacheKey = (spaceId: string, environmentId: string): string => {
  if (!spaceId || !environmentId) return '';
  return `${CACHE_KEY_PREFIX}${spaceId}_${environmentId}`;
};

const buildLegacyCacheKey = (environmentId: string): string => {
  if (!environmentId) return '';
  return `${CACHE_KEY_PREFIX}${environmentId}`;
};

const parseAndValidateCache = (
  raw: null | string,
  key: string,
  environmentId: string,
  spaceId: string,
): DagEditorCache | null => {
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as Partial<DagEditorCache>;
    if (parsed.formatVersion !== CACHE_FORMAT_VERSION) {
      localStorage.removeItem(key);
      return null;
    }
    const isContextMatched = parsed.environmentId === environmentId && parsed.spaceId === spaceId;
    if (!isContextMatched) {
      localStorage.removeItem(key);
      return null;
    }
    if (parsed.expiresAt && Date.now() > parsed.expiresAt) {
      localStorage.removeItem(key);
      return null;
    }
    return parsed as DagEditorCache;
  } catch {
    localStorage.removeItem(key);
    return null;
  }
};

const readCache = (spaceId: string, environmentId: string): DagEditorCache | null => {
  const key = buildCacheKey(spaceId, environmentId);
  if (!key) return null;
  const currentCache = parseAndValidateCache(localStorage.getItem(key), key, environmentId, spaceId);
  if (currentCache) return currentCache;

  const legacyKey = buildLegacyCacheKey(environmentId);
  if (!legacyKey || legacyKey === key) return null;
  const legacyCache = parseAndValidateCache(localStorage.getItem(legacyKey), legacyKey, environmentId, spaceId);
  if (!legacyCache) return null;

  localStorage.setItem(key, JSON.stringify(legacyCache));
  localStorage.removeItem(legacyKey);
  return legacyCache;
};

interface PersistCacheData {
  allNodes: DagNode[];
  edges: DagEdge[];
  nodes: DagNode[];
  recycledNodes?: DagNode[];
  version: number;
  viewport: ViewportState;
}

export const persistCache = (
  spaceId: string,
  environmentId: string,
  data: PersistCacheData,
  cacheTtlMs = DEFAULT_CACHE_TTL_MS,
) => {
  const key = buildCacheKey(spaceId, environmentId);
  if (!key) return;
  const payload: DagEditorCache = {
    formatVersion: CACHE_FORMAT_VERSION,
    environmentId,
    spaceId,
    version: data.version,
    lastModified: Date.now(),
    expiresAt: Date.now() + cacheTtlMs,
    nodes: data.nodes,
    edges: data.edges,
    allNodes: data.allNodes,
    ...(data.recycledNodes ? { recycledNodes: data.recycledNodes } : {}),
    viewport: data.viewport,
  };
  localStorage.setItem(key, JSON.stringify(payload));
};

export const clearCacheStorage = (spaceId: string, environmentId: string) => {
  const key = buildCacheKey(spaceId, environmentId);
  if (key) localStorage.removeItem(key);
  const legacyKey = buildLegacyCacheKey(environmentId);
  if (legacyKey) localStorage.removeItem(legacyKey);
};

export function useDagCache(ctx: DagEditorContext) {
  const hasCache = ref(false);
  const cacheSnapshot = ref<DagEditorCache | null>(null);
  let cacheTimer: null | number = null;
  let autoSaveTimer: null | number = null;

  const persistCurrentState = () => {
    persistCache(ctx.spaceId.value, ctx.environmentId.value, {
      allNodes: ctx.allNodes.value,
      nodes: ctx.nodes.value,
      recycledNodes: ctx.recycledNodes.value,
      edges: ctx.edges.value,
      version: ctx.version.value,
      viewport: ctx.viewport.value,
    });
  };

  const scheduleCacheSave = () => {
    if (!ctx.spaceId.value || !ctx.environmentId.value) return;
    if (!ctx.isDirty.value) {
      if (cacheTimer) {
        window.clearTimeout(cacheTimer);
        cacheTimer = null;
      }
      return;
    }
    if (cacheTimer) window.clearTimeout(cacheTimer);
    cacheTimer = window.setTimeout(() => {
      persistCurrentState();
      cacheTimer = null;
    }, 500);
  };

  const startAutoSave = () => {
    stopAutoSave();
    autoSaveTimer = window.setInterval(() => {
      if (ctx.isDirty.value && ctx.spaceId.value && ctx.environmentId.value) persistCurrentState();
    }, 30_000);
  };

  const stopAutoSave = () => {
    if (autoSaveTimer !== null) {
      window.clearInterval(autoSaveTimer);
      autoSaveTimer = null;
    }
  };

  const flushCache = () => {
    if (cacheTimer) {
      window.clearTimeout(cacheTimer);
      cacheTimer = null;
    }
    if (ctx.isDirty.value && ctx.spaceId.value && ctx.environmentId.value) persistCurrentState();
  };

  const checkCacheState = () => {
    const nextCache = readCache(ctx.spaceId.value, ctx.environmentId.value);
    const hasDifference = nextCache
      ? hasDagTopologyDifference(nextCache, {
          allNodes: ctx.allNodes.value,
          nodes: ctx.nodes.value,
          edges: ctx.edges.value,
        })
      : false;
    if (nextCache && !hasDifference) {
      clearCacheStorage(ctx.spaceId.value, ctx.environmentId.value);
      cacheSnapshot.value = null;
      hasCache.value = false;
      return;
    }
    cacheSnapshot.value = nextCache;
    hasCache.value = !!nextCache;
  };

  const restoreCache = (renderGraph: () => void) => {
    if (!cacheSnapshot.value) return;
    const snap = cacheSnapshot.value;
    const normalizedNodes = (snap.nodes || []).map(normalizeDagNodeSizeForHooks);
    const activeNodeIds = new Set(normalizedNodes.map(n => n.id));
    const allSource = snap.allNodes && snap.allNodes.length > 0 ? snap.allNodes : snap.nodes || [];
    const normalizedAllNodes = allSource.map(normalizeDagNodeSizeForHooks);

    // 同步恢复回收站：优先使用缓存里的 recycledNodes；兼容旧缓存时从服务端已加载节点与 allNodes 中推导
    let restoredRecycled: DagNode[] = [];
    if (Array.isArray(snap.recycledNodes)) {
      restoredRecycled = snap.recycledNodes.filter(n => !activeNodeIds.has(n.id)).map(normalizeDagNodeSizeForHooks);
    } else {
      const candidatePool = [...ctx.allNodes.value, ...normalizedAllNodes];
      const seen = new Set<string>();
      for (const node of candidatePool) {
        if (activeNodeIds.has(node.id) || seen.has(node.id)) continue;
        if (hasServerId(node)) {
          seen.add(node.id);
          restoredRecycled.push(normalizeDagNodeSizeForHooks(node));
        }
      }
    }

    ctx.nodes.value = normalizedNodes;
    ctx.recycledNodes.value = restoredRecycled;
    const mergedAllNodesMap = new Map<string, DagNode>();
    for (const node of [...normalizedAllNodes, ...restoredRecycled, ...normalizedNodes]) {
      mergedAllNodesMap.set(node.id, node);
    }
    ctx.allNodes.value = Array.from(mergedAllNodesMap.values());
    ctx.edges.value = cacheSnapshot.value.edges || [];
    ctx.viewport.value = cacheSnapshot.value.viewport || { zoom: 1, panX: 0, panY: 0 };
    ctx.version.value = cacheSnapshot.value.version || 0;
    ctx.isDirty.value = true;
    renderGraph();
    ctx.canvas.value?.applyViewport(ctx.viewport.value);
    hasCache.value = false;
  };

  const discardCache = () => {
    if (cacheTimer) {
      window.clearTimeout(cacheTimer);
      cacheTimer = null;
    }
    clearCacheStorage(ctx.spaceId.value, ctx.environmentId.value);
    hasCache.value = false;
    cacheSnapshot.value = null;
  };

  ctx.on('cache:schedule', scheduleCacheSave);

  onBeforeUnmount(() => {
    ctx.off('cache:schedule', scheduleCacheSave);
  });

  return {
    hasCache,
    checkCacheState,
    restoreCache,
    discardCache,
    startAutoSave,
    stopAutoSave,
    flushCache,
  };
}
