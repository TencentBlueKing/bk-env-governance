<template>
  <div class="platform-shell flex flex-col h-full flex-nowrap">
    <Navigation
      default-open
      :hover-width="menuWidth"
      :nav-width="menuWidth"
      navigation-type="top-bottom"
      :need-menu="showSideMenu"
    >
      <template #side-header>
        <RouterLink
          class="inline-flex items-center gap-2 no-underline text-[15px] text-white font-semibold cursor-pointer whitespace-nowrap shrink-0"
          :to="routePaths.home()"
        >
          <svg
            aria-hidden="true"
            height="18"
            viewBox="0 0 16 16"
            width="18"
          >
            <rect
              fill="#6aa5ff"
              height="5"
              rx="1"
              width="5"
              x="2"
              y="2"
            />
            <rect
              fill="#3a84ff"
              height="5"
              rx="1"
              width="5"
              x="9"
              y="2"
            />
            <rect
              fill="#3a84ff"
              height="5"
              rx="1"
              width="5"
              x="2"
              y="9"
            />
            <rect
              fill="#9bc2ff"
              height="5"
              rx="1"
              width="5"
              x="9"
              y="9"
            />
          </svg>
          <span>{{ t('蓝鲸环境治理') }}</span>
        </RouterLink>
        <template v-if="activeSpaceId">
          <Divider
            class="h-[18px] !mx-[12px]"
            color="#314059"
            direction="vertical"
            type="solid"
          />
          <SpaceSelector
            :loading="isLoadingSpaces"
            :model-value="activeSpaceId"
            :spaces="allSpaces"
            @change="handleSpaceChange"
            @create="showCreateSpaceDialog = true"
            @manage="handleGotoHome"
          />
        </template>
      </template>
      <template #header>
        <div class="flex w-full min-w-max items-center justify-between text-[12px] text-[#c2cee5]">
          <nav
            v-if="!showSideMenu"
            :aria-label="t('平台')"
            class="flex items-center gap-1"
          >
            <RouterLink
              v-for="item in topPlatformLinks"
              :key="item.key"
              :aria-current="activeMenuKey === item.key ? 'page' : undefined"
              class="top-nav-link"
              :to="item.to"
            >
              {{ item.label }}
            </RouterLink>
          </nav>
          <span
            v-else
            class="flex-1"
          />
          <span class="flex items-center gap-3">
            <!-- 顶栏双视图切换：仅在空间开启 Avatar 视图且当前用户为空间管理员时可见 -->
            <div
              v-if="activeSpaceId && workbench.canSwitchView.value"
              :aria-label="t('工作视图')"
              class="view-switch"
              role="group"
              :title="t('仅空间管理员可见')"
            >
              <button
                :aria-pressed="workbench.isAvatarView.value"
                type="button"
                @click="handleSwitchView('avatar')"
              >
                {{ t('Avatar 视图') }}
              </button>
              <button
                :aria-pressed="!workbench.isAvatarView.value"
                type="button"
                @click="handleSwitchView('default')"
              >
                {{ t('默认视图') }}
              </button>
            </div>
            <LanguageToggle />
            <bk-popover
              :arrow="false"
              :ext-cls="`!px-0 !py-[4px] ${isLoggedIn ? '' : 'hidden'}`"
              :offset="{ mainAxis: 14, crossAxis: 5 }"
              placement="bottom-start"
              theme="light"
              trigger="click"
              @after-hidden="isPopoverShow = false"
              @after-show="isPopoverShow = true"
            >
              <div class="flex cursor-pointer items-center gap-1.5 text-[#d6e0f0] hover:text-white">
                <span
                  aria-hidden="true"
                  class="inline-grid place-items-center size-[22px] rounded-[2px] bg-[#2e4c7d] text-white text-[11px] font-semibold shrink-0"
                >
                  {{ userAvatarInitial }}
                </span>
                <span>{{ displayUserName }}</span>
                <AngleDownFill :class="['text-[10px] opacity-80', isPopoverShow ? '' : 'rotate-180']" />
              </div>
              <template #content>
                <ul class="m-0 list-none p-0">
                  <li
                    v-if="isLoggedIn"
                    class="cursor-pointer px-[16px] py-[6px] text-[12px] text-[#63656e] hover:bg-[#f5f7fa] hover:text-primary"
                    @click="handleLogout"
                  >
                    {{ t('退出登录') }}
                  </li>
                </ul>
              </template>
            </bk-popover>
          </span>
        </div>
      </template>
      <template #menu>
        <nav
          id="main-navigation"
          :aria-label="t('主导航')"
        >
          <bk-menu
            class="space-side-menu"
            :class="{ compact: !isSideMenuOpen }"
          >
            <bk-menu-group
              v-for="group in sideMenuGroups"
              :key="group.key"
              :class="{ 'platform-group': group.key === 'platform' }"
              :name="group.name"
            >
              <bk-menu-item
                v-for="item in group.items"
                :key="item.key"
                :need-icon="false"
              >
                <RouterLink
                  :aria-current="activeMenuKey === item.key ? 'page' : undefined"
                  :aria-label="item.label"
                  class="nav-link"
                  :title="isSideMenuOpen ? undefined : item.label"
                  :to="item.to"
                >
                  <span class="nav-link-main">
                    <component
                      :is="item.icon"
                      aria-hidden="true"
                      :size="15"
                    />
                    <span v-if="isSideMenuOpen">{{ item.label }}</span>
                  </span>
                  <span
                    v-if="isSideMenuOpen && item.badge !== undefined"
                    class="nav-badge"
                  >
                    {{ item.badge }}
                  </span>
                </RouterLink>
              </bk-menu-item>
            </bk-menu-group>
          </bk-menu>
        </nav>
      </template>
      <template #side-footer>
        <div class="menu-footer">
          <bk-button
            aria-controls="main-navigation"
            :aria-expanded="isSideMenuOpen"
            :aria-label="toggleLabel"
            class="menu-toggle"
            text
            :title="toggleLabel"
            @click="menuPreference = !isSideMenuOpen"
          >
            <component
              :is="isSideMenuOpen ? PanelLeftClose : PanelLeftOpen"
              :size="16"
            />
          </bk-button>
        </div>
      </template>
      <AppBreadcrumb />
      <RouterView v-slot="{ Component }">
        <component :is="Component" />
      </RouterView>
    </Navigation>

    <!-- 创建空间对话框 -->
    <CreateSpaceDialog
      v-model:is-show="showCreateSpaceDialog"
      @success="handleCreateSpaceSuccess"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, provide, ref, watch } from 'vue';

  import { useMediaQuery } from '@vueuse/core';
  import { Divider, Navigation } from 'bkui-vue';
  import { AngleDownFill } from 'bkui-vue/lib/icon';
  import {
    Blocks,
    Database,
    FileCode2,
    KeyRound,
    Layers,
    LayoutTemplate,
    ListTodo,
    PanelLeftClose,
    PanelLeftOpen,
    ScrollText,
    Settings,
    Store,
    Users,
  } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router';

  const { t } = useI18n();
  import { ListSpaces } from '@/api/spaceservice/api';
  import AppBreadcrumb from '@/components/layout/AppBreadcrumb.vue';
  import LanguageToggle from '@/components/layout/LanguageToggle.vue';
  import SpaceSelector from '@/components/layout/SpaceSelector.vue';
  import { type EnvironmentListState, environmentListStateKey } from '@/composables/useEnvironmentListState';
  import { type WorkbenchViewMode, useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { useUser } from '@/composables/useUser';
  import { ROUTE_NAMES, routePaths } from '@/router/constants';
  import { isLoginEnabled } from '@/utils/auth';
  import CreateSpaceDialog from '@/views/space/components/CreateSpaceDialog.vue';

  import type { CreateSpaceResponse, Space } from '@/api/spaceservice/types';

  const router = useRouter();
  const route = useRoute();

  const showCreateSpaceDialog = ref(false);
  const isLoadingSpaces = ref(false);
  const isPopoverShow = ref(false);
  const narrowWindow = useMediaQuery('(max-width: 1100px)');
  const menuPreference = ref<boolean>();
  const isSideMenuOpen = computed(() => menuPreference.value ?? !narrowWindow.value);
  const menuWidth = computed(() => (isSideMenuOpen.value ? 204 : 60));
  const toggleLabel = computed(() => t(isSideMenuOpen.value ? '收起导航' : '展开导航'));
  watch(narrowWindow, () => {
    menuPreference.value = undefined;
  });

  const { user, fetchCurrentUser, logout } = useUser();
  const workbench = useSpaceWorkbench();

  const allSpaces = ref<Space[]>([]);

  const displayUserName = computed(() => {
    return user.value?.displayName || user.value?.username || t('未登录');
  });

  const userAvatarInitial = computed(() => {
    const name = displayUserName.value.trim();
    return name ? name.charAt(0).toUpperCase() : '?';
  });

  const isLoggedIn = computed(() => isLoginEnabled() && !!user.value);

  const activeSpaceId = computed(() => {
    const id = route.params.spaceId || route.query.spaceId;
    return typeof id === 'string' ? id : '';
  });

  const showSideMenu = computed(() => Boolean(activeSpaceId.value));

  const topPlatformLinks = computed(() => [
    { key: 'home', label: t('空间管理'), to: routePaths.home() },
    { key: 'market', label: t('组件市场'), to: routePaths.componentMarket() },
    { key: 'audit', label: t('审计日志'), to: routePaths.audit() },
  ]);

  const currentSpace = computed(() => {
    if (!activeSpaceId.value || !allSpaces.value.length) return null;
    return allSpaces.value.find(s => s.spaceId === activeSpaceId.value) ?? null;
  });

  const listState = ref<EnvironmentListState | null>(null);
  provide(environmentListStateKey, listState);
  watch(activeSpaceId, id => {
    if (id !== listState.value?.spaceId) listState.value = null;
  });

  interface SideMenuItem {
    badge?: number;
    icon: typeof Layers;
    key: string;
    label: string;
    to: string;
  }

  const sideMenuGroups = computed<Array<{ items: SideMenuItem[]; key: string; name: string }>>(() => {
    const id = activeSpaceId.value;
    if (!id) return [];
    const stats = currentSpace.value?.statistics;
    if (workbench.isAvatarView.value) {
      return [
        {
          key: 'daily-ops',
          name: t('日常运维'),
          items: [
            {
              key: 'envs',
              label: t('环境管理'),
              icon: Layers,
              to: routePaths.spaceDetail(id, 'envs'),
              badge: stats?.environmentCount,
            },
            {
              key: 'zones',
              label: t('区表'),
              icon: Database,
              to: routePaths.spaceDetail(id, 'zones'),
            },
            {
              key: 'templates',
              label: t('环境模板'),
              icon: LayoutTemplate,
              to: routePaths.spaceDetail(id, 'templates'),
            },
            {
              key: 'tasks',
              label: t('任务中心'),
              icon: ListTodo,
              to: routePaths.spaceDetail(id, 'tasks'),
            },
          ],
        },
        {
          key: 'management',
          name: t('空间管理'),
          items: [
            {
              key: 'members',
              label: t('空间成员'),
              icon: Users,
              to: routePaths.spaceDetail(id, 'members'),
              badge: stats?.memberCount,
            },
            { key: 'settings', label: t('空间设置'), icon: Settings, to: routePaths.spaceDetail(id, 'settings') },
            { key: 'audit', label: t('审计日志'), icon: ScrollText, to: routePaths.audit(id) },
          ],
        },
      ];
    }
    return [
      {
        key: 'workspace',
        name: t('当前空间'),
        items: [
          {
            key: 'envs',
            label: t('环境'),
            icon: Layers,
            to: routePaths.spaceDetail(id),
            badge: stats?.environmentCount,
          },
          { key: 'components', label: t('共享组件'), icon: Blocks, to: routePaths.spaceDetail(id, 'components') },
          { key: 'templates', label: t('环境模板'), icon: LayoutTemplate, to: routePaths.spaceDetail(id, 'templates') },
          { key: 'configSets', label: t('配置集'), icon: FileCode2, to: routePaths.spaceDetail(id, 'configSets') },
        ],
      },
      {
        key: 'management',
        name: t('空间管理'),
        items: [
          {
            key: 'members',
            label: t('成员管理'),
            icon: Users,
            to: routePaths.spaceDetail(id, 'members'),
            badge: stats?.memberCount,
          },
          { key: 'credentials', label: t('凭证管理'), icon: KeyRound, to: routePaths.spaceDetail(id, 'credentials') },
          { key: 'settings', label: t('空间设置'), icon: Settings, to: routePaths.spaceDetail(id, 'settings') },
        ],
      },
      {
        key: 'platform',
        name: t('平台'),
        items: [
          { key: 'market', label: t('组件市场'), icon: Store, to: routePaths.componentMarket(id) },
          { key: 'audit', label: t('审计日志'), icon: ScrollText, to: routePaths.audit(id) },
        ],
      },
    ];
  });

  const activeMenuKey = computed(() => {
    if (route.name === ROUTE_NAMES.HOME) return 'home';
    if (route.name === ROUTE_NAMES.SPACE_DETAIL) {
      return String(route.params.tab || 'envs');
    }
    if (route.name === ROUTE_NAMES.MARKET || route.name === ROUTE_NAMES.MARKET_DETAIL) {
      return 'market';
    }
    if (route.name === ROUTE_NAMES.AUDIT) {
      return 'audit';
    }
    return 'envs';
  });

  async function handleCreateSpaceSuccess(response: CreateSpaceResponse) {
    await fetchSpaces();
    router.push(routePaths.spaceDetail(response.space?.spaceId || ''));
  }

  watch(
    activeSpaceId,
    id => {
      if (id && !isLoadingSpaces.value && !allSpaces.value.some(space => space.spaceId === id)) fetchSpaces();
      void workbench.loadConfig(id);
    },
    { immediate: true },
  );

  async function fetchSpaces() {
    isLoadingSpaces.value = true;
    try {
      const spaces: Space[] = [];
      for (let page = 1; ; page++) {
        const response = await ListSpaces({ page, pageSize: 100 }, { cancelOnRouteChange: false });
        const batch = response.spaces || [];
        spaces.push(...batch);
        if (batch.length < 100 || spaces.length >= (response.total ?? Infinity)) break;
      }
      allSpaces.value = spaces;
    } catch (error) {
      console.error('获取空间列表失败:', error);
    } finally {
      isLoadingSpaces.value = false;
    }
  }

  function handleGotoHome() {
    router.push(routePaths.home());
  }

  function handleLogout() {
    logout();
  }

  function handleSpaceChange(spaceId: string) {
    const tab = route.name === ROUTE_NAMES.SPACE_DETAIL ? String(route.params.tab || 'envs') : 'envs';
    router.push(routePaths.spaceDetail(spaceId, tab));
  }

  function handleSwitchView(mode: WorkbenchViewMode) {
    const id = activeSpaceId.value;
    if (!id) return;
    workbench.setView(id, mode);
    if (route.name === ROUTE_NAMES.SPACE_DETAIL) {
      const tab = String(route.params.tab || 'envs');
      if (mode === 'default' && (tab === 'zones' || tab === 'tasks')) {
        router.push(routePaths.spaceDetail(id, 'envs'));
      } else if (mode === 'avatar' && (tab === 'configSets' || tab === 'components' || tab === 'credentials')) {
        router.push(routePaths.spaceDetail(id, 'envs'));
      }
    }
  }

  provide('availableSpaces', allSpaces);
  provide('currentSpace', currentSpace);
  provide('refreshSpaces', fetchSpaces);

  const handleSpaceStatsRefresh = () => {
    fetchSpaces();
  };

  onMounted(() => {
    if (!user.value) {
      fetchCurrentUser();
    }
    fetchSpaces();
    window.addEventListener('space-stats-refresh', handleSpaceStatsRefresh);
  });

  onBeforeUnmount(() => {
    window.removeEventListener('space-stats-refresh', handleSpaceStatsRefresh);
  });
</script>

<style scoped>
  :deep(.bk-navigation-title) {
    flex: 0 0 360px;
    overflow: hidden;
  }
  .platform-shell :deep(.bk-navigation-header) {
    background-color: #182132;
    border-bottom: 1px solid #0f1622;
  }
  .view-switch {
    display: inline-flex;
    background: #101723;
    border: 1px solid #314059;
    border-radius: 2px;
    padding: 2px;
    gap: 2px;
  }
  .view-switch button {
    height: 26px;
    padding: 0 10px;
    border: 0;
    border-radius: 2px;
    background: transparent;
    color: #a7b4ca;
    font-size: 12px;
    white-space: nowrap;
    cursor: pointer;
  }
  .view-switch button:hover {
    color: #ffffff;
  }
  .view-switch button[aria-pressed='true'] {
    background: #3a84ff;
    color: #ffffff;
    font-weight: 500;
  }
  .top-nav-link {
    display: inline-flex;
    align-items: center;
    height: 30px;
    padding: 0 12px;
    border-radius: 2px;
    color: #a7b4ca;
    font-size: 13px;
    text-decoration: none;
    transition:
      background-color 0.12s,
      color 0.12s;
  }
  .top-nav-link:hover {
    background: #243147;
    color: #ffffff;
  }
  .top-nav-link[aria-current='page'] {
    background: #243147;
    color: #ffffff;
    font-weight: 500;
  }
  .platform-shell :deep(.bk-navigation-wrapper .navigation-nav .nav-slider) {
    background-color: #fff;
    border-right: 1px solid #dcdee5;
    cursor: default;
  }
  :deep(.navigation-nav) {
    flex-shrink: 0;
  }
  #main-navigation {
    display: flex;
    flex-direction: column;
    min-height: 100%;
  }
  .space-side-menu {
    flex: 1;
    row-gap: 8px;
    width: 100%;
    background-color: #fff;
  }
  .space-side-menu :deep(.bk-menu-group + .bk-menu-group) {
    border-top: 1px solid #eaebf0;
    padding-top: 8px;
  }
  .space-side-menu :deep(.bk-menu-group + .platform-group) {
    margin-top: auto;
  }
  .space-side-menu :deep(.group-name) {
    margin: 0;
    padding: 4px 16px 6px;
    height: auto;
    line-height: 1.4;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.04em;
    color: #979ba5;
  }
  .space-side-menu :deep(.bk-menu-item) {
    height: 36px;
    min-height: 36px;
    margin: 0;
    background: transparent;
  }
  .space-side-menu :deep(.item-content) {
    width: 100%;
    height: 100%;
    padding: 0;
  }
  .nav-link {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
    height: 100%;
    padding: 0 16px;
    border-left: 3px solid transparent;
    color: #63656e;
    font-size: 13px;
    text-decoration: none;
  }
  .nav-link-main {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .nav-badge {
    padding: 0 6px;
    height: 18px;
    line-height: 18px;
    border-radius: 2px;
    background: #f0f1f5;
    color: #63656e;
    font-size: 11px;
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
    font-variant-numeric: tabular-nums;
  }
  .nav-link:hover {
    background: #f5f7fa;
    color: #313238;
  }
  .nav-link[aria-current='page'] {
    background: #f0f5ff;
    border-color: #3a84ff;
    color: #3a84ff;
    font-weight: 600;
  }
  .nav-link[aria-current='page'] .nav-badge {
    background: #e1ecff;
    color: #3a84ff;
  }
  .nav-link:focus-visible {
    outline: 2px solid #3a84ff;
    outline-offset: -3px;
  }
  .compact :deep(.group-name) {
    display: none;
  }
  .compact .nav-link {
    justify-content: center;
    padding: 0;
  }
  .platform-shell :deep(.bk-navigation-wrapper .navigation-nav .nav-slider-footer) {
    display: none;
  }
  .platform-shell :deep(.bk-navigation-wrapper .nav-slider-list) {
    max-height: none;
  }
  .menu-footer {
    padding: 4px 12px;
    border-top: 1px solid #eaebf0;
  }
  .menu-toggle {
    width: 32px;
    height: 32px;
    color: #63656e;
  }
  @media (max-width: 760px) {
    :deep(.bk-navigation-title) {
      flex: 1 1 auto;
      padding: 0 8px;
      min-width: 0;
    }
    :deep(.bk-navigation-header) {
      padding-right: 8px;
    }
    :deep(.bk-navigation-header .header-right) {
      flex: 0 0 auto;
    }
  }
</style>
