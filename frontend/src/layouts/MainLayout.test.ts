/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { computed, reactive, ref } from 'vue';

import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mockRoute = reactive<{
  name: string;
  params: Record<string, string>;
  query: Record<string, string>;
}>({
  name: 'SpaceDetail',
  params: { spaceId: 'space-1', tab: 'envs' },
  query: {},
});

const routerPushMock = vi.fn();
const isAvatarViewRef = ref(true);
const canSwitchViewRef = ref(true);

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}));

vi.mock('vue-router', () => ({
  RouterLink: {
    props: ['to'],
    template: '<a :data-to="JSON.stringify(to)"><slot /></a>',
  },
  RouterView: {
    template: '<div data-testid="router-view-stub" />',
  },
  useRoute: () => mockRoute,
  useRouter: () => ({ push: routerPushMock }),
}));

vi.mock('@vueuse/core', () => ({
  useMediaQuery: () => ref(false),
}));

vi.mock('bkui-vue', () => ({
  Divider: { template: '<hr />' },
  Navigation: {
    template: `
      <div>
        <div data-testid="side-header"><slot name="side-header" /></div>
        <div data-testid="top-header"><slot name="header" /></div>
        <div data-testid="side-menu"><slot name="menu" /></div>
        <div data-testid="side-footer"><slot name="side-footer" /></div>
        <slot />
      </div>
    `,
  },
}));

vi.mock('bkui-vue/lib/icon', () => ({
  AngleDownFill: { template: '<span />' },
}));

vi.mock('@/api/spaceservice/api', () => ({
  ListSpaces: vi.fn().mockResolvedValue({ spaces: [], total: 0 }),
}));

vi.mock('@/composables/useUser', () => ({
  useUser: () => ({
    user: ref({ username: 'admin', displayName: 'Admin' }),
    fetchCurrentUser: vi.fn(),
    logout: vi.fn(),
  }),
}));

vi.mock('@/composables/useSpaceWorkbench', () => ({
  useSpaceWorkbench: () => ({
    isAvatarView: computed(() => isAvatarViewRef.value),
    canSwitchView: computed(() => canSwitchViewRef.value),
    loadConfig: vi.fn(),
    setView: vi.fn(),
  }),
}));

vi.mock('@/utils/auth', () => ({
  isLoginEnabled: () => false,
}));

vi.mock('@/components/layout/AppBreadcrumb.vue', () => ({
  default: { template: '<div />' },
}));

vi.mock('@/components/layout/LanguageToggle.vue', () => ({
  default: { template: '<div />' },
}));

vi.mock('@/components/layout/SpaceSelector.vue', () => ({
  default: { template: '<div />' },
}));

vi.mock('@/views/space/components/CreateSpaceDialog.vue', () => ({
  default: { template: '<div />' },
}));

import MainLayout from './MainLayout.vue';

const stubs = {
  'bk-button': { template: '<button><slot /></button>' },
  'bk-menu': { template: '<div><slot /></div>' },
  'bk-menu-group': { template: '<div><slot /></div>', props: ['name'] },
  'bk-menu-item': { template: '<div><slot /></div>' },
  'bk-popover': { template: '<div><slot /><slot name="content" /></div>' },
};

describe('MainLayout.vue', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    isAvatarViewRef.value = true;
    canSwitchViewRef.value = true;
  });

  it('hides SaaS brand tag and top-right task center button while keeping side menu task center entry in Avatar view', async () => {
    const wrapper = mount(MainLayout, {
      global: { stubs },
    });
    await flushPromises();

    // 左上角不展示 SaaS 标识
    const sideHeader = wrapper.find('[data-testid="side-header"]');
    expect(sideHeader.text()).toContain('蓝鲸环境治理');
    expect(sideHeader.text()).not.toContain('SaaS');
    expect(wrapper.find('.brand-tag').exists()).toBe(false);

    // 顶栏右上角不展示「任务中心」按钮
    const topHeader = wrapper.find('[data-testid="top-header"]');
    expect(topHeader.find('.top-task-btn').exists()).toBe(false);
    expect(topHeader.text()).not.toContain('任务中心');

    // 左侧菜单保留「任务中心」入口
    const sideMenu = wrapper.find('[data-testid="side-menu"]');
    expect(sideMenu.text()).toContain('任务中心');
  });
});
