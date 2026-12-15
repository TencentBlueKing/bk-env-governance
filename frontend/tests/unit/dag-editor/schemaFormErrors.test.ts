import { describe, expect, it } from 'vitest';

import { findVisibleSchemaFormErrorTips } from '@/components/dag-editor/editor/schemaFormErrors';

describe('findVisibleSchemaFormErrorTips', () => {
  it('returns null when root is empty', () => {
    expect(findVisibleSchemaFormErrorTips(null)).toBeNull();
    expect(findVisibleSchemaFormErrorTips(undefined)).toBeNull();
  });

  it('ignores error tips under display:none containers', () => {
    const root = document.createElement('div');
    const hiddenItem = document.createElement('div');
    hiddenItem.style.display = 'none';
    const hiddenTip = document.createElement('div');
    hiddenTip.className = 'bk-schema-form-item__error-tips';
    hiddenTip.textContent = 'must be integer';
    hiddenItem.appendChild(hiddenTip);
    root.appendChild(hiddenItem);

    expect(findVisibleSchemaFormErrorTips(root)).toBeNull();
  });

  it('returns the first visible error tip', () => {
    const root = document.createElement('div');

    const hiddenItem = document.createElement('div');
    hiddenItem.style.display = 'none';
    const hiddenTip = document.createElement('div');
    hiddenTip.className = 'bk-schema-form-item__error-tips';
    hiddenItem.appendChild(hiddenTip);
    root.appendChild(hiddenItem);

    const visibleItem = document.createElement('div');
    const visibleTip = document.createElement('div');
    visibleTip.className = 'bk-schema-form-item__error-tips';
    visibleTip.textContent = '必填项';
    visibleItem.appendChild(visibleTip);
    root.appendChild(visibleItem);

    expect(findVisibleSchemaFormErrorTips(root)).toBe(visibleTip);
  });
});
