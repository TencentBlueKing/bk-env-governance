import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, inject, provide } from 'vue';

import { PreviewDeploy } from '@/api/environmentservice/api';
import DeployConfirmDialog from '@/components/common/DeployConfirmDialog.vue';

vi.mock('@/api/environmentservice/api', () => ({ PreviewDeploy: vi.fn(), DeployEnvironment: vi.fn() }));
vi.mock('@/api/taskservice/api', () => ({ GetTask: vi.fn() }));
vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('@blueking/tdesign-ui', () => ({
  Table: defineComponent({
    props: ['data'],
    setup(props, { slots }) {
      provide('rows', () => props.data);
      return () => h('div', slots.default?.());
    },
  }),
  TableColumn: defineComponent({
    setup(_, { slots }) {
      const rows = inject<() => object[]>('rows')!;
      return () =>
        h(
          'div',
          rows().map(row => slots.default?.({ row })),
        );
    },
  }),
}));

const openDialog = () =>
  mount(DeployConfirmDialog, {
    props: { environmentId: 'env', spaceId: 'space', envName: 'test', modelValue: true },
    global: {
      stubs: {
        BkDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        BkTag: { template: '<span><slot /></span>' },
        BkButton: { template: '<button><slot /></button>' },
      },
    },
  });

describe('发布确认', () => {
  it('在组件下展示本次带入的文件变化', async () => {
    vi.mocked(PreviewDeploy).mockResolvedValue({
      changes: [
        {
          componentId: 'app',
          componentType: 'binary-app',
          name: 'game',
          pendingChangeType: 'config_update',
          configSetChanges: [{ configSet: 'scripts', file: 'start.sh', fromVersion: 1, toVersion: 2 }],
        },
      ],
    });
    const dialog = openDialog();
    await flushPromises();
    expect(dialog.text()).toContain('scripts/start.sh');
    expect(dialog.text()).toContain('binary-app');
    expect(dialog.text()).toContain('修改');
  });

  it('预览失败后可重试，成功前不能确认发布', async () => {
    vi.mocked(PreviewDeploy).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ changes: [] });
    const dialog = openDialog();
    await flushPromises();
    const button = (label: string) => dialog.findAll('button').find(item => item.text() === label)!;
    expect(button('确认').element.disabled).toBe(true);
    await button('重试').trigger('click');
    await flushPromises();
    expect(button('确认').element.disabled).toBe(false);
  });
});
