<template>
  <div class="flex flex-col h-full flex-nowrap">
    <Navigation
      navigation-type="top-bottom"
      :need-menu="false"
    >
      <template #side-header>
        <span
          class="text-[16px] text-[#eaebf0] font-bold cursor-pointer"
          @click="handleGotoHome"
        >
          {{ t('蓝鲸环境治理平台') }}
        </span>
        <template v-if="!isHomeRoute">
          <Divider
            class="!h-[16px] !mx-[12px]"
            color="#182132"
            direction="vertical"
            type="solid"
          />
          <SpaceSelector
            v-model="currentSpaceId"
            :loading="isLoadingSpaces"
            :spaces="allSpaces"
            @change="handleSpaceChange"
            @create="showCreateSpaceDialog = true"
            @manage="handleGotoHome"
          />
        </template>
      </template>
      <template #header>
        <div class="flex w-full items-center justify-between text-[14px] text-[#96A2B9]">
          <span
            v-if="!isHomeRoute"
            class="flex items-center"
          >
            <RouterLink
              v-for="item in navItems"
              :key="item.id"
              :class="[
                'px-[16px] text-[#96A2B9] no-underline',
                {
                  'nav-active': item.id === route.meta.navId,
                  'hover:text-[#C2CEE5]': item.id !== route.meta.navId,
                },
              ]"
              :to="item.path"
            >
              {{ item.name }}
            </RouterLink>
          </span>
          <span v-else />
          <span class="flex items-center">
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
              <div class="flex cursor-pointer items-center">
                <span class="mr-[5px]">{{ displayUserName }}</span>
                <AngleDownFill :class="[isPopoverShow ? '' : 'rotate-180']" />
              </div>
              <template #content>
                <ul class="m-0 list-none p-0">
                  <li
                    v-if="isLoggedIn"
                    class="cursor-pointer px-[16px] py-[6px] text-[14px] text-[#63656e] hover:bg-[#f5f7fa] hover:text-primary"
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
  import { computed, onMounted, provide, ref, watch } from 'vue';

  import { Divider, Navigation } from 'bkui-vue';
  import { AngleDownFill } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router';

  const { t } = useI18n();
  import { ListSpaces } from '@/api/spaceservice/api';
  import AppBreadcrumb from '@/components/layout/AppBreadcrumb.vue';
  import LanguageToggle from '@/components/layout/LanguageToggle.vue';
  import SpaceSelector from '@/components/layout/SpaceSelector.vue';
  import { useUser } from '@/composables/useUser';
  import { ROUTE_NAMES, routePaths } from '@/router/constants';
  import { isLoginEnabled } from '@/utils/auth';
  import CreateSpaceDialog from '@/views/space/components/CreateSpaceDialog.vue';

  import type { CreateSpaceResponse, Space } from '@/api/spaceservice/types';

  const CURRENT_SPACE_KEY = 'env-governance-current-space';

  const router = useRouter();
  const route = useRoute();

  const showCreateSpaceDialog = ref(false);
  const isLoadingSpaces = ref(false);
  const isPopoverShow = ref(false);

  const { user, fetchCurrentUser, logout } = useUser();

  const savedSpaceId = localStorage.getItem(CURRENT_SPACE_KEY) || '';
  const currentSpaceId = ref(savedSpaceId);
  const allSpaces = ref<Space[]>([]);

  const displayUserName = computed(() => {
    return user.value?.displayName || user.value?.username || t('未登录');
  });

  const isLoggedIn = computed(() => isLoginEnabled() && !!user.value);

  const isHomeRoute = computed(() => route?.name === ROUTE_NAMES.HOME);

  const navItems = computed(() => {
    const spaceId = route.params.spaceId as string;
    if (!spaceId) return [];
    return [
      { id: 'envs', name: t('我的环境'), path: `/spaces/${spaceId}` },
      { id: 'market', name: t('组件市场'), path: `/spaces/${spaceId}/market` },
      { id: 'audit', name: t('审计日志'), path: `/spaces/${spaceId}/audit` },
    ];
  });

  async function handleCreateSpaceSuccess(response: CreateSpaceResponse) {
    await fetchSpaces();
    setCurrentSpaceId(response.space?.spaceId || '');
    router.push(routePaths.spaceDetail(response.space?.spaceId || ''));
  }

  const currentSpace = computed(() => {
    if (!currentSpaceId.value || !allSpaces.value.length) return null;
    return allSpaces.value.find(s => s.spaceId === currentSpaceId.value) ?? null;
  });

  async function fetchSpaces() {
    isLoadingSpaces.value = true;
    try {
      const response = await ListSpaces({ page: 1, pageSize: 100 });
      allSpaces.value = response.spaces || [];

      if (allSpaces.value.length > 0 && currentSpaceId.value) {
        const exists = allSpaces.value.some(s => s.spaceId === currentSpaceId.value);
        if (!exists) {
          setCurrentSpaceId(allSpaces.value[0].spaceId!);
        }
      }
    } catch (error) {
      console.error('获取空间列表失败:', error);
    } finally {
      isLoadingSpaces.value = false;
    }
  }

  function handleGotoHome() {
    currentSpaceId.value = '';
    localStorage.removeItem(CURRENT_SPACE_KEY);
    router.push(routePaths.home());
  }

  function handleLogout() {
    logout();
  }

  function handleSpaceChange(spaceId: string) {
    setCurrentSpaceId(spaceId);
    router.push(routePaths.spaceDetail(spaceId));
  }

  function setCurrentSpaceId(spaceId: string) {
    currentSpaceId.value = spaceId;
    localStorage.setItem(CURRENT_SPACE_KEY, spaceId);
  }

  watch(
    () => route.params.spaceId,
    newSpaceId => {
      if (newSpaceId && typeof newSpaceId === 'string') {
        syncCurrentSpaceWithRoute(newSpaceId);
      }
    },
    { immediate: true },
  );

  async function syncCurrentSpaceWithRoute(spaceId: string) {
    if (!spaceId) return;
    const found = allSpaces.value.find(s => String(s.spaceId) === String(spaceId));
    if (found) {
      setCurrentSpaceId(found.spaceId!);
      return;
    }
    await fetchSpaces();
    const refreshed = allSpaces.value.find(s => String(s.spaceId) === String(spaceId));
    if (refreshed) {
      setCurrentSpaceId(refreshed.spaceId!);
    }
  }

  provide('currentSpace', currentSpace);
  provide('refreshSpaces', fetchSpaces);

  onMounted(() => {
    if (!user.value) {
      fetchCurrentUser();
    }
    fetchSpaces();
  });
</script>

<style scoped>
  :deep(.bk-navigation-title) {
    flex: 0 0 370px;
  }
  .nav-active {
    color: #fff;
  }
</style>
