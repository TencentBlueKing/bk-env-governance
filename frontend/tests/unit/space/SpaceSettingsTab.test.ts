import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import SpaceSettingsTab from '@/views/space/components/SpaceSettingsTab.vue';

import type { SpaceDetail } from '@/api/spaceservice/types';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
}));

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));

vi.mock('@/composables/useUser', () => ({
  useUser: () => ({
    user: ref({ username: 'tester' }),
  }),
}));

vi.mock('@/api/memberservice/api', () => ({
  CheckPermission: vi.fn().mockResolvedValue({ allowed: false }),
}));

vi.mock('@/api/spaceservice/api', () => ({
  UpdateSpace: vi.fn(),
  UpdateSpaceQuota: vi.fn(),
}));

const mountTab = (space: Partial<SpaceDetail>) =>
  mount(SpaceSettingsTab, {
    props: {
      space: space as SpaceDetail,
      spaceId: space.spaceId || 'space-1',
    },
    global: {
      directives: {
        bkloading: () => {},
      },
      stubs: {
        BcsContent: {
          props: ['title'],
          template: '<section><h2>{{ title }}</h2><slot /></section>',
        },
        EditableSection: {
          template: '<div><slot name="display" /></div>',
        },
        BkTag: { template: '<span><slot /></span>' },
        BkInput: { template: '<input />' },
        BkDialog: { template: '<div />' },
      },
    },
  });

describe('SpaceSettingsTab 基本信息', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('在关联项目分组下展示 CC 业务与容器项目', async () => {
    const wrapper = mountTab({
      spaceId: 'space-1',
      displayName: 'withbcs',
      bkBizId: 1001,
      bcsProjectCodes: ['alpha'],
    });
    await flushPromises();

    expect(wrapper.findAll('h2').map(h => h.text())).toEqual(
      expect.arrayContaining(['基本信息', '关联项目']),
    );
    expect(wrapper.text()).toContain('CC 业务');
    expect(wrapper.text()).toContain('1001');
    expect(wrapper.text()).toContain('容器项目');
    expect(wrapper.text()).toContain('alpha');
    expect(wrapper.text()).not.toContain('Avatar 制品仓库');
    expect(wrapper.text()).not.toContain('Token');
  });

  it('未关联时展示占位符', async () => {
    const wrapper = mountTab({
      spaceId: 'space-1',
      displayName: 'nobcs',
    });
    await flushPromises();

    expect(wrapper.get('[data-testid="space-bcs-project-code"]').text()).toContain('-');
    expect(wrapper.get('[data-testid="space-bk-biz-id"]').text()).toContain('-');
  });

  it('多个关联项目时按列表展示 Code', async () => {
    const wrapper = mountTab({
      spaceId: 'space-1',
      displayName: 'multibcs',
      bcsProjectCodes: ['alpha', 'gamma'],
    });
    await flushPromises();

    expect(wrapper.get('[data-testid="space-bcs-project-code"]').text()).toContain('alpha, gamma');
  });
});
