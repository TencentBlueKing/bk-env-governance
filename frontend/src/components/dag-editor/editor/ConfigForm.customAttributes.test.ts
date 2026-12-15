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
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software
 * and associated documentation files (the "Software"), to deal in the Software without restriction,
 * including without limitation the rights to use, copy, modify, merge, publish, distribute,
 * sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or
 * substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING
 * BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
 * NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
 * DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 * OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
 */

/**
 * ConfigForm 自定义属性区块测试
 *
 * 覆盖范围：
 * - validateCustomAttributes 纯函数（校验逻辑与 ConfigForm.handleSubmit 共享）
 * - shouldShowCustomAttributesSection（只读且无数据时隐藏整块含标题）
 * - CustomAttributesEditor 编辑态（0 条始终渲染，可增删行）
 * - CustomAttributesEditor 只读态（轻量两列列表、0 条不渲染数据行、按属性名字典序）
 * - 标题虚线下划线 tips 说明自定义属性用途（与 schema-form description 一致）
 */
import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (k: string) => k } },
}));

import CustomAttributesEditor from './CustomAttributesEditor.vue';
import {
  MAX_ATTRIBUTE_COUNT,
  MAX_NAME_LENGTH,
  MAX_VALUE_LENGTH,
  shouldShowCustomAttributesSection,
  validateCustomAttributes,
} from './customAttributesValidator';

import type { AttributeRow } from './customAttributesValidator';

const CUSTOM_ATTR_TIPS = '用于给当前资源做标注，不会作为创建资源的参数。如备注信息等';

/** 挂载 CustomAttributesEditor 的辅助函数，bkui-vue 组件通过 stubs 替换 */
function mountEditor(props: Record<string, unknown> = {}) {
  return mount(CustomAttributesEditor, {
    props: { rows: [], ...props },
    global: {
      directives: {
        bkTooltips: {},
      },
      stubs: {
        // bk-input: 支持 v-model（modelValue + update:modelValue）
        'bk-input': {
          template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
          props: ['modelValue'],
          emits: ['update:modelValue'],
        },
      },
    },
  });
}

// ─────────────────────────────────────────────────────────────────────────────
// 纯函数校验器
// ─────────────────────────────────────────────────────────────────────────────
describe('validateCustomAttributes', () => {
  it('0 条时返回合法', () => {
    expect(validateCustomAttributes([])).toEqual({ valid: true });
  });

  it('属性名为空字符串且值非空时返回错误', () => {
    const result = validateCustomAttributes([{ name: '', value: 'foo' }]);
    expect(result.valid).toBe(false);
    expect(result.error).toBeTruthy();
  });

  it('属性名全为空白且值非空时返回错误', () => {
    const result = validateCustomAttributes([{ name: '   ', value: 'bar' }]);
    expect(result.valid).toBe(false);
  });

  it('同名条目返回错误（error 有文案）', () => {
    const result = validateCustomAttributes([
      { name: 'key', value: '1' },
      { name: 'key', value: '2' },
    ]);
    expect(result.valid).toBe(false);
    expect(result.error).toBeTruthy();
  });

  it('trim 后同名仍报错', () => {
    const result = validateCustomAttributes([
      { name: ' key ', value: '1' },
      { name: 'key', value: '2' },
    ]);
    expect(result.valid).toBe(false);
  });

  it('属性名为空且值也为空的行不触发错误（视为占位空行）', () => {
    const result = validateCustomAttributes([{ name: '', value: '' }]);
    expect(result.valid).toBe(true);
  });

  it('多条合法属性返回合法', () => {
    const result = validateCustomAttributes([
      { name: 'a', value: '1' },
      { name: 'b', value: '' },
      { name: 'c', value: 'hello' },
    ]);
    expect(result).toEqual({ valid: true });
  });

  // 长度上限与后端 CMP-VAL-014 对齐，避免提交后被服务端整体拒绝
  it(`属性名 ${MAX_NAME_LENGTH} 字符合法，超出 1 个即非法`, () => {
    expect(validateCustomAttributes([{ name: 'a'.repeat(MAX_NAME_LENGTH), value: 'v' }]).valid).toBe(true);
    expect(validateCustomAttributes([{ name: 'a'.repeat(MAX_NAME_LENGTH + 1), value: 'v' }]).valid).toBe(false);
  });

  it(`属性值 ${MAX_VALUE_LENGTH} 字符合法，超出 1 个即非法`, () => {
    expect(validateCustomAttributes([{ name: 'k', value: 'v'.repeat(MAX_VALUE_LENGTH) }]).valid).toBe(true);
    expect(validateCustomAttributes([{ name: 'k', value: 'v'.repeat(MAX_VALUE_LENGTH + 1) }]).valid).toBe(false);
  });

  it('长度按 Unicode 字符计数而非字节（中文名满额合法、超额非法）', () => {
    expect(validateCustomAttributes([{ name: '维'.repeat(MAX_NAME_LENGTH), value: '' }]).valid).toBe(true);
    expect(validateCustomAttributes([{ name: '维'.repeat(MAX_NAME_LENGTH + 1), value: '' }]).valid).toBe(false);
  });

  it('代理对字符按 1 个字符计数（与后端 rune 口径一致）', () => {
    expect(validateCustomAttributes([{ name: '😀'.repeat(MAX_NAME_LENGTH), value: '' }]).valid).toBe(true);
  });

  it('属性名长度按 trim 后的结果计算', () => {
    const paddedName = `  ${'a'.repeat(MAX_NAME_LENGTH)}  `;
    expect(validateCustomAttributes([{ name: paddedName, value: 'v' }]).valid).toBe(true);
  });

  it(`有效条目超过 ${MAX_ATTRIBUTE_COUNT} 条时非法，空占位行不计入条数`, () => {
    const atLimit = Array.from({ length: MAX_ATTRIBUTE_COUNT }, (_, i) => ({ name: `k${i}`, value: 'v' }));
    expect(validateCustomAttributes(atLimit).valid).toBe(true);
    expect(validateCustomAttributes([...atLimit, { name: '', value: '' }]).valid).toBe(true);
    expect(validateCustomAttributes([...atLimit, { name: 'one-more', value: 'v' }]).valid).toBe(false);
  });
});

// ─────────────────────────────────────────────────────────────────────────────
// 区块可见性（ConfigForm 标题 + 编辑器整块）
// ─────────────────────────────────────────────────────────────────────────────
describe('shouldShowCustomAttributesSection', () => {
  it('编辑态 0 条仍展示（需提供添加入口）', () => {
    expect(shouldShowCustomAttributesSection(false, 0)).toBe(true);
  });

  it('只读态 0 条（接口未返回或空对象）隐藏整块含标题', () => {
    expect(shouldShowCustomAttributesSection(true, 0)).toBe(false);
  });

  it('只读态有数据时展示', () => {
    expect(shouldShowCustomAttributesSection(true, 2)).toBe(true);
  });

  it('编辑态有数据时展示', () => {
    expect(shouldShowCustomAttributesSection(false, 3)).toBe(true);
  });
});

// ─────────────────────────────────────────────────────────────────────────────
// CustomAttributesEditor 编辑态
// ─────────────────────────────────────────────────────────────────────────────
describe('CustomAttributesEditor 编辑态', () => {
  it('0 条时仍渲染区块（任意类型始终展示）', () => {
    const wrapper = mountEditor({ rows: [] });
    expect(wrapper.find('.custom-attributes-editor').exists()).toBe(true);
  });

  it('0 条时显示带加号图标的「添加」操作', () => {
    const wrapper = mountEditor({ rows: [] });
    expect(wrapper.find('.attr-add-btn').exists()).toBe(true);
    expect(wrapper.find('.attr-add-btn .icon-plus-circle-shape').exists()).toBe(true);
  });

  it('hideAdd 时不渲染底部「添加」，仍渲染已有行', () => {
    const wrapper = mountEditor({
      hideAdd: true,
      rows: [{ name: 'k', value: 'v' }],
    });
    expect(wrapper.find('.attr-add-btn').exists()).toBe(false);
    expect(wrapper.findAll('.attr-row').length).toBe(1);
  });

  it('传入 2 条时渲染 2 个 attr-row', () => {
    const wrapper = mountEditor({
      rows: [
        { name: 'key1', value: 'val1' },
        { name: 'key2', value: 'val2' },
      ],
    });
    expect(wrapper.findAll('.attr-row').length).toBe(2);
  });

  it('点击「添加」后父级回写，attr-row 数量 +1', async () => {
    const wrapper = mountEditor({ rows: [] });
    await wrapper.find('.attr-add-btn').trigger('click');
    await wrapper.setProps({ rows: wrapper.emitted('update:rows')?.at(-1)?.[0] as AttributeRow[] });
    expect(wrapper.findAll('.attr-row').length).toBe(1);
  });

  it('删除操作为小图标而非按钮文案', () => {
    const wrapper = mountEditor({
      rows: [{ name: 'k', value: 'v' }],
    });
    expect(wrapper.find('.attr-delete-btn .icon-close3-shape').exists()).toBe(true);
    expect(wrapper.find('.attr-delete-btn').text()).not.toContain('删除');
  });

  it('点击删除后父级回写，对应行被移除', async () => {
    const wrapper = mountEditor({
      rows: [{ name: 'k', value: 'v' }],
    });
    expect(wrapper.findAll('.attr-row').length).toBe(1);
    await wrapper.find('.attr-delete-btn').trigger('click');
    await wrapper.setProps({ rows: wrapper.emitted('update:rows')?.at(-1)?.[0] as AttributeRow[] });
    expect(wrapper.findAll('.attr-row').length).toBe(0);
  });

  it('编辑态不渲染只读列表', () => {
    const wrapper = mountEditor({
      rows: [{ name: 'a', value: '1' }],
    });
    expect(wrapper.find('.custom-attributes-list').exists()).toBe(false);
  });

  it(`达到 ${MAX_ATTRIBUTE_COUNT} 条上限时禁用添加按钮并说明原因`, () => {
    const rows = Array.from({ length: MAX_ATTRIBUTE_COUNT }, (_, i) => ({ name: `k${i}`, value: 'v' }));
    const wrapper = mountEditor({ rows });
    expect(wrapper.find('.attr-add-btn').attributes('aria-disabled')).toBe('true');
    expect(wrapper.find('.attr-limit-tip').exists()).toBe(true);
  });

  it('未达上限时不显示上限提示', () => {
    const wrapper = mountEditor({ rows: [{ name: 'k', value: 'v' }] });
    expect(wrapper.find('.attr-limit-tip').exists()).toBe(false);
  });

  // 受控组件：唯一数据源是 props.rows，输入只向上 emit，不在组件内留副本
  it('输入属性名时 emit 新数组，且不原地修改传入的 rows', async () => {
    const rows = [{ name: 'k', value: 'v' }];
    const wrapper = mountEditor({ rows });
    await wrapper.findAll('input')[0].setValue('renamed');

    expect(wrapper.emitted('update:rows')?.at(-1)?.[0]).toEqual([{ name: 'renamed', value: 'v' }]);
    expect(rows).toEqual([{ name: 'k', value: 'v' }]);
  });

  it('输入属性值时 emit 新数组', async () => {
    const wrapper = mountEditor({ rows: [{ name: 'k', value: 'v' }] });
    await wrapper.findAll('input')[1].setValue('new-value');

    expect(wrapper.emitted('update:rows')?.at(-1)?.[0]).toEqual([{ name: 'k', value: 'new-value' }]);
  });

  it('添加与删除行均通过 emit 向父级同步', async () => {
    const wrapper = mountEditor({ rows: [{ name: 'k', value: 'v' }] });
    await wrapper.find('.attr-add-btn').trigger('click');
    expect(wrapper.emitted('update:rows')?.at(-1)?.[0]).toEqual([
      { name: 'k', value: 'v' },
      { name: '', value: '' },
    ]);

    await wrapper.find('.attr-delete-btn').trigger('click');
    expect(wrapper.emitted('update:rows')?.at(-1)?.[0]).toEqual([]);
  });
});

// ─────────────────────────────────────────────────────────────────────────────
// CustomAttributesEditor 只读态
// ─────────────────────────────────────────────────────────────────────────────
describe('CustomAttributesEditor 标题与 tips', () => {
  it('展示「自定义属性」标题，虚线下划线 tips 与 schema-form description 一致', () => {
    const wrapper = mountEditor({ rows: [] });
    expect(wrapper.find('.custom-attributes-title').text()).toContain('自定义属性');
    expect(wrapper.find('.custom-attr-tips').exists()).toBe(true);
    expect(wrapper.find('.circle-help-icon').exists()).toBe(false);
  });

  it('tips 文案说明仅用于标记资源、不作为创建参数', () => {
    const wrapper = mountEditor({ rows: [] });
    expect(wrapper.find('.custom-attr-tips').attributes('aria-label')).toBe(CUSTOM_ATTR_TIPS);
  });
});

describe('CustomAttributesEditor 只读态', () => {
  it('0 条时不渲染列表数据行', () => {
    const wrapper = mountEditor({ rows: [], readonly: true });
    expect(wrapper.findAll('[data-name]').length).toBe(0);
  });

  it('以键值 chip 展示名与值，不使用表格', () => {
    const wrapper = mountEditor({
      rows: [{ name: 'k', value: 'v' }],
      readonly: true,
    });
    expect(wrapper.find('.custom-attributes-list').exists()).toBe(true);
    expect(wrapper.find('.t-table').exists()).toBe(false);
    const chips = wrapper.findAll('.attr-chip');
    expect(chips.length).toBe(1);
    expect(chips[0].find('.attr-chip-name').text()).toBe('k');
    expect(chips[0].find('.attr-chip-value').text()).toBe('v');
  });

  it('值为空时 chip 展示占位符', () => {
    const wrapper = mountEditor({
      rows: [{ name: 'k', value: '' }],
      readonly: true,
    });
    expect(wrapper.find('.attr-chip-value').text()).toBe('-');
  });

  it('按属性名 Unicode 字典序渲染列表行', () => {
    const wrapper = mountEditor({
      rows: [
        { name: 'z', value: 'last' },
        { name: 'a', value: 'first' },
        { name: 'm', value: 'mid' },
      ],
      readonly: true,
    });
    const names = wrapper.findAll('[data-name]').map(el => el.attributes('data-name'));
    expect(names).toEqual(['a', 'm', 'z']);
  });

  it('只读态下不渲染「添加」操作', () => {
    const wrapper = mountEditor({
      rows: [{ name: 'k', value: 'v' }],
      readonly: true,
    });
    expect(wrapper.find('.attr-add-btn').exists()).toBe(false);
  });
});
