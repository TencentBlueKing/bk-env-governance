/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { describe, expect, it } from 'vitest';

import { NAMESPACE_NAME_HINT_CLASS, resolveNamespaceActualName, syncNamespaceNameHint } from './namespaceNameInput';

const PREFIX_TEMPLATE = 'ieg-{bcs_project_code}-';

describe('resolveNamespaceActualName', () => {
  it('独立模式不展示提示', () => {
    expect(resolveNamespaceActualName(PREFIX_TEMPLATE, 'independent', 'myproj', 'app')).toEqual({ state: 'hidden' });
  });

  it('共享模式有项目时按模板拼出实际名称', () => {
    expect(resolveNamespaceActualName(PREFIX_TEMPLATE, 'shared', 'myproj', 'app')).toEqual({
      actualName: 'ieg-myproj-app',
      state: 'ready',
    });
  });

  it('用户已自行填了前缀时不重复叠加', () => {
    expect(resolveNamespaceActualName(PREFIX_TEMPLATE, 'shared', 'myproj', 'ieg-myproj-app')).toEqual({
      actualName: 'ieg-myproj-app',
      state: 'ready',
    });
  });

  it('共享模式未绑定项目时无法预览', () => {
    expect(resolveNamespaceActualName(PREFIX_TEMPLATE, 'shared', '', 'app')).toEqual({ state: 'unavailable' });
  });

  it('schema 未下发前缀模板时无法预览', () => {
    expect(resolveNamespaceActualName(undefined, 'shared', 'myproj', 'app')).toEqual({ state: 'unavailable' });
  });
});

describe('syncNamespaceNameHint', () => {
  it('把提示插到名称输入框所在的表单项内容区', () => {
    const root = document.createElement('div');
    root.innerHTML = '<div class="bk-form-content"><input path="name" /></div>';

    syncNamespaceNameHint(root, '实际名称：ieg-myproj-app');

    const hint = root.querySelector(`.${NAMESPACE_NAME_HINT_CLASS}`);
    expect(hint?.textContent).toBe('实际名称：ieg-myproj-app');
    expect(hint?.parentElement?.classList.contains('bk-form-content')).toBe(true);
  });

  it('无文案时移除已有提示', () => {
    const root = document.createElement('div');
    root.innerHTML =
      '<div class="bk-form-content"><input path="name" /><p class="namespace-name-hint">旧提示</p></div>';

    syncNamespaceNameHint(root, '');

    expect(root.querySelector(`.${NAMESPACE_NAME_HINT_CLASS}`)).toBeNull();
  });
});
