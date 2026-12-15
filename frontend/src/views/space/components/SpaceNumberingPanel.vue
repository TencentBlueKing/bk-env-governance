<template>
  <BcsContent
    :show-edit-icon="canManage"
    :title="t('环境编号分配')"
    @edit="openConfigDialog"
  >
    <div v-bkloading="{ loading }">
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3 mb-4">
        <InfoItem :label="t('编号分配开关')">
          <bk-tag :theme="config?.enabled ? 'success' : undefined">
            {{ config?.enabled ? t('已开启') : t('已关闭') }}
          </bk-tag>
          <span class="ml-2 text-xs text-text-light">
            {{ t('关闭后仅阻止新环境领号，不影响存量已绑定环境') }}
          </span>
        </InfoItem>
        <InfoItem :label="t('单环境最大号数')">
          <span class="text-xs font-mono tabular-nums text-title">{{ config?.max_count ?? 32 }} {{ t('个') }}</span>
        </InfoItem>
        <InfoItem :label="t('回收冷却时间')">
          <span class="text-xs font-mono tabular-nums text-title">{{ formatCooldown(config?.cooldown_seconds) }}</span>
        </InfoItem>
        <InfoItem :label="t('外部系统范围')">
          <span class="text-xs text-title">{{ config?.external_scope || '-' }}</span>
        </InfoItem>
        <InfoItem
          class="md:col-span-2"
          :label="t('号段容量汇总')"
        >
          <span class="text-xs font-mono tabular-nums text-title">
            {{ t('可用') }} {{ summary?.remaining_count ?? 0 }} / {{ t('总量') }} {{ summary?.total_count ?? 0 }} （{{
              t('已分配')
            }}
            {{ summary?.allocated_count ?? 0 }}，{{ t('冷却中') }} {{ summary?.cooling_count ?? 0 }}，{{
              t('最大连续可用')
            }}
            {{ summary?.max_contiguous_available ?? 0 }}）
          </span>
        </InfoItem>
      </div>

      <div class="flex items-center justify-between mb-2">
        <span class="text-xs font-semibold text-title">{{ t('已登记号段列表') }}</span>
        <bk-button
          v-if="canManage"
          data-testid="add-number-range-btn"
          size="small"
          theme="primary"
          @click="openRangeDialog"
        >
          {{ t('追加新号段') }}
        </bk-button>
      </div>

      <div class="border border-border rounded-[2px] overflow-x-auto">
        <table class="w-full text-xs border-collapse">
          <thead class="bg-table-header text-title border-b border-border">
            <tr>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('号段 ID') }}</th>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('起止范围') }}</th>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('最大连续可用') }}</th>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('冷却中') }}</th>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('状态') }}</th>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('可用 / 总量') }}</th>
              <th class="text-left px-3 py-2 font-semibold whitespace-nowrap">{{ t('核对记录') }}</th>
              <th
                v-if="canManage"
                class="text-left px-3 py-2 font-semibold whitespace-nowrap"
              >
                {{ t('操作') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="ranges.length === 0">
              <td
                class="text-center py-6 text-text-light"
                :colspan="canManage ? 8 : 7"
              >
                {{ t('暂未登记专用号段') }}
              </td>
            </tr>
            <tr
              v-for="item in ranges"
              :key="item.range_id"
              class="border-t border-line-soft hover:bg-bg"
            >
              <td class="px-3 py-2 font-mono">{{ item.range_id }}</td>
              <td class="px-3 py-2 font-mono tabular-nums">{{ item.start_number }} ~ {{ item.end_number }}</td>
              <td class="px-3 py-2 font-mono tabular-nums">{{ item.max_contiguous_available ?? 0 }}</td>
              <td class="px-3 py-2 font-mono tabular-nums">{{ item.cooling_count ?? 0 }}</td>
              <td class="px-3 py-2">
                <bk-tag :theme="item.enabled ? 'success' : 'warning'">
                  {{ item.enabled ? t('启用中') : t('已暂停') }}
                </bk-tag>
              </td>
              <td class="px-3 py-2 font-mono tabular-nums">
                {{ item.remaining_count ?? 0 }} / {{ item.total_count ?? 0 }}
              </td>
              <td class="px-3 py-2 text-text-light">{{ item.verification_note || '-' }}</td>
              <td
                v-if="canManage"
                class="px-3 py-2"
              >
                <bk-button
                  :loading="togglingRangeId === item.range_id"
                  size="small"
                  text
                  theme="primary"
                  @click="toggleRange(item)"
                >
                  {{ item.enabled ? t('暂停') : t('恢复') }}
                </bk-button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 更新空间编号配置弹窗（平台管理员） -->
    <bk-dialog
      v-model:is-show="showConfigDialog"
      :loading="configSubmitting"
      :title="t('配置空间环境编号')"
      @confirm="submitConfig"
    >
      <div class="flex flex-col gap-4">
        <div class="flex items-center justify-between">
          <span class="text-sm text-content">{{ t('启用环境编号分配') }}</span>
          <bk-switcher
            v-model="configForm.enabled"
            theme="primary"
          />
        </div>
        <div>
          <label class="block text-sm mb-1 text-content">{{ t('单环境最大申请数量（1 ~ 32）') }}</label>
          <bk-input
            v-model="configForm.maxCount"
            :max="32"
            :min="1"
            type="number"
          />
        </div>
        <div>
          <label class="block text-sm mb-1 text-content">{{ t('回收冷却时间（秒，0 表示立即可复用）') }}</label>
          <bk-input
            v-model="configForm.cooldownSeconds"
            :max="604800"
            :min="0"
            type="number"
          />
        </div>
        <div>
          <label class="block text-sm mb-1 text-content">{{ t('外部系统范围说明') }}</label>
          <bk-input
            v-model="configForm.externalScope"
            :placeholder="t('如 Tcaplus 测试 App A、北极星 sgame-test 命名空间')"
            :rows="3"
            type="textarea"
          />
        </div>
      </div>
    </bk-dialog>

    <!-- 追加专用号段弹窗（平台管理员） -->
    <bk-dialog
      v-model:is-show="showRangeDialog"
      :loading="rangeSubmitting"
      :title="t('追加专用环境号段')"
      @confirm="submitRange"
    >
      <div class="flex flex-col gap-4">
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-sm mb-1 text-content">{{ t('起始编号（>= 1）') }}</label>
            <bk-input
              v-model="rangeForm.startNumber"
              :max="2147483647"
              :min="1"
              type="number"
            />
          </div>
          <div>
            <label class="block text-sm mb-1 text-content">{{ t('结束编号（<= 2147483647）') }}</label>
            <bk-input
              v-model="rangeForm.endNumber"
              :max="2147483647"
              :min="1"
              type="number"
            />
          </div>
        </div>
        <div>
          <label class="block text-sm mb-1 text-content">{{ t('核对记录') }}</label>
          <bk-input
            v-model="rangeForm.verificationNote"
            :placeholder="t('记录 Avatar 排除验证与外部组件命名空间核对结果')"
            :rows="3"
            type="textarea"
          />
        </div>
      </div>
    </bk-dialog>
  </BcsContent>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import {
    CreateSpaceNumberRange,
    GetSpaceNumbering,
    UpdateSpaceNumbering,
    UpdateSpaceNumberRange,
  } from '@/api/spaceservice/api';
  import BcsContent from '@/components/common/BcsContent.vue';
  import InfoItem from '@/components/common/InfoItem.vue';

  import type { SpaceNumberingConfig, SpaceNumberingSummary, SpaceNumberRange } from '@/api/spaceservice/types';

  const props = defineProps<{
    spaceId: string;
  }>();

  const { t } = useI18n();

  const loading = ref(false);
  const config = ref<null | SpaceNumberingConfig>(null);
  const ranges = ref<SpaceNumberRange[]>([]);
  const summary = ref<null | SpaceNumberingSummary>(null);
  const togglingRangeId = ref('');

  const canManage = computed(() => Boolean(config.value?.can_manage));

  const showConfigDialog = ref(false);
  const configSubmitting = ref(false);
  const configForm = reactive({
    enabled: false,
    maxCount: 32,
    cooldownSeconds: 600,
    externalScope: '',
  });

  const formatCooldown = (seconds?: number) => {
    const val = seconds ?? 600;
    if (val === 0) {
      return t('无冷却（立即可复用）');
    }
    return `${val} ${t('秒')}`;
  };

  const showRangeDialog = ref(false);
  const rangeSubmitting = ref(false);
  const rangeForm = reactive({
    startNumber: 10000,
    endNumber: 10499,
    verificationNote: '',
  });

  const fetchNumbering = async () => {
    if (!props.spaceId) return;
    loading.value = true;
    try {
      const res = await GetSpaceNumbering({ spaceId: props.spaceId });
      config.value = res.config || null;
      ranges.value = res.ranges || [];
      summary.value = res.summary || null;
    } catch (e: unknown) {
      console.error('获取空间环境编号配置失败:', e);
    } finally {
      loading.value = false;
    }
  };

  const openConfigDialog = () => {
    configForm.enabled = Boolean(config.value?.enabled);
    configForm.maxCount = config.value?.max_count || 32;
    configForm.cooldownSeconds = config.value?.cooldown_seconds ?? 600;
    configForm.externalScope = config.value?.external_scope || '';
    showConfigDialog.value = true;
  };

  const submitConfig = async () => {
    const maxCount = Number(configForm.maxCount);
    if (!Number.isInteger(maxCount) || maxCount < 1 || maxCount > 32) {
      Message({ theme: 'warning', message: t('单环境最大申请数量必须为 1 ~ 32 的整数') });
      return;
    }
    const cooldownSeconds = Number(configForm.cooldownSeconds);
    if (!Number.isInteger(cooldownSeconds) || cooldownSeconds < 0 || cooldownSeconds > 604800) {
      Message({ theme: 'warning', message: t('回收冷却时间必须为 0 ~ 604800 的整数秒') });
      return;
    }
    configSubmitting.value = true;
    try {
      await UpdateSpaceNumbering({
        spaceId: props.spaceId,
        enabled: configForm.enabled,
        max_count: maxCount,
        cooldown_seconds: cooldownSeconds,
        external_scope: configForm.externalScope.trim(),
      });
      Message({ theme: 'success', message: t('空间环境编号配置已更新') });
      showConfigDialog.value = false;
      await fetchNumbering();
    } catch (e: unknown) {
      console.error('更新空间环境编号配置失败:', e);
    } finally {
      configSubmitting.value = false;
    }
  };

  const openRangeDialog = () => {
    rangeForm.startNumber = 10000;
    rangeForm.endNumber = 10499;
    rangeForm.verificationNote = '';
    showRangeDialog.value = true;
  };

  const submitRange = async () => {
    const startNumber = Number(rangeForm.startNumber);
    const endNumber = Number(rangeForm.endNumber);
    if (
      !Number.isInteger(startNumber) ||
      !Number.isInteger(endNumber) ||
      startNumber < 1 ||
      endNumber < startNumber ||
      endNumber > 2147483647
    ) {
      Message({ theme: 'warning', message: t('起止编号必须为合法正整数，且起始编号不大于结束编号') });
      return;
    }
    rangeSubmitting.value = true;
    try {
      await CreateSpaceNumberRange({
        spaceId: props.spaceId,
        start_number: startNumber,
        end_number: endNumber,
        verification_note: rangeForm.verificationNote.trim(),
      });
      Message({ theme: 'success', message: t('专用号段已追加') });
      showRangeDialog.value = false;
      await fetchNumbering();
    } catch (e: unknown) {
      console.error('追加号段失败:', e);
    } finally {
      rangeSubmitting.value = false;
    }
  };

  const toggleRange = async (item: SpaceNumberRange) => {
    if (!item.range_id) return;
    togglingRangeId.value = item.range_id;
    try {
      await UpdateSpaceNumberRange({
        spaceId: props.spaceId,
        rangeId: item.range_id,
        enabled: !item.enabled,
      });
      Message({
        theme: 'success',
        message: item.enabled ? t('号段已暂停') : t('号段已恢复启用'),
      });
      await fetchNumbering();
    } catch (e: unknown) {
      console.error('切换号段状态失败:', e);
    } finally {
      togglingRangeId.value = '';
    }
  };

  watch(
    () => props.spaceId,
    () => {
      fetchNumbering();
    },
    { immediate: true },
  );
</script>
