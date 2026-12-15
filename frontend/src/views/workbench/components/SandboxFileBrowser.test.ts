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
import { type Component, h, inject, provide } from 'vue';

import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import SandboxFileBrowser from './SandboxFileBrowser.vue';

const { get, infoBox, message, put } = vi.hoisted(() => ({
  get: vi.fn(),
  put: vi.fn(),
  infoBox: vi.fn(),
  message: vi.fn(),
}));
vi.mock('@/api/http-client', () => ({ httpClient: { get, put } }));
vi.mock('@/api/errors', () => ({
  isHttpRequestError: (error: { status?: number }) => !!error.status,
  extractErrorMessage: (error: Error) => error.message,
}));
vi.mock('bkui-vue', () => ({ InfoBox: infoBox, Message: message }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

const BkTableStub: Component = {
  name: 'BkTable',
  props: {
    data: { type: Array, default: () => [] },
  },
  setup(props: { data: unknown[] }, { slots }) {
    provide('bkTableData', () => props.data);
    return () => h('div', { class: 'bk-table-stub' }, [props.data.length ? slots.default?.() : slots.empty?.()]);
  },
};

const BkTableColumnStub: Component = {
  name: 'BkTableColumn',
  props: {
    label: { type: String, default: '' },
  },
  setup(props: { label: string }, { slots }) {
    const getData = inject<() => unknown[]>('bkTableData', () => []);
    return () =>
      h(
        'div',
        { class: 'bk-table-column-stub', 'data-label': props.label },
        getData().map((row, index) => h('div', { key: index, class: 'bk-table-cell-stub' }, slots.default?.({ row }))),
      );
  },
};

const BkAlertStub: Component = {
  name: 'BkAlert',
  props: {
    theme: { type: String, default: '' },
    title: { type: String, default: '' },
  },
  setup(props: { theme: string; title: string }, { slots }) {
    return () =>
      h('div', { class: 'bk-alert-stub', 'data-theme': props.theme }, [
        slots.title ? slots.title() : props.title,
        slots.default?.(),
      ]);
  },
};

const BkExceptionStub: Component = {
  name: 'BkException',
  props: {
    type: { type: String, default: '' },
    scene: { type: String, default: '' },
    description: { type: String, default: '' },
  },
  setup(props: { description: string; scene: string; type: string }) {
    return () =>
      h('div', { class: 'bk-exception-stub', 'data-type': props.type, 'data-scene': props.scene }, props.description);
  },
};

const BkPopoverStub: Component = {
  name: 'BkPopover',
  setup(_, { slots }) {
    return () => h('div', { class: 'bk-popover-stub' }, [slots.default?.(), slots.content?.()]);
  },
};

const BkTagStub: Component = {
  name: 'BkTag',
  props: {
    theme: { type: String, default: '' },
  },
  setup(props: { theme: string }, { slots }) {
    return () => h('span', { class: 'bk-tag-stub', 'data-theme': props.theme }, slots.default?.());
  },
};

const BkButtonStub: Component = {
  name: 'BkButton',
  props: {
    disabled: { type: Boolean, default: false },
  },
  setup(props: { disabled: boolean }, { attrs, slots }) {
    return () => h('button', { ...attrs, disabled: props.disabled, type: 'button' }, slots.default?.());
  },
};

const BkInputStub: Component = {
  name: 'BkInput',
  props: {
    modelValue: { type: String, default: '' },
  },
  emits: ['update:modelValue', 'enter', 'clear', 'search'],
  setup(props: { modelValue: string }, { emit }) {
    return () =>
      h('input', {
        value: props.modelValue,
        onInput: (event: Event) => emit('update:modelValue', (event.target as HTMLInputElement).value),
        onKeydown: (event: KeyboardEvent) => {
          if (event.key === 'Enter') emit('enter', (event.target as HTMLInputElement).value, event);
        },
      });
  },
};

const entry = { name: '日志.txt', type: 'file', size: 4, mode: '0644', mtime: 1 };
const list = (items: unknown[] = [entry], total = items.length) => ({ data: { items, total } });

function findButton(wrapper: ReturnType<typeof render>, text: string) {
  const target = wrapper.findAll('button').find(button => button.text().trim() === text);
  if (!target) throw new Error(`Button "${text}" not found`);
  return target;
}

function render() {
  return mount(SandboxFileBrowser, {
    props: { spaceId: 'space', envId: 'env', componentId: 'component', instanceName: 'sandbox-1' },
    global: {
      directives: {
        bkloading: () => undefined,
      },
      stubs: {
        BkAlert: BkAlertStub,
        BkButton: BkButtonStub,
        BkException: BkExceptionStub,
        BkInput: BkInputStub,
        BkPagination: true,
        BkPopover: BkPopoverStub,
        BkTable: BkTableStub,
        BkTableColumn: BkTableColumnStub,
        BkTag: BkTagStub,
      },
    },
  });
}

describe('沙箱文件浏览器', () => {
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
    infoBox.mockReset();
    message.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('切换目标后清空旧结果并忽略晚到的目录响应', async () => {
    let finish!: (value: ReturnType<typeof list>) => void;
    get
      .mockReturnValueOnce(
        new Promise(resolve => {
          finish = resolve;
        }),
      )
      .mockResolvedValue(list());
    const wrapper = render();
    const signal = get.mock.calls[0][1].signal;
    await wrapper.setProps({ instanceName: 'sandbox-2' });
    await flushPromises();
    expect(signal.aborted).toBe(true);
    expect(get.mock.lastCall?.[0]).toBe(
      '/api/v1/spaces/space/environments/env/components/component/instances/sandbox-2/files/list',
    );
    finish(list([{ ...entry, name: '旧实例' }]));
    await flushPromises();
    expect(wrapper.text()).toContain('日志.txt');
    expect(wrapper.text()).not.toContain('旧实例');
  });

  it('按响应字节预览文本，二进制文件显示提示，并支持复制与关闭', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });
    get
      .mockResolvedValueOnce(list())
      .mockResolvedValueOnce({ data: new TextEncoder().encode('<i/>').buffer })
      .mockResolvedValueOnce({ data: new Uint8Array([0]).buffer });
    const wrapper = render();
    await flushPromises();
    await findButton(wrapper, '预览').trigger('click');
    await flushPromises();
    expect(wrapper.get('pre').text()).toBe('<i/>');
    expect(wrapper.find('pre i').exists()).toBe(false);

    await findButton(wrapper, '复制').trigger('click');
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith('<i/>');
    expect(message).toHaveBeenCalledWith({ theme: 'success', message: '已复制到剪贴板' });

    await wrapper.get('button[aria-label="关闭"]').trigger('click');
    expect(wrapper.find('.file-detail').exists()).toBe(false);

    await findButton(wrapper, '预览').trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('该文件无法作为文本预览');
  });

  it('下载被拒绝时说明缺少权限并展示警告提示', async () => {
    get.mockResolvedValueOnce(list()).mockRejectedValueOnce({ status: 403 });
    const wrapper = render();
    await flushPromises();
    await findButton(wrapper, '下载').trigger('click');
    await flushPromises();
    expect(wrapper.get('.bk-alert-stub').attributes('data-theme')).toBe('warning');
    expect(wrapper.get('[role="alert"]').text()).toContain('没有权限访问该文件');
  });

  it('日志在列目录后增长时仍显示预览上限标签，并忽略末尾被截断的字符', async () => {
    const bytes = new Uint8Array(256 * 1024).fill(65);
    bytes[bytes.length - 1] = 0xe6;
    get.mockResolvedValueOnce(list()).mockResolvedValueOnce({ data: bytes.buffer });
    const wrapper = render();
    await flushPromises();
    await findButton(wrapper, '预览').trigger('click');
    await flushPromises();
    expect(wrapper.get('.file-detail .bk-tag-stub').text()).toBe('预览已达 256 KiB 上限');
    expect(wrapper.get('pre').text().length).toBe(bytes.length - 1);
  });

  it('支持在校验菜单中计算 MD5 与 SHA-256', async () => {
    get.mockResolvedValueOnce(list()).mockResolvedValueOnce({ data: { digest: 'd41d8cd98f00b204e9800998ecf8427e' } });
    const wrapper = render();
    await flushPromises();
    await findButton(wrapper, 'MD5').trigger('click');
    await flushPromises();
    expect(get.mock.lastCall?.[0]).toMatch(/\/checksum$/);
    expect(get.mock.lastCall?.[1].params).toEqual({ path: '日志.txt', algorithm: 'md5' });
    expect(wrapper.get('.file-detail').text()).toContain('日志.txt · MD5');
    expect(wrapper.get('pre').text()).toBe('d41d8cd98f00b204e9800998ecf8427e');
  });

  it('上传冲突时弹出 InfoBox 确认，确认覆盖后上传并提示成功', async () => {
    get.mockResolvedValue(list());
    put.mockRejectedValueOnce({ status: 409 }).mockResolvedValueOnce({ status: 204 });
    const wrapper = render();
    await flushPromises();
    const input = wrapper.get('input[type="file"]');
    const file = new File(['test'], 'log.txt');
    Object.defineProperty(input.element, 'files', { value: [file] });
    await input.trigger('change');
    await flushPromises();
    expect(put).toHaveBeenCalledTimes(1);
    const [url, data, config] = put.mock.calls[0];
    expect(url).toMatch(/\/upload$/);
    expect(data).toBe(file);
    expect(config.params).toEqual({ path: 'log.txt', size: 4, overwrite: false });
    expect(infoBox).toHaveBeenCalledTimes(1);
    const boxConfig = infoBox.mock.calls[0][0];
    expect(boxConfig.confirmText).toBe('覆盖');
    expect(boxConfig.cancelText).toBe('取消');

    boxConfig.onConfirm();
    await flushPromises();
    expect(put.mock.calls[1][2].params.overwrite).toBe(true);
    expect(message).toHaveBeenCalledWith({ theme: 'success', message: '已上传「{name}」' });
    expect(get).toHaveBeenCalledTimes(2);
  });

  it('搜索输入按 300ms 防抖触发，按回车或清空时立即生效', async () => {
    vi.useFakeTimers();
    get.mockResolvedValue(list([]));
    const wrapper = render();
    await flushPromises();
    expect(get).toHaveBeenCalledTimes(1);
    expect(wrapper.get('.bk-exception-stub').attributes('data-type')).toBe('empty');

    const input = wrapper.get('input:not([type="file"])');
    await input.setValue('error');
    expect(get).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(300);
    await flushPromises();
    expect(get).toHaveBeenCalledTimes(2);
    expect(get.mock.lastCall?.[1].params.search).toBe('error');
    expect(wrapper.get('.bk-exception-stub').attributes('data-type')).toBe('search-empty');

    await input.setValue('warn');
    await input.trigger('keydown', { key: 'Enter' });
    await flushPromises();
    expect(get).toHaveBeenCalledTimes(3);
    expect(get.mock.lastCall?.[1].params.search).toBe('warn');

    wrapper.findComponent(BkInputStub).vm.$emit('update:modelValue', '');
    wrapper.findComponent(BkInputStub).vm.$emit('clear');
    await flushPromises();
    expect(get).toHaveBeenCalledTimes(4);
    expect(get.mock.lastCall?.[1].params.search).toBe('');
  });

  it('格式化文件大小并在 title 保留精确字节数，目录进入后面包屑当前级不可点击', async () => {
    get
      .mockResolvedValueOnce(
        list([
          { name: 'logs', type: 'directory', size: 0, mode: '0755', mtime: 1 },
          { name: 'app.log', type: 'file', size: 1536, mode: '0644', mtime: 1 },
          { name: 'latest', type: 'symlink', size: 0, mode: '0777', mtime: 1 },
        ]),
      )
      .mockResolvedValueOnce(list([entry]));
    const wrapper = render();
    await flushPromises();

    expect(wrapper.text()).toContain('1.5 KiB');
    expect(wrapper.get('[title="1,536 B"]').text()).toBe('1.5 KiB');
    expect(wrapper.text()).toContain('符号链接');

    await findButton(wrapper, 'logs').trigger('click');
    await flushPromises();
    expect(get.mock.lastCall?.[1].params.path).toBe('logs');
    expect(wrapper.get('.file-breadcrumb-current').text()).toBe('logs');
    expect(findButton(wrapper, '/data/home/user00').exists()).toBe(true);
  });
});
