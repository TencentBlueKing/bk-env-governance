<template>
  <div
    v-bkloading="{ loading }"
    class="flex flex-col h-[calc(100%-52px)] py-4"
  >
    <!-- 错误提示 -->
    <div
      v-if="error"
      class="flex-center flex-col py-20 text-content"
    >
      <p>{{ error }}</p>
      <button
        class="px-4 py-2 bg-primary text-white border-none rounded-sm text-sm cursor-pointer hover:brightness-90"
        @click="fetchSpaceData"
      >
        {{ t('重试') }}
      </button>
    </div>
    <div v-else>
      <div class="flex-between mb-6 px-6">
        <div class="flex items-center gap-3">
          <h1 class="text-xl font-semibold text-title m-0">
            {{ space?.displayName || space?.name }}
          </h1>
          <span
            :class="[
              'inline-flex px-2 py-0.5 rounded-sm text-xs w-fit',
              space?.labels?.type === 'personal' ? 'bg-[#E1ECFF] text-primary' : 'bg-[#E5F9F2] text-success',
            ]"
          >
            {{ space?.labels?.type === 'personal' ? t('个人') : t('团队') }}
          </span>
          <span
            v-if="space?.status === 'disabled'"
            class="inline-flex px-2 py-0.5 rounded-sm text-xs w-fit bg-btn-secondary text-text-light"
          >
            {{ t('已禁用') }}
          </span>
        </div>
        <div class="flex gap-3">
          <bk-button
            theme="primary"
            @click="goToCreateEnv"
          >
            {{ t('创建环境') }}
          </bk-button>
          <bk-button v-if="space?.labels?.type === 'team'">
            {{ t('成员管理') }}
          </bk-button>
          <bk-button
            v-if="space?.status === 'active'"
            theme="warning"
            @click="showDisableDialog = true"
          >
            {{ t('禁用空间') }}
          </bk-button>
          <bk-button
            v-else
            theme="primary"
            @click="handleEnableSpace"
          >
            {{ t('启用空间') }}
          </bk-button>
          <bk-button
            theme="danger"
            @click="openDeleteSpaceDialog"
          >
            {{ t('删除空间') }}
          </bk-button>
        </div>
      </div>
    </div>

    <div
      v-if="!error"
      class="grid grid-cols-4 gap-4 mb-6 px-6"
    >
      <StatCard
        :label="t('环境总数')"
        :unit="t('个')"
        :value="space?.statistics?.environmentCount || 0"
      />
      <StatCard
        :label="t('组件数量')"
        :unit="t('个')"
        :value="space?.statistics?.componentCount || 0"
      />
      <StatCard
        :label="t('成员数量')"
        :unit="t('人')"
        :value="space?.statistics?.memberCount || 0"
      />
      <StatCard :label="t('平均健康评分')">
        <div class="flex items-baseline gap-1">
          <span class="text-7 font-semibold leading-none text-success">100</span>
        </div>
      </StatCard>
    </div>

    <bk-tab
      v-if="!error"
      :active="activeTab"
      class="mx-6 bg-white border border-border"
      type="unborder-card"
      @change="handleTabChange"
    >
      <bk-tab-panel
        :label="t('环境列表')"
        name="envs"
      >
        <EnvironmentListTab
          :active="activeTab === 'envs'"
          :space-id="spaceId"
          @create="goToCreateEnv"
          @deleted="fetchSpaceData"
          @deploy-error="handleDeployError"
          @deploy-success="handleDeploySuccess"
          @edit-canvas="handleEditCanvas"
        />
      </bk-tab-panel>

      <bk-tab-panel
        :label="t('空间设置')"
        name="settings"
        render-directive="if"
      >
        <SpaceSettingsTab
          :space="space"
          :space-id="spaceId"
          @refresh="fetchSpaceData"
        />
      </bk-tab-panel>

      <bk-tab-panel
        :label="t('成员管理')"
        name="members"
        render-directive="if"
      >
        <MemberManagementTab
          :space-id="spaceId"
          @refresh="fetchSpaceData"
        />
      </bk-tab-panel>
    </bk-tab>

    <!-- Disable Space Confirm Dialog -->
    <DisableSpaceDialog
      v-model:is-show="showDisableDialog"
      :space="space"
      @success="fetchSpaceData"
    />

    <!-- Delete Space Dialog -->
    <DeleteSpaceDialog
      v-model:is-show="showDeleteSpaceDialog"
      :space="space"
      @success="handleDeleteSpaceSuccess"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import DeleteSpaceDialog from './components/DeleteSpaceDialog.vue';
  import DisableSpaceDialog from './components/DisableSpaceDialog.vue';
  import EnvironmentListTab from './components/EnvironmentListTab.vue';
  import MemberManagementTab from './components/MemberManagementTab.vue';
  import SpaceSettingsTab from './components/SpaceSettingsTab.vue';
  import { EnableSpace, GetSpace, ListSpaces } from '@/api/spaceservice/api';
  import StatCard from '@/components/common/StatCard.vue';
  import { routePaths } from '@/router/constants';

  import type { Environment } from '@/api/environmentservice/types';
  import type { Space } from '@/api/spaceservice/types';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const spaceId = computed(() => route.params.spaceId as string);

  // Tab 路由同步
  const SPACE_TABS = ['envs', 'settings', 'members'] as const;
  const DEFAULT_TAB = 'envs';
  const tabIdSet = new Set<string>(SPACE_TABS);
  const activeTab = computed(() => {
    const currentTab = String(route.params.tab || DEFAULT_TAB);
    return tabIdSet.has(currentTab) ? currentTab : DEFAULT_TAB;
  });

  const handleTabChange = (tabId: string) => {
    if (!tabIdSet.has(tabId) || tabId === activeTab.value) {
      return;
    }
    router.push(routePaths.spaceDetail(spaceId.value, tabId));
  };

  // 加载状态
  const loading = ref(false);
  const error = ref<null | string>(null);

  // 数据状态
  const space = ref<null | Space>(null);
  const allSpaces = ref<Array<{ id: string; name: string }>>([]);

  // Dialogs
  const showDisableDialog = ref(false);
  const showDeleteSpaceDialog = ref(false);

  // 获取空间数据
  const fetchSpaceData = async () => {
    const currentSpaceId = spaceId.value;
    if (!currentSpaceId) {
      error.value = t('空间 ID 无效');
      return;
    }

    loading.value = true;
    error.value = null;

    try {
      // 关键数据请求（任一失败即进入错误态）
      const [spaceRes, spacesRes] = await Promise.all([
        GetSpace({ spaceId: currentSpaceId }),
        ListSpaces({ pageSize: 100 }),
      ]);

      space.value = spaceRes.space;
      allSpaces.value = (spacesRes.spaces || []).map(s => ({
        id: s.spaceId,
        name: s.name || s.displayName,
      }));
    } catch (e) {
      console.error('获取空间数据失败:', e);
      error.value = e.message || t('加载失败，请重试');
    } finally {
      loading.value = false;
    }
  };

  // 页面加载时获取数据
  onMounted(() => {
    fetchSpaceData();
  });

  // 监听路由参数变化重新加载数据
  // 只有在当前路由是 SpaceDetail 时才执行，避免 keep-alive 缓存导致的误触发
  watch(
    () => route.params.spaceId,
    (newId: string | string[], oldId: string | string[]) => {
      if (newId && newId !== oldId && route.name === 'SpaceDetail') {
        fetchSpaceData();
      }
    },
  );

  const goToCreateEnv = () => {
    router.push(routePaths.envCreate(spaceId.value));
  };

  const handleEditCanvas = (env: Environment) => {
    const targetEnvId = env?.environmentId || env?.id || '';
    if (!targetEnvId) {
      Message({ theme: 'error', message: t('环境信息不完整，无法编排') });
      return;
    }
    router.push(routePaths.envEdit(spaceId.value, targetEnvId));
  };

  const handleDeploySuccess = async () => {
    await fetchSpaceData();
  };

  const handleDeployError = async (payload: { env: Environment; failureReason: string }) => {
    Message({ theme: 'error', message: payload.failureReason });
    await fetchSpaceData();
  };

  // 空间操作
  const openDeleteSpaceDialog = () => {
    showDeleteSpaceDialog.value = true;
  };

  /** 删除空间成功后跳转回列表 */
  const handleDeleteSpaceSuccess = () => {
    router.push(routePaths.spaceList());
  };

  const handleEnableSpace = async () => {
    try {
      await EnableSpace({ spaceId: spaceId.value });
      Message({ theme: 'success', message: t('空间已启用') });
      fetchSpaceData();
    } catch (e) {
      console.error('启用空间失败:', e);
    }
  };
</script>
