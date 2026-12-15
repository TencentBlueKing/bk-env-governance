<template>
  <article
    :aria-label="`${title} ${t('进入')}`"
    :class="['space-card', { 'is-disabled': disabled }]"
    data-testid="space-card"
    role="link"
    tabindex="0"
    @click="handleCardClick"
    @keydown.enter.self.prevent="emit('enter')"
  >
    <div class="flex-1 flex flex-col gap-3 px-4 pt-3.5 pb-3 min-w-0">
      <!-- 名称 / 标识 / 更多操作 -->
      <div class="flex items-start gap-2 min-w-0">
        <div class="flex-1 min-w-0 flex flex-col gap-0.5">
          <div class="flex items-center gap-2 min-w-0">
            <span
              class="space-card-title truncate text-[14px] font-semibold leading-[22px] text-title"
              data-testid="space-card-title"
              :title="title"
            >
              {{ title }}
            </span>
            <span
              :class="[
                'shrink-0 inline-flex items-center px-1.5 py-0.5 rounded-[2px] text-[11px] leading-[16px]',
                spaceType === 'personal' ? 'bg-primary-tag text-primary' : 'bg-success-bg text-success',
              ]"
            >
              {{ spaceType === 'personal' ? t('个人') : t('团队') }}
            </span>
            <span
              v-if="disabled"
              class="shrink-0 inline-flex rounded-[2px] bg-btn-secondary px-1.5 py-0.5 text-[11px] leading-[16px] text-content"
            >
              {{ t('已禁用') }}
            </span>
          </div>
          <span
            v-if="showSpaceSubId(space)"
            class="truncate font-mono text-[11px] leading-[16px] text-sub"
            data-testid="space-card-sub-id"
            :title="space.name"
          >
            {{ space.name }}
          </span>
        </div>

        <div
          class="shrink-0 -mr-1.5"
          data-space-card-action
        >
          <bk-popover
            :arrow="false"
            ext-cls="!px-0 !py-1"
            :is-show="menuVisible"
            placement="bottom-end"
            theme="light"
            trigger="click"
            @after-hidden="menuVisible = false"
            @after-show="menuVisible = true"
          >
            <button
              :aria-label="t('更多操作')"
              class="space-card-more"
              data-testid="space-card-more"
              type="button"
            >
              <Ellipsis
                aria-hidden="true"
                :size="16"
              />
            </button>
            <template #content>
              <ul
                class="space-card-menu"
                role="menu"
              >
                <li
                  v-if="disabled"
                  class="space-card-menu-item"
                  data-testid="space-card-enable"
                  role="menuitem"
                  @click="runMenuAction('enable')"
                >
                  {{ t('启用') }}
                </li>
                <li
                  v-else
                  class="space-card-menu-item"
                  data-testid="space-card-disable"
                  role="menuitem"
                  @click="runMenuAction('disable')"
                >
                  {{ t('禁用') }}
                </li>
                <li
                  class="space-card-menu-item is-danger"
                  data-testid="space-card-delete"
                  role="menuitem"
                  @click="runMenuAction('delete')"
                >
                  {{ t('删除') }}
                </li>
              </ul>
            </template>
          </bk-popover>
        </div>
      </div>

      <!-- 关联业务与用量整体贴底，保证同一行卡片中二者横向对齐（不受空间标识行有无影响） -->
      <div class="mt-auto flex flex-col gap-3 min-w-0">
        <!-- 关联业务 -->
        <div class="flex items-center gap-2 min-w-0 text-[12px] leading-[18px]">
          <span class="shrink-0 text-text-light">{{ t('关联业务') }}</span>
          <span
            v-if="bizId > 0"
            class="flex items-center gap-1 min-w-0"
            data-testid="space-card-business"
            :title="businessName ? `${businessName} (${bizId})` : String(bizId)"
          >
            <span
              v-if="businessName"
              class="truncate text-title"
            >
              {{ businessName }}
            </span>
            <span class="shrink-0 font-mono text-[11px] text-text-light">({{ bizId }})</span>
          </span>
          <span
            v-else
            class="text-text-light"
          >
            -
          </span>
        </div>

        <!-- 环境与组件用量 -->
        <div class="grid grid-cols-2 gap-4">
          <div
            v-for="metric in metrics"
            :key="metric.label"
            v-bk-tooltips="{ content: getMetricTooltip(metric, t), disabled: !getMetricTooltip(metric, t) }"
            class="flex flex-col gap-1.5 min-w-0"
            :data-testid="`space-card-metric-${metric.label === '环境' ? 'env' : 'component'}`"
          >
            <div class="flex items-baseline justify-between gap-2 text-[12px] leading-[18px]">
              <span class="truncate text-text-light">
                {{ metric.label === '环境' ? t('环境用量') : t('组件用量') }}
              </span>
              <span class="shrink-0 font-mono tabular-nums">
                <span :class="getMetricValueClass(metric.tone)">{{ metric.count }}</span>
                <span
                  v-if="metric.limit > 0"
                  class="text-[11px] text-text-light"
                >
                  / {{ metric.limit }}
                </span>
              </span>
            </div>
            <!-- 未配置配额时保留进度条占位，保证同一行卡片底部对齐 -->
            <div
              :class="['h-[4px] rounded-[1px] overflow-hidden', metric.limit > 0 ? 'bg-line-soft' : 'bg-transparent']"
            >
              <div
                v-if="metric.limit > 0"
                :class="['h-full transition-all', getMetricBarClass(metric.tone)]"
                :style="{ width: `${Math.min(100, metric.percent)}%` }"
              />
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 底栏：更新信息 / 快捷操作 -->
    <div class="flex items-center justify-between gap-3 h-[36px] px-4 border-t border-line-soft min-w-0">
      <span class="flex items-center gap-1.5 min-w-0 text-[11px] text-text-light">
        <span class="shrink-0 font-mono tabular-nums">{{ formatSpaceUpdatedTime(space) }}</span>
        <template v-if="space.updatedBy">
          <span
            aria-hidden="true"
            class="shrink-0"
          >
            ·
          </span>
          <span
            class="truncate"
            :title="space.updatedBy"
          >
            {{ space.updatedBy }}
          </span>
        </template>
      </span>
      <div
        class="shrink-0"
        data-space-card-action
      >
        <bk-button
          class="!text-[12px]"
          data-testid="space-card-create-env"
          :disabled="disabled"
          text
          theme="primary"
          @click="emit('createEnv')"
        >
          {{ t('创建环境') }}
        </bk-button>
      </div>
    </div>
  </article>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { Ellipsis } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import {
    formatSpaceUpdatedTime,
    getMetricBarClass,
    getMetricTooltip,
    getMetricValueClass,
    getSpaceTitle,
    getSpaceType,
    showSpaceSubId,
  } from '@/views/home/spaceDisplay';
  import { spaceMetrics } from '@/views/home/spaceUsage';

  import type { Space } from '@/api/spaceservice/types';

  type MenuAction = 'delete' | 'disable' | 'enable';

  const props = defineProps<{
    businessName?: string;
    space: Space;
  }>();

  const emit = defineEmits<{
    createEnv: [];
    delete: [];
    disable: [];
    enable: [];
    enter: [];
  }>();

  const { t } = useI18n();
  const menuVisible = ref(false);

  const title = computed(() => getSpaceTitle(props.space));
  const spaceType = computed(() => getSpaceType(props.space));
  const disabled = computed(() => props.space.status === 'disabled');
  const bizId = computed(() => props.space.bkBizId ?? 0);
  const metrics = computed(() => spaceMetrics(props.space));

  /** 整卡点击进入空间；卡片内的独立操作区（更多菜单、创建环境）不触发进入 */
  const handleCardClick = (event: MouseEvent) => {
    const target = event.target as HTMLElement | null;
    if (target?.closest('[data-space-card-action]')) return;
    emit('enter');
  };

  const runMenuAction = (action: MenuAction) => {
    menuVisible.value = false;
    if (action === 'enable') emit('enable');
    else if (action === 'disable') emit('disable');
    else emit('delete');
  };
</script>

<style scoped>
  .space-card {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 152px;
    background: #ffffff;
    border: 1px solid #dcdee5;
    border-radius: 2px;
    cursor: pointer;
    transition: border-color 0.12s;
  }
  .space-card:hover {
    border-color: #3a84ff;
  }
  .space-card:focus-visible {
    outline: 2px solid #3a84ff;
    outline-offset: 2px;
  }
  .space-card.is-disabled {
    background: #fafbfd;
    opacity: 0.75;
    cursor: default;
  }
  .space-card.is-disabled:hover {
    border-color: #dcdee5;
  }
  .space-card.is-disabled .space-card-title {
    color: #63656e;
  }

  .space-card-more {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 2px;
    background: transparent;
    color: #979ba5;
    cursor: pointer;
    transition:
      background-color 0.12s,
      color 0.12s;
  }
  .space-card-more:hover,
  .space-card-more:focus-visible {
    background: #f0f1f5;
    color: #313238;
    outline: none;
  }

  .space-card-menu {
    min-width: 96px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .space-card-menu-item {
    padding: 6px 12px;
    font-size: 12px;
    line-height: 20px;
    color: #63656e;
    white-space: nowrap;
    cursor: pointer;
    transition:
      background-color 0.12s,
      color 0.12s;
  }
  .space-card-menu-item:hover {
    background: #f5f7fa;
    color: #3a84ff;
  }
  .space-card-menu-item.is-danger {
    color: #ea3636;
  }
  .space-card-menu-item.is-danger:hover {
    background: #feeeee;
    color: #ea3636;
  }
</style>
