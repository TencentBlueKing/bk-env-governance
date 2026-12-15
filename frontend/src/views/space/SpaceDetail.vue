<template>
  <div
    v-bkloading="{ loading }"
    class="space-detail flex flex-col min-h-0 min-w-0 h-[calc(100%-52px)] gap-3 py-4 px-5 max-sm:px-3 overflow-auto text-[12px]"
  >
    <!-- 错误提示 -->
    <div
      v-if="error"
      class="flex-center flex-col py-20 text-content"
    >
      <p>{{ error }}</p>
      <bk-button
        theme="primary"
        @click="fetchSpaceData"
      >
        {{ t('重试') }}
      </bk-button>
    </div>
    <div
      v-else
      class="shrink-0 flex-between flex-wrap gap-3 min-h-[40px]"
    >
      <div class="flex flex-wrap min-w-0 items-center gap-2.5">
        <h1 class="text-[17px] font-semibold text-title m-0 leading-[1.3] [overflow-wrap:anywhere]">
          {{ currentSectionTitle }}
        </h1>
        <span
          v-if="space"
          :class="[
            'inline-flex items-center px-1.5 py-0.5 rounded-[2px] text-[11px] w-fit',
            space?.labels?.type === 'personal' ? 'bg-primary-tag text-primary' : 'bg-success-bg text-success',
          ]"
        >
          {{ space?.labels?.type === 'personal' ? t('个人') : t('团队') }}
        </span>
        <span
          v-if="space?.status === 'disabled'"
          class="inline-flex items-center px-1.5 py-0.5 rounded-[2px] text-[11px] w-fit bg-btn-secondary text-content"
        >
          {{ t('已禁用') }}
        </span>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <bk-button
          v-if="activeTab === 'envs'"
          theme="primary"
          @click="goToCreateEnv"
        >
          {{ t('创建环境') }}
        </bk-button>
      </div>
    </div>

    <div
      v-if="!error && activeTab === 'settings'"
      class="flex-1 min-h-0 min-w-0 overflow-auto"
    >
      <SpaceSettingsTab
        :space="space"
        :space-id="spaceId"
        @delete="openDeleteSpaceDialog"
        @disable="showDisableDialog = true"
        @enable="handleEnableSpace"
        @refresh="fetchSpaceData"
      />
    </div>

    <div
      v-else-if="!error && activeTab === 'envs' && workbench.isAvatarView.value"
      class="flex-1 min-h-0 min-w-0 flex flex-col gap-3"
    >
      <AvatarEnvList
        :key="spaceId"
        :active="true"
        :space-id="spaceId"
        :space-name="space?.displayName || space?.name || spaceId"
        @refresh="fetchSpaceData"
      />
    </div>

    <div
      v-else-if="!error && activeTab === 'zones'"
      class="flex-1 min-h-0 min-w-0 flex flex-col gap-3"
    >
      <AvatarZoneList
        :key="spaceId"
        :space-id="spaceId"
      />
    </div>

    <div
      v-else-if="!error && activeTab === 'tasks'"
      class="flex-1 min-h-0 min-w-0 flex flex-col gap-3"
    >
      <AvatarTaskCenter
        :key="spaceId"
        :space-id="spaceId"
      />
    </div>

    <div
      v-else-if="!error && activeTab === 'envs'"
      class="flex-1 min-h-0 min-w-0 flex flex-col gap-3"
    >
      <div
        v-if="space"
        class="shrink-0 grid grid-cols-1 sm:grid-cols-3 gap-3"
      >
        <div class="gov-panel px-3.5 py-2.5 flex flex-col gap-1">
          <div class="text-[12px] text-text-light">{{ t('环境总数') }}</div>
          <strong class="text-[20px] font-semibold leading-[1.25] text-title font-mono tabular-nums">
            {{ space?.statistics?.environmentCount ?? '--' }}
          </strong>
          <div class="text-[12px] text-content truncate">
            {{ space.displayName || space.name || spaceId }}
          </div>
        </div>
        <div class="gov-panel px-3.5 py-2.5 flex flex-col gap-1">
          <div class="text-[12px] text-text-light">{{ t('组件实例总数') }}</div>
          <strong class="text-[20px] font-semibold leading-[1.25] text-title font-mono tabular-nums">
            {{ space?.statistics?.componentCount ?? '--' }}
          </strong>
          <div class="text-[12px] text-content">{{ t('当前空间') }}</div>
        </div>
        <button
          class="gov-panel px-3.5 py-2.5 flex flex-col gap-1 text-left cursor-pointer hover:border-primary transition-colors"
          type="button"
          @click="router.push(routePaths.spaceDetail(spaceId, 'members'))"
        >
          <div class="text-[12px] text-text-light">{{ t('成员数量') }}</div>
          <strong class="text-[20px] font-semibold leading-[1.25] text-primary font-mono tabular-nums">
            {{ space?.statistics?.memberCount ?? '--' }}
          </strong>
          <div class="text-[12px] text-content">{{ t('管理空间成员') }}</div>
        </button>
      </div>

      <div class="gov-panel flex-1 min-h-0 min-w-0 flex flex-col overflow-hidden">
        <EnvironmentListTab
          :key="spaceId"
          :active="true"
          :space-id="spaceId"
          @create="goToCreateEnv"
          @created="fetchSpaceData"
          @deleted="fetchSpaceData"
          @deploy-error="handleDeployError"
          @deploy-success="handleDeploySuccess"
        />
      </div>
    </div>

    <div
      v-else-if="!error"
      class="gov-panel flex-1 min-h-0 min-w-0 flex flex-col overflow-hidden"
    >
      <SpaceComponentListTab
        v-if="activeTab === 'components'"
        :active="true"
        :space-id="spaceId"
      />

      <div
        v-else-if="activeTab === 'templates'"
        class="flex-1 min-h-0 flex flex-col overflow-hidden"
      >
        <div
          v-if="workbench.isAvatarView.value"
          class="px-4 py-2 bg-[#f0f5ff] border-b border-[#d4e3ff] text-[12px] text-[#313238] flex items-center justify-between gap-2 shrink-0"
        >
          <span>
            {{
              t(
                '与默认视图共享空间环境模板，可直接配置游戏运行实例、区表、端口暴露与应用脚本；如需编排更多组件可切换为标准编辑。',
              )
            }}
          </span>
        </div>
        <TemplateManagementTab
          :key="spaceId"
          :avatar-view="workbench.isAvatarView.value"
          :space-id="spaceId"
        />
      </div>

      <ConfigSetManagementTab
        v-else-if="activeTab === 'configSets'"
        :active="true"
        :space-id="spaceId"
      />

      <div
        v-else-if="activeTab === 'members'"
        class="flex-1 min-h-0 flex flex-col overflow-hidden"
      >
        <MemberManagementTab
          :space-id="spaceId"
          @refresh="fetchSpaceData"
        />
      </div>

      <div
        v-else-if="activeTab === 'credentials'"
        class="flex-1 min-h-0 flex flex-col overflow-hidden"
      >
        <CredentialManagementTab :space-id="spaceId" />
      </div>
    </div>

    <!-- 禁用空间确认弹窗 -->
    <DisableSpaceDialog
      v-model:is-show="showDisableDialog"
      :space="space"
      @success="fetchSpaceData"
    />

    <!-- 删除空间弹窗 -->
    <DeleteSpaceDialog
      v-model:is-show="showDeleteSpaceDialog"
      :space="space"
      @success="handleDeleteSpaceSuccess"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import ConfigSetManagementTab from './components/ConfigSetManagementTab.vue';
  import CredentialManagementTab from './components/CredentialManagementTab.vue';
  import DeleteSpaceDialog from './components/DeleteSpaceDialog.vue';
  import DisableSpaceDialog from './components/DisableSpaceDialog.vue';
  import EnvironmentListTab from './components/EnvironmentListTab.vue';
  import MemberManagementTab from './components/MemberManagementTab.vue';
  import SpaceComponentListTab from './components/SpaceComponentListTab.vue';
  import SpaceSettingsTab from './components/SpaceSettingsTab.vue';
  import TemplateManagementTab from './components/TemplateManagementTab.vue';
  import { EnableSpace, GetSpace, ListSpaces } from '@/api/spaceservice/api';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { routePaths } from '@/router/constants';
  import AvatarEnvList from '@/views/workbench/AvatarEnvList.vue';
  import AvatarTaskCenter from '@/views/workbench/AvatarTaskCenter.vue';
  import AvatarZoneList from '@/views/workbench/AvatarZoneList.vue';

  import type { Environment } from '@/api/environmentservice/types';
  import type { SpaceDetail } from '@/api/spaceservice/types';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const spaceId = computed(() => route.params.spaceId as string);
  const workbench = useSpaceWorkbench();

  // 左侧菜单 / 路由 tab 同步
  const SPACE_TABS = [
    'envs',
    'zones',
    'tasks',
    'templates',
    'components',
    'configSets',
    'settings',
    'members',
    'credentials',
  ] as const;
  const DEFAULT_TAB = 'envs';
  const tabIdSet = new Set<string>(SPACE_TABS);
  const activeTab = computed(() => {
    const currentTab = String(route.params.tab || DEFAULT_TAB);
    return tabIdSet.has(currentTab) ? currentTab : DEFAULT_TAB;
  });

  const currentSectionTitle = computed(() => {
    const titleMap: Record<string, string> = {
      envs: workbench.isAvatarView.value ? t('环境') : t('环境列表'),
      zones: t('区表'),
      tasks: t('任务中心'),
      templates: t('环境模板'),
      components: t('共享组件'),
      configSets: t('配置集'),
      settings: t('空间设置'),
      members: t('成员管理'),
      credentials: t('凭证管理'),
    };
    return titleMap[activeTab.value] || space.value?.displayName || space.value?.name || t('空间详情');
  });

  // 加载状态
  const loading = ref(false);
  const error = ref<null | string>(null);

  // 数据状态
  const space = ref<null | SpaceDetail>(null);
  const allSpaces = ref<Array<{ id: string; name: string }>>([]);
  let requestVersion = 0;
  let disposed = false;

  // Dialogs
  const showDisableDialog = ref(false);
  const showDeleteSpaceDialog = ref(false);

  // 获取空间数据
  const fetchSpaceData = async () => {
    const currentSpaceId = spaceId.value;
    const version = ++requestVersion;
    const isCurrent = () => !disposed && version === requestVersion && currentSpaceId === spaceId.value;
    if (!currentSpaceId) {
      space.value = null;
      allSpaces.value = [];
      loading.value = false;
      error.value = t('空间 ID 无效');
      return;
    }

    loading.value = true;
    error.value = null;
    space.value = null;
    allSpaces.value = [];

    try {
      // 关键数据请求（任一失败即进入错误态）
      const [spaceRes, spacesRes] = await Promise.all([
        GetSpace({ spaceId: currentSpaceId }),
        ListSpaces({ pageSize: 100 }),
      ]);

      if (!isCurrent()) return;
      space.value = spaceRes.space ?? null;
      allSpaces.value = (spacesRes.spaces || []).map(s => ({
        id: s.spaceId,
        name: s.name || s.displayName,
      }));
    } catch (e) {
      if (!isCurrent()) return;
      console.error('获取空间数据失败:', e);
      error.value = e instanceof Error ? e.message : t('加载失败，请重试');
    } finally {
      if (isCurrent()) loading.value = false;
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

  onBeforeUnmount(() => {
    disposed = true;
    requestVersion += 1;
  });

  const goToCreateEnv = () => {
    router.push(routePaths.envCreate(spaceId.value));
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

<style scoped>
  .space-detail :deep(.bk-button) {
    border-radius: 2px;
    font-size: 14px;
  }
</style>
