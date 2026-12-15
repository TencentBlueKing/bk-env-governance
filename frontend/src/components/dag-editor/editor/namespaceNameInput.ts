/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
export const NAMESPACE_NAME_HINT_CLASS = 'namespace-name-hint';

const BCS_PROJECT_CODE_PLACEHOLDER = '{bcs_project_code}';

/** hidden：独立模式不展示；ready：已能算出实际名；unavailable：共享模式但拿不到前缀 */
export type NamespaceActualName =
  | { actualName: string; state: 'ready' }
  | { state: 'hidden' }
  | { state: 'unavailable' };

/**
 * 按 schema 下发的前缀模板推导共享模式下的实际 Kubernetes 名称。
 * 与后端 resolveNamespaceName 同口径：用户已自行填了前缀时不再叠加。
 */
export function resolveNamespaceActualName(
  prefixTemplate: unknown,
  clusterMode: unknown,
  bcsProjectCode: unknown,
  name: unknown,
): NamespaceActualName {
  if (clusterMode !== 'shared') {
    return { state: 'hidden' };
  }

  const template = typeof prefixTemplate === 'string' ? prefixTemplate : '';
  const code = typeof bcsProjectCode === 'string' ? bcsProjectCode : '';
  if (!template || !code) {
    return { state: 'unavailable' };
  }

  const prefix = template.replaceAll(BCS_PROJECT_CODE_PLACEHOLDER, code);
  const shortName = typeof name === 'string' ? name : '';
  return { actualName: shortName.startsWith(prefix) ? shortName : `${prefix}${shortName}`, state: 'ready' };
}

export function syncNamespaceNameHint(root: HTMLElement | null | undefined, text: string): void {
  if (!root) {
    return;
  }

  const stale = root.querySelectorAll(`.${NAMESPACE_NAME_HINT_CLASS}`);
  const input = root.querySelector('[path="name"]');
  const content = input?.closest('.bk-form-content');
  if (!content || !text) {
    stale.forEach(el => el.remove());
    return;
  }

  stale.forEach(el => {
    if (el.parentElement !== content) {
      el.remove();
    }
  });

  let hint = content.querySelector(`.${NAMESPACE_NAME_HINT_CLASS}`) as HTMLElement | null;
  if (!hint) {
    hint = document.createElement('p');
    hint.className = NAMESPACE_NAME_HINT_CLASS;
    hint.style.cssText = 'color:#979ba5;font-size:12px;line-height:20px;margin:4px 0 0;';
    content.appendChild(hint);
  }
  hint.textContent = text;
}
