import { describe, expect, it, vi } from 'vitest';

import {
  DEFAULT_SPACE_LIST_VIEW_MODE,
  loadSpaceListViewMode,
  saveSpaceListViewMode,
  SPACE_LIST_VIEW_STORAGE_KEY,
} from '@/views/home/spaceListView';

const createStorage = (initial: Record<string, string> = {}) => {
  const data = new Map(Object.entries(initial));
  return {
    getItem: vi.fn((key: string) => data.get(key) ?? null),
    setItem: vi.fn((key: string, value: string) => {
      data.set(key, value);
    }),
  };
};

describe('空间列表视图偏好', () => {
  it('无记录时默认使用表格视图', () => {
    expect(DEFAULT_SPACE_LIST_VIEW_MODE).toBe('table');
    expect(loadSpaceListViewMode(createStorage())).toBe('table');
  });

  it('读取已记住的卡片视图', () => {
    expect(loadSpaceListViewMode(createStorage({ [SPACE_LIST_VIEW_STORAGE_KEY]: 'card' }))).toBe('card');
  });

  it('存储值非法时回落到表格视图', () => {
    expect(loadSpaceListViewMode(createStorage({ [SPACE_LIST_VIEW_STORAGE_KEY]: 'grid' }))).toBe('table');
  });

  it('写入视图偏好后可再次读取', () => {
    const storage = createStorage();
    saveSpaceListViewMode('card', storage);
    expect(storage.setItem).toHaveBeenCalledWith(SPACE_LIST_VIEW_STORAGE_KEY, 'card');
    expect(loadSpaceListViewMode(storage)).toBe('card');
  });

  it('存储不可用时静默降级', () => {
    const broken = {
      getItem: () => {
        throw new Error('SecurityError');
      },
      setItem: () => {
        throw new Error('QuotaExceededError');
      },
    };
    expect(loadSpaceListViewMode(broken)).toBe('table');
    expect(() => saveSpaceListViewMode('card', broken)).not.toThrow();
  });
});
