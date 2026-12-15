/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */

/**
 * 查找当前可见的 bkui-form 字段错误提示。
 *
 * bkui-form 对 ui:reactions 隐藏的字段使用 display:none，但仍会参与 validateForm，
 * 并在隐藏节点上留下 .bk-schema-form-item__error-tips。保存时若直接 querySelector
 * 会误拦截（例如 Redis 主从模式下被清空为 null 的 cluster_shard_num）。
 */
export function findVisibleSchemaFormErrorTips(root: null | ParentNode | undefined): HTMLElement | null {
  if (!root) return null;

  const tips = root.querySelectorAll('.bk-schema-form-item__error-tips');
  for (const tip of Array.from(tips)) {
    if (!(tip instanceof HTMLElement)) continue;
    if (isUnderHiddenSchemaFormItem(tip, root)) continue;
    return tip;
  }
  return null;
}

function isUnderHiddenSchemaFormItem(el: HTMLElement, root: ParentNode): boolean {
  let node: HTMLElement | null = el;
  while (node && node !== root) {
    if (node.style?.display === 'none') return true;
    node = node.parentElement;
  }
  return false;
}
