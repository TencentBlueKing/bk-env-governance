import { describe, expect, it } from 'vitest';

import { isSameComponentType, normalizeComponentType } from '@/utils/componentType';

describe('componentType', () => {
  it('不再将 deployment 识别为受支持组件类型', () => {
    expect(normalizeComponentType('deployment')).toBe('deployment');
    expect(normalizeComponentType('部署')).toBe('部署');
    expect(isSameComponentType('部署', 'deployment')).toBe(false);
  });
});
