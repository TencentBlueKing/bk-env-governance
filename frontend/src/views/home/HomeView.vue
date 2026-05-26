<template>
  <div
    v-bkloading="{ loading }"
    class="mx-auto max-w-360 bg-bg p-6 flex flex-col max-h-full"
  >
    <!-- 页面头部 -->
    <div class="mb-6 flex-between">
      <h1 class="m-0 text-xl font-semibold text-title">{{ t('环境治理门户') }}</h1>
      <bk-button
        theme="primary"
        @click="showCreateSpaceDialog = true"
      >
        {{ t('创建空间') }}
      </bk-button>
    </div>

    <!-- 全局统计区 -->
    <div class="mb-6 grid grid-cols-4 gap-4">
      <StatCard
        :label="t('总空间数')"
        :value="stats.totalSpaces"
      />
      <StatCard
        :label="t('总环境数')"
        :value="stats.totalEnvs"
      />
      <StatCard
        highlight
        :label="t('资源总使用率')"
      >
        <div class="text-7 font-semibold leading-none text-primary">{{ stats.resourceUsage }}%</div>
        <div class="h-1 overflow-hidden rounded-sm bg-btn-secondary">
          <div
            class="h-full rounded-sm bg-primary"
            :style="{ width: stats.resourceUsage + '%' }"
          />
        </div>
      </StatCard>
      <StatCard :label="t('健康度分布')">
        <div class="inline-flex self-start rounded-sm bg-[#E5F6ED] px-3 py-1">
          <span class="text-xl font-semibold text-success whitespace-nowrap">{{ healthStatus }}</span>
        </div>
      </StatCard>
    </div>

    <!-- 筛选区 -->
    <div class="mb-6 flex gap-3">
      <bk-input
        v-model="searchQuery"
        class="!w-100"
        :clearable="true"
        :placeholder="t('搜索空间名称')"
        type="search"
      />
      <bk-select
        v-model="typeFilter"
        class="w-35"
        :clearable="false"
      >
        <bk-option
          v-for="option in typeOptions"
          :key="option.value"
          :label="option.label"
          :value="option.value"
        />
      </bk-select>
    </div>

    <!-- 空间卡片列表 -->
    <div
      v-if="filteredSpaces.length && !loading"
      class="grid grid-cols-3 gap-4 flex-1 overflow-y-auto"
    >
      <div
        v-for="space in filteredSpaces"
        :key="space.spaceId"
        :class="[
          'flex cursor-pointer flex-col gap-2 rounded-sm border border-border bg-white p-4 transition-all',
          space.status === 'disabled'
            ? 'bg-table-header! opacity-80 [&_.space-card-name]:text-text-light! hover:border-border! hover:shadow-none!'
            : 'hover:border-primary hover:shadow-[0_4px_12px_rgba(0,0,0,0.08)]',
        ]"
        @click="goToSpace(space.spaceId!)"
      >
        <div class="flex items-start justify-between">
          <div class="flex items-start gap-2">
            <span class="flex flex-col">
              <span class="space-card-name text-base font-semibold text-title">{{ space.displayName || '--' }}</span>
              <span class="text-[#979BA5]">{{ space.name }}</span>
            </span>
            <bk-tag :theme="getSpaceType(space) === 'personal' ? 'info' : 'success'">
              {{ getSpaceType(space) === 'personal' ? t('个人') : t('团队') }}
            </bk-tag>
            <span
              v-if="space.status === 'disabled'"
              class="inline-flex rounded-sm bg-btn-secondary px-2 py-1 text-xs text-text-light"
            >
              {{ t('已禁用') }}
            </span>
          </div>
          <div @click.stop>
            <bk-popover
              :arrow="false"
              ext-cls="!px-0 !py-1"
              :is-show="popoverVisibleMap.get(space.spaceId!)"
              placement="bottom-start"
              theme="light"
              trigger="manual"
              @after-hidden="popoverVisibleMap.set(space.spaceId!, false)"
            >
              <EllipsisVertical
                class="flex items-center justify-center cursor-pointer hover:bg-[#f0f5ff] rounded-full p-1 text-[#979BA5]"
                :size="24"
                @click="togglePopover(space.spaceId!)"
              />
              <template #content>
                <div class="min-w-25">
                  <div
                    class="flex items-center gap-2 px-3 py-1.5 text-xs text-content cursor-pointer whitespace-nowrap hover:bg-bg"
                    @click="onMenuAction(space.spaceId!, () => goToCreateEnv(space.spaceId))"
                  >
                    <span>{{ t('创建环境') }}</span>
                  </div>
                  <div
                    v-if="space.status === 'disabled'"
                    class="flex items-center gap-2 px-3 py-1.5 text-xs text-content cursor-pointer whitespace-nowrap hover:bg-bg"
                    @click="onMenuAction(space.spaceId!, () => handleEnableSpace(space))"
                  >
                    <span>{{ t('启用') }}</span>
                  </div>
                  <div
                    v-else
                    class="flex items-center gap-2 px-3 py-1.5 text-xs text-content cursor-pointer whitespace-nowrap hover:bg-bg"
                    @click="onMenuAction(space.spaceId!, () => handleDisableSpace(space))"
                  >
                    <span>{{ t('禁用') }}</span>
                  </div>
                  <div
                    class="flex items-center gap-2 px-3 py-1.5 text-xs text-danger cursor-pointer whitespace-nowrap hover:bg-[#fef0f0]"
                    @click="onMenuAction(space.spaceId!, () => openDeleteSpaceDialog(space))"
                  >
                    <span>{{ t('删除') }}</span>
                  </div>
                </div>
              </template>
            </bk-popover>
          </div>
        </div>
        <KeyValueField
          bold
          :label="t('环境数量')"
          :value="space.statistics?.environmentCount || 0"
        />
        <KeyValueField :label="t('资源使用率')">
          <bk-progress
            :percent="getUsagePercent(space)"
            :show-text="true"
            :theme="getProgressBarColor(getUsagePercent(space))"
          />
        </KeyValueField>
      </div>
    </div>

    <!-- 空状态 -->
    <bk-exception
      v-if="!filteredSpaces.length && !loading"
      class="px-5 py-20"
      type="empty"
    >
      <template #description>
        <span>{{ searchQuery || typeFilter !== 'all' ? t('没有找到匹配的空间') : t('还没有创建任何空间') }}</span>
      </template>
    </bk-exception>

    <!-- 禁用空间确认弹窗 -->
    <DisableSpaceDialog
      v-model:is-show="showDisableDialog"
      :space="pendingSpace"
      @success="handleSpaceActionSuccess"
    />

    <!-- 删除空间确认弹窗 -->
    <DeleteSpaceDialog
      v-model:is-show="showDeleteSpaceDialog"
      :space="pendingSpace"
      @success="handleSpaceActionSuccess"
    />

    <!-- 创建空间对话框 -->
    <CreateSpaceDialog
      v-model:is-show="showCreateSpaceDialog"
      @success="handleCreateSpaceSuccess"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

  import { Message } from 'bkui-vue';
  import { EllipsisVertical } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import { EnableSpace, ListSpaces } from '@/api/spaceservice/api';
  import KeyValueField from '@/components/common/KeyValueField.vue';
  import StatCard from '@/components/common/StatCard.vue';
  import { routePaths } from '@/router/constants';
  import { getSpaceUsagePercent } from '@/views/home/spaceUsage';
  import CreateSpaceDialog from '@/views/space/components/CreateSpaceDialog.vue';
  import DeleteSpaceDialog from '@/views/space/components/DeleteSpaceDialog.vue';
  import DisableSpaceDialog from '@/views/space/components/DisableSpaceDialog.vue';

  import type { ListSpacesResponse, Space } from '@/api/spaceservice/types';

  const { t } = useI18n();
  const router = useRouter();
  const searchQuery = ref('');
  const typeFilter = ref('all');
  const showCreateSpaceDialog = ref(false);
  const showDisableDialog = ref(false);
  const showDeleteSpaceDialog = ref(false);
  const pendingSpace = ref<null | Space>(null);
  const loading = ref(false);
  const spaces = ref<Space[]>([]);
  const listResponse = ref<ListSpacesResponse | null>(null);
  const popoverVisibleMap = reactive(new Map<string, boolean>());

  const togglePopover = (spaceId: string) => {
    const current = popoverVisibleMap.get(spaceId) ?? false;
    // 先关闭所有其他 popover
    for (const key of popoverVisibleMap.keys()) {
      popoverVisibleMap.set(key, false);
    }
    popoverVisibleMap.set(spaceId, !current);
  };

  const hidePopover = (spaceId: string) => {
    popoverVisibleMap.set(spaceId, false);
  };

  const onMenuAction = (spaceId: string, action: () => void) => {
    hidePopover(spaceId);
    action();
  };

  const hideAllPopovers = () => {
    for (const key of popoverVisibleMap.keys()) {
      popoverVisibleMap.set(key, false);
    }
  };

  const stats = computed(() => {
    const totalEnvs = spaces.value.reduce((sum, s) => sum + (s.statistics?.environmentCount || 0), 0);
    const totalComponents = spaces.value.reduce((sum, s) => sum + (s.statistics?.componentCount || 0), 0);
    const maxEnvs = spaces.value.length * 10;
    const maxComponents = spaces.value.length * 200;
    const envUsage = maxEnvs > 0 ? (totalEnvs / maxEnvs) * 100 : 0;
    const compUsage = maxComponents > 0 ? (totalComponents / maxComponents) * 100 : 0;
    const resourceUsage = Math.round((envUsage + compUsage) / 2);

    return {
      totalSpaces: listResponse.value?.total || 0,
      totalEnvs,
      resourceUsage: Math.min(resourceUsage, 100),
    };
  });

  const healthStatus = computed(() => {
    const unhealthy = spaces.value.filter(s => s.status === 'disabled').length;
    if (unhealthy === 0) return t('优秀');
    if (unhealthy <= 2) return t('良好');
    return t('警告');
  });

  const typeOptions = computed(() => [
    { value: 'all', label: t('全部') },
    { value: 'personal', label: t('个人空间') },
    { value: 'team', label: t('团队空间') },
  ]);

  const fetchSpaces = async () => {
    loading.value = true;
    try {
      const response = await ListSpaces({
        page: 1,
        pageSize: 100,
      });
      listResponse.value = response;
      spaces.value = response.spaces || [];
    } catch (error) {
      console.error('Failed to fetch spaces:', error);
    } finally {
      loading.value = false;
    }
  };

  const filteredSpaces = computed(() => {
    return spaces.value.filter(space => {
      const matchesSearch =
        (space.name?.toLowerCase().includes(searchQuery.value.toLowerCase()) ?? false) ||
        (space.displayName?.toLowerCase().includes(searchQuery.value.toLowerCase()) ?? false);
      const spaceType = getSpaceType(space);
      const matchesType = typeFilter.value === 'all' || spaceType === typeFilter.value;
      return matchesSearch && matchesType;
    });
  });

  const getSpaceType = (space: Space): string => {
    return space.labels?.type === 'personal' ? 'personal' : 'team';
  };

  const getUsagePercent = (space: Space): number => {
    return getSpaceUsagePercent(space);
  };

  const getProgressBarColor = (usage: number): string => {
    if (usage <= 60) return 'primary';
    if (usage <= 80) return 'warning';
    return 'danger';
  };

  const goToSpace = (id: string) => {
    router.push(routePaths.spaceDetail(id));
  };

  const goToCreateEnv = (spaceId: string) => {
    router.push(routePaths.envCreate(spaceId));
  };

  const handleCreateSpaceSuccess = async () => {
    await fetchSpaces();
  };

  const handleDisableSpace = (space: Space) => {
    if (!space.spaceId) return;
    pendingSpace.value = space;
    showDisableDialog.value = true;
  };

  const handleEnableSpace = async (space: Space) => {
    if (!space?.spaceId) return;

    try {
      await EnableSpace({ spaceId: space.spaceId });
      Message({ theme: 'success', message: t('空间 "{name}" 已启用', { name: space.name }) });
      await fetchSpaces();
    } catch (error) {
      console.error('Failed to enable space:', error);
    }
  };

  const openDeleteSpaceDialog = (space: Space) => {
    pendingSpace.value = space;
    showDeleteSpaceDialog.value = true;
  };

  /** 禁用/启用/删除空间成功后刷新列表 */
  const handleSpaceActionSuccess = async () => {
    await fetchSpaces();
  };

  onMounted(() => {
    fetchSpaces();
    document.addEventListener('click', hideAllPopovers);
  });

  onBeforeUnmount(() => {
    document.removeEventListener('click', hideAllPopovers);
  });
</script>
