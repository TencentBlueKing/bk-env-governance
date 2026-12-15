/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

const { executeActionMock, listConfigSetsMock, getConfigSetMock } = vi.hoisted(() => ({
  executeActionMock: vi.fn(),
  listConfigSetsMock: vi.fn(),
  getConfigSetMock: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}));

vi.mock('@/api/componentservice/api', () => ({
  ExecuteAction: executeActionMock,
}));

vi.mock('@/api/configsetservice/api', () => ({
  ListConfigSets: listConfigSetsMock,
  GetConfigSet: getConfigSetMock,
}));

import RunScriptDialog from './RunScriptDialog.vue';

const stubs = {
  'bk-dialog': {
    template: '<div v-if="isShow"><slot /><slot name="footer" /></div>',
    props: ['isShow', 'title', 'width', 'quickClose'],
    emits: ['update:isShow', 'closed'],
  },
  'bk-form': { template: '<form><slot /></form>', props: ['model', 'formType'] },
  'bk-form-item': { template: '<div><slot /></div>', props: ['label', 'required'] },
  'bk-select': {
    template:
      '<select :data-testid="$attrs[\'data-testid\']" :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>',
    props: ['modelValue', 'disabled', 'loading', 'multiple', 'filterable', 'multipleMode', 'placeholder'],
    emits: ['update:modelValue'],
  },
  'bk-option': { template: '<option :value="id">{{ name }}</option>', props: ['id', 'name'] },
  'bk-input': {
    template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
    props: ['modelValue', 'type', 'min', 'max', 'placeholder'],
    emits: ['update:modelValue'],
  },
  'bk-button': {
    template:
      '<button :data-testid="$attrs[\'data-testid\']" :disabled="disabled" @click="$emit(\'click\')"><slot /></button>',
    props: ['disabled', 'loading', 'theme', 'text', 'size'],
    emits: ['click'],
  },
  'bk-radio-group': {
    template: '<div :data-testid="$attrs[\'data-testid\']"><slot /></div>',
    props: ['modelValue'],
    emits: ['update:modelValue'],
  },
  'bk-radio': {
    template:
      '<button type="button" :data-testid="`post-action-${label || \'none\'}`" @click="$parent.$emit(\'update:modelValue\', label)"><slot /></button>',
    props: ['label'],
  },
};

describe('RunScriptDialog', () => {
  it('loads space configsets, previews file, and submits ExecuteAction', async () => {
    listConfigSetsMock.mockResolvedValue({
      configSets: [{ name: 'game-ops', displayName: '游戏运维' }],
      total: 1,
    });
    getConfigSetMock.mockResolvedValue({
      configSet: {
        name: 'game-ops',
        files: [{ name: 'reload.sh', group: 'ops', description: '重载配置', content: 'echo reload' }],
      },
    });
    executeActionMock.mockResolvedValue({ success: true, taskId: 'task-run-1' });

    const wrapper = mount(RunScriptDialog, {
      props: {
        modelValue: false,
        spaceId: 'space-1',
        component: {
          componentId: 'cmp-app',
          name: 'game_svr',
          outputValues: { instances: [{ ip: '10.0.0.1' }, { ip: '10.0.0.2' }] },
        },
      },
      global: { stubs },
    });

    await wrapper.setProps({ modelValue: true });
    await flushPromises();

    expect(listConfigSetsMock).toHaveBeenCalledWith({ spaceId: 'space-1', page: 1, pageSize: 100 });

    await wrapper.find('[data-testid="run-script-configset"]').setValue('game-ops');
    await flushPromises();
    expect(getConfigSetMock).toHaveBeenCalledWith({ spaceId: 'space-1', name: 'game-ops' });

    await wrapper.find('[data-testid="run-script-file"]').setValue('reload.sh');
    await flushPromises();
    await wrapper.find('[data-testid="run-script-toggle-preview"]').trigger('click');
    expect(wrapper.find('[data-testid="run-script-preview"]').text()).toBe('echo reload');

    await wrapper.find('[data-testid="run-script-submit"]').trigger('click');
    await flushPromises();

    expect(executeActionMock).toHaveBeenCalledWith({
      spaceId: 'space-1',
      componentId: 'cmp-app',
      actionName: 'run_script',
      inputParams: {
        configset: 'game-ops',
        file: 'reload.sh',
        timeout_seconds: 600,
      },
    });
    expect(wrapper.find('[data-testid="run-script-post-action"]').exists()).toBe(false);
    expect(wrapper.emitted('submitted')).toEqual([['task-run-1']]);
  });

  it('supports optional post-process action linkage in Avatar mode via custom submitAction', async () => {
    listConfigSetsMock.mockResolvedValue({
      configSets: [{ name: 'game-ops', displayName: '游戏运维' }],
      total: 1,
    });
    getConfigSetMock.mockResolvedValue({
      configSet: {
        name: 'game-ops',
        files: [{ name: 'hotfix.sh', group: 'ops', description: '热修', content: 'echo ok' }],
      },
    });
    const submitAction = vi.fn().mockResolvedValue('task-ordered-9');

    const wrapper = mount(RunScriptDialog, {
      props: {
        modelValue: false,
        spaceId: 'space-1',
        allowPostProcessAction: true,
        submitAction,
        component: {
          componentId: 'cmp-app',
          name: 'game_svr',
          outputValues: { instances: [{ ip: '10.0.0.1' }] },
        },
      },
      global: { stubs },
    });

    await wrapper.setProps({ modelValue: true });
    await flushPromises();

    expect(wrapper.find('[data-testid="run-script-post-action"]').exists()).toBe(true);
    await wrapper.find('[data-testid="run-script-configset"]').setValue('game-ops');
    await flushPromises();
    await wrapper.find('[data-testid="run-script-file"]').setValue('hotfix.sh');
    await wrapper.find('[data-testid="post-action-restart"]').trigger('click');
    await wrapper.find('[data-testid="run-script-submit"]').trigger('click');
    await flushPromises();

    expect(submitAction).toHaveBeenCalledWith({
      inputParams: {
        configset: 'game-ops',
        file: 'hotfix.sh',
        timeout_seconds: 600,
      },
      postAction: 'restart',
    });
    expect(wrapper.emitted('submitted')).toEqual([['task-ordered-9']]);
  });
});
