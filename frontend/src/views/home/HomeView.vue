<template>
  <div
    v-bkloading="{ loading }"
    class="mx-auto max-w-[1440px] bg-bg px-5 py-4 flex flex-col gap-3"
  >
    <!-- 页头 -->
    <div class="flex flex-wrap items-center justify-between gap-3 min-h-[40px]">
      <div class="flex items-center gap-2.5 min-w-0">
        <h1 class="m-0 text-[17px] font-semibold text-title leading-[1.3]">{{ t('空间管理') }}</h1>
        <span class="text-xs text-text-light">
          {{ t('点击任意空间进入环境治理工作台') }}
        </span>
      </div>
      <bk-button
        theme="primary"
        @click="showCreateSpaceDialog = true"
      >
        {{ t('创建空间') }}
      </bk-button>
    </div>

    <!-- 汇总 KPI 条 -->
    <div
      v-if="overviewMetrics.length"
      class="grid grid-cols-1 sm:grid-cols-3 gap-3"
    >
      <div
        v-for="item in overviewMetrics"
        :key="item.label"
        class="gov-panel px-3.5 py-2.5 flex flex-col gap-1"
      >
        <div class="text-[12px] text-text-light">{{ item.label }}</div>
        <strong class="text-[20px] font-semibold leading-[1.25] text-title font-mono tabular-nums">
          {{ item.value }}
        </strong>
      </div>
    </div>

    <!-- 空间列表面板 -->
    <section class="gov-panel overflow-hidden">
      <div class="gov-toolbar">
        <div
          :aria-label="t('空间类型')"
          class="home-segment inline-flex rounded-[2px]"
          role="group"
        >
          <button
            v-for="option in typeOptions"
            :key="option.value"
            :aria-pressed="typeFilter === option.value"
            class="home-segment-btn"
            type="button"
            @click="typeFilter = option.value"
          >
            {{ option.label }}
          </button>
        </div>
        <div class="flex items-center gap-3 flex-wrap">
          <bk-input
            v-model="searchQuery"
            class="!w-[260px] max-w-full"
            :clearable="true"
            :placeholder="t('搜索空间名称')"
            type="search"
          />
          <span class="text-xs text-text-light font-mono tabular-nums">
            {{ t('共 {count} 条', { count: filteredSpaces.length }) }}
          </span>
          <span
            aria-hidden="true"
            class="h-4 w-px bg-border"
          />
          <div
            :aria-label="t('视图切换')"
            class="home-segment inline-flex rounded-[2px]"
            data-testid="space-view-toggle"
            role="group"
          >
            <button
              v-for="option in viewModeOptions"
              :key="option.value"
              v-bk-tooltips="{ content: option.label, placement: 'top' }"
              :aria-label="option.label"
              :aria-pressed="viewMode === option.value"
              class="home-segment-btn home-segment-icon-btn"
              :data-testid="`space-view-${option.value}`"
              type="button"
              @click="setViewMode(option.value)"
            >
              <component
                :is="option.icon"
                aria-hidden="true"
                :size="14"
              />
            </button>
          </div>
        </div>
      </div>

      <!-- 卡片视图 -->
      <div
        v-if="filteredSpaces.length && viewMode === 'card'"
        class="p-4"
      >
        <div class="grid grid-cols-[repeat(auto-fill,minmax(min(300px,100%),1fr))] gap-3">
          <SpaceCard
            v-for="space in filteredSpaces"
            :key="space.spaceId"
            :business-name="space.bkBizId ? businessNameMap.get(space.bkBizId) : undefined"
            :space="space"
            @create-env="goToCreateEnv(space.spaceId!)"
            @delete="openDeleteSpaceDialog(space)"
            @disable="handleDisableSpace(space)"
            @enable="handleEnableSpace(space)"
            @enter="goToSpace(space.spaceId!)"
          />
        </div>
      </div>

      <!-- 表格视图 -->
      <div
        v-else-if="filteredSpaces.length"
        class="overflow-x-auto"
      >
        <table class="w-full border-collapse text-left text-[12px]">
          <thead>
            <tr class="bg-table-header text-title border-b border-border">
              <th class="px-3.5 py-2.5 font-semibold whitespace-nowrap">{{ t('空间名称') }}</th>
              <th class="px-3.5 py-2.5 font-semibold whitespace-nowrap w-[96px]">{{ t('类型') }}</th>
              <th class="px-3.5 py-2.5 font-semibold whitespace-nowrap w-[190px]">{{ t('环境用量') }}</th>
              <th class="px-3.5 py-2.5 font-semibold whitespace-nowrap">{{ t('关联业务') }}</th>
              <th class="px-3.5 py-2.5 font-semibold whitespace-nowrap w-[170px]">{{ t('最近更新时间') }}</th>
              <th class="px-3.5 py-2.5 font-semibold whitespace-nowrap w-[210px]">{{ t('操作') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="space in filteredSpaces"
              :key="space.spaceId"
              :class="[
                'border-b border-line-soft transition-colors',
                space.status === 'disabled' ? 'bg-panel-sub opacity-75' : 'hover:bg-bg cursor-pointer',
              ]"
              @click="goToSpace(space.spaceId!)"
            >
              <td class="px-3.5 py-2.5">
                <div class="flex flex-col gap-0.5 min-w-0">
                  <div class="flex items-center gap-2 min-w-0">
                    <button
                      class="p-0 border-0 bg-transparent text-left text-[13px] font-semibold text-primary hover:underline cursor-pointer truncate max-w-[260px]"
                      :title="getSpaceTitle(space)"
                      type="button"
                      @click.stop="goToSpace(space.spaceId!)"
                    >
                      {{ getSpaceTitle(space) }}
                    </button>
                    <span
                      v-if="space.status === 'disabled'"
                      class="shrink-0 inline-flex rounded-[2px] bg-btn-secondary px-1.5 py-0.5 text-[11px] text-content"
                    >
                      {{ t('已禁用') }}
                    </span>
                  </div>
                  <span
                    v-if="showSpaceSubId(space)"
                    class="font-mono text-[11px] text-sub truncate max-w-[260px]"
                    :title="space.name"
                  >
                    {{ space.name }}
                  </span>
                </div>
              </td>

              <td class="px-3.5 py-2.5 whitespace-nowrap">
                <span
                  :class="[
                    'inline-flex items-center px-1.5 py-0.5 rounded-[2px] text-[11px]',
                    getSpaceType(space) === 'personal' ? 'bg-primary-tag text-primary' : 'bg-success-bg text-success',
                  ]"
                >
                  {{ getSpaceType(space) === 'personal' ? t('个人') : t('团队') }}
                </span>
              </td>

              <td class="px-3.5 py-2.5">
                <div
                  v-for="metric in [spaceMetrics(space)[0]]"
                  :key="metric.label"
                  v-bk-tooltips="{ content: getMetricTooltip(metric, t), disabled: !getMetricTooltip(metric, t) }"
                  class="flex flex-col gap-1 min-w-[120px] max-w-[160px]"
                >
                  <div class="flex items-baseline justify-between text-xs font-mono tabular-nums">
                    <span :class="getMetricValueClass(metric.tone)">{{ metric.count }}</span>
                    <span
                      v-if="metric.limit > 0"
                      class="text-[11px] text-text-light"
                    >
                      / {{ metric.limit }}
                    </span>
                  </div>
                  <div
                    v-if="metric.limit > 0"
                    class="h-[4px] bg-line-soft rounded-[1px] overflow-hidden"
                  >
                    <div
                      :class="['h-full transition-all', getMetricBarClass(metric.tone)]"
                      :style="{ width: `${Math.min(100, metric.percent)}%` }"
                    />
                  </div>
                </div>
              </td>

              <td class="px-3.5 py-2.5 max-w-[260px]">
                <span
                  v-if="(space.bkBizId ?? 0) > 0"
                  class="inline-flex items-center gap-1.5 max-w-full"
                  :title="formatBusinessTitle(space.bkBizId!)"
                >
                  <span
                    v-if="businessNameMap.get(space.bkBizId!)"
                    class="truncate text-title"
                  >
                    {{ businessNameMap.get(space.bkBizId!) }}
                  </span>
                  <span class="shrink-0 font-mono text-[11px] text-text-light">
                    {{ businessNameMap.get(space.bkBizId!) ? `(${space.bkBizId})` : space.bkBizId }}
                  </span>
                </span>
                <span
                  v-else
                  class="text-text-light"
                >
                  -
                </span>
              </td>

              <td class="px-3.5 py-2.5 whitespace-nowrap">
                <div class="flex flex-col gap-0.5">
                  <span class="font-mono tabular-nums text-text-light">
                    {{ formatSpaceUpdatedTime(space) }}
                  </span>
                  <span
                    v-if="space.updatedBy"
                    class="text-[11px] text-sub truncate max-w-[140px]"
                  >
                    {{ space.updatedBy }}
                  </span>
                </div>
              </td>

              <td
                class="px-3.5 py-2.5 whitespace-nowrap"
                @click.stop
              >
                <div class="flex items-center gap-2.5">
                  <bk-button
                    class="!text-[12px]"
                    text
                    theme="primary"
                    @click="goToSpace(space.spaceId!)"
                  >
                    {{ t('进入') }}
                  </bk-button>
                  <bk-button
                    class="!text-[12px]"
                    :disabled="space.status === 'disabled'"
                    text
                    theme="primary"
                    @click="goToCreateEnv(space.spaceId!)"
                  >
                    {{ t('创建环境') }}
                  </bk-button>
                  <bk-button
                    v-if="space.status === 'disabled'"
                    class="!text-[12px]"
                    text
                    theme="primary"
                    @click="handleEnableSpace(space)"
                  >
                    {{ t('启用') }}
                  </bk-button>
                  <bk-button
                    v-else
                    class="!text-[12px]"
                    text
                    theme="primary"
                    @click="handleDisableSpace(space)"
                  >
                    {{ t('禁用') }}
                  </bk-button>
                  <bk-button
                    class="!text-[12px]"
                    text
                    theme="danger"
                    @click="openDeleteSpaceDialog(space)"
                  >
                    {{ t('删除') }}
                  </bk-button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- 空状态 -->
      <div
        v-else-if="!loading"
        class="py-12 px-4 text-center text-content"
      >
        <p class="m-0 mb-2 text-xs text-text-light">
          {{ searchQuery || typeFilter !== 'all' ? t('没有找到匹配的空间') : t('还没有创建任何空间') }}
        </p>
        <bk-button
          v-if="searchQuery || typeFilter !== 'all'"
          text
          theme="primary"
          @click="
            searchQuery = '';
            typeFilter = 'all';
          "
        >
          {{ t('清空筛选') }}
        </bk-button>
      </div>
    </section>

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
  import { computed, onMounted, ref } from 'vue';

  import { Message } from 'bkui-vue';
  import { LayoutGrid, List } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import { EnableSpace, ListSpaces, SearchBkccBusinesses } from '@/api/spaceservice/api';
  import { routePaths } from '@/router/constants';
  import SpaceCard from '@/views/home/components/SpaceCard.vue';
  import {
    formatSpaceUpdatedTime,
    getMetricBarClass,
    getMetricTooltip,
    getMetricValueClass,
    getSpaceTitle,
    getSpaceType,
    showSpaceSubId,
  } from '@/views/home/spaceDisplay';
  import { type SpaceListViewMode, loadSpaceListViewMode, saveSpaceListViewMode } from '@/views/home/spaceListView';
  import { spaceMetrics } from '@/views/home/spaceUsage';
  import { getBusinessBizId, getBusinessName } from '@/views/space/components/createSpaceBusiness';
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
  const businessNameMap = ref<Map<number, string>>(new Map());
  const viewMode = ref<SpaceListViewMode>(loadSpaceListViewMode());

  const viewModeOptions = computed(() => [
    { value: 'table' as const, label: t('列表视图'), icon: List },
    { value: 'card' as const, label: t('卡片视图'), icon: LayoutGrid },
  ]);

  const setViewMode = (mode: SpaceListViewMode) => {
    if (viewMode.value === mode) return;
    viewMode.value = mode;
    saveSpaceListViewMode(mode);
  };

  const overviewMetrics = computed(() => {
    const total = listResponse.value?.total ?? spaces.value.length;
    const metrics = [{ label: t('总空间数'), value: total }];
    if (spaces.value.length === total) {
      metrics.push(
        {
          label: t('总环境数'),
          value: spaces.value.reduce((sum, space) => sum + (space.statistics?.environmentCount ?? 0), 0),
        },
        {
          label: t('总组件数'),
          value: spaces.value.reduce((sum, space) => sum + (space.statistics?.componentCount ?? 0), 0),
        },
      );
    }
    return metrics;
  });

  const typeOptions = computed(() => [
    { value: 'all', label: t('全部') },
    { value: 'team', label: t('团队空间') },
    { value: 'personal', label: t('个人空间') },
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
      const q = searchQuery.value.trim().toLowerCase();
      const matchesSearch =
        !q ||
        (space.name?.toLowerCase().includes(q) ?? false) ||
        (space.displayName?.toLowerCase().includes(q) ?? false) ||
        (space.description?.toLowerCase().includes(q) ?? false);
      const spaceType = getSpaceType(space);
      const matchesType = typeFilter.value === 'all' || spaceType === typeFilter.value;
      return matchesSearch && matchesType;
    });
  });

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

  const fetchBusinessNames = async () => {
    try {
      const response = await SearchBkccBusinesses({ keyword: '' });
      const next = new Map<number, string>();
      for (const item of response.businesses || []) {
        const bizId = getBusinessBizId(item);
        const bizName = getBusinessName(item);
        if (bizId !== undefined && bizName) {
          next.set(bizId, bizName);
        }
      }
      businessNameMap.value = next;
    } catch {
      // 业务名称查询失败时降级仅展示业务 ID
    }
  };

  const formatBusinessTitle = (bizId: number): string => {
    const name = businessNameMap.value.get(bizId);
    return name ? `${name} (${bizId})` : String(bizId);
  };

  onMounted(() => {
    fetchSpaces();
    fetchBusinessNames();
  });
</script>

<style scoped>
  .home-segment-btn {
    height: 30px;
    padding: 0 10px;
    border: 1px solid #dcdee5;
    background: #ffffff;
    color: #63656e;
    font-size: 12px;
    margin-left: -1px;
    cursor: pointer;
    white-space: nowrap;
    transition:
      border-color 0.12s,
      background-color 0.12s,
      color 0.12s;
  }
  .home-segment-btn:first-child {
    margin-left: 0;
    border-radius: 2px 0 0 2px;
  }
  .home-segment-btn:last-child {
    border-radius: 0 2px 2px 0;
  }
  .home-segment-btn:hover {
    color: #3a84ff;
  }
  .home-segment-icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    padding: 0;
  }
  .home-segment-btn[aria-pressed='true'] {
    position: relative;
    z-index: 1;
    border-color: #3a84ff;
    background: #f0f5ff;
    color: #3a84ff;
    font-weight: 500;
  }
</style>
