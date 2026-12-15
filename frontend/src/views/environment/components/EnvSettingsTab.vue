<template>
  <div class="flex flex-col h-full min-h-0">
    <div class="flex-1 overflow-y-auto min-h-0">
      <BcsContent :title="t('基本信息')">
        <div class="grid grid-cols-2 gap-4 max-w-250">
          <InfoItem
            data-testid="env-id"
            :label="t('环境 ID')"
          >
            <span
              v-if="env?.environmentId"
              class="group inline-flex items-center gap-1.5 cursor-pointer font-mono"
              @click="copyText(env.environmentId, t('已复制环境 ID'))"
            >
              <span>{{ env.environmentId }}</span>
              <i
                class="shrink-0 inline-flex items-center text-text-light opacity-0 transition-opacity duration-150 group-hover:opacity-100"
                :title="t('复制')"
              >
                <Copy :size="13" />
              </i>
            </span>
            <span v-else>-</span>
          </InfoItem>
          <InfoItem
            :label="t('环境名称')"
            :value="displayValue(env?.name)"
          />
          <InfoItem
            :label="t('显示名称')"
            :value="displayValue(env?.displayName)"
          />
          <InfoItem
            :label="t('创建者')"
            :value="displayValue(env?.createdBy)"
          />
          <InfoItem
            :label="t('创建时间')"
            :value="formatTime(env?.createdAt)"
          />
          <InfoItem
            data-testid="env-bcs-project-code"
            :label="t('容器项目')"
            :value="displayValue(env?.bcsProjectCode)"
          />
          <InfoItem
            :label="t('环境描述')"
            :value="displayValue(env?.description)"
          />
          <InfoItem
            v-if="env?.templateId"
            :label="t('模板 ID')"
            :value="displayValue(env?.templateId)"
          />
          <InfoItem
            v-if="env?.templateVersion"
            :label="t('模板版本')"
            :value="displayValue(env?.templateVersion)"
          />
          <InfoItem
            v-if="env?.sourceEnvId"
            :label="t('来源环境 ID')"
            :value="displayValue(env?.sourceEnvId)"
          />
        </div>
      </BcsContent>

      <BcsContent
        v-if="env?.numbering"
        class="mt-2"
        data-testid="env-numbering-section"
        :title="t('环境编号')"
      >
        <div class="grid grid-cols-2 gap-4 max-w-250">
          <InfoItem :label="t('分配状态')">
            <bk-tag :theme="env.numbering.status === 'BOUND' ? 'success' : 'warning'">
              {{ env.numbering.status === 'BOUND' ? t('已绑定') : t('待分配') }}
            </bk-tag>
          </InfoItem>
          <InfoItem
            :label="t('申请数量')"
            :value="String(env.numbering.requested_count ?? 0)"
          />
          <InfoItem
            data-testid="env-primary-number"
            :label="t('主编号 (GAME_ENV_ID)')"
            :value="env.numbering.status === 'BOUND' ? displayValue(env.numbering.number) : t('首次发布时分配')"
          />
          <InfoItem :label="t('完整编号列表')">
            <div
              v-if="env.numbering.numbers && env.numbering.numbers.length > 0"
              class="flex flex-wrap gap-1"
            >
              <bk-tag
                v-for="num in env.numbering.numbers"
                :key="num"
                theme="info"
              >
                {{ num }}
              </bk-tag>
            </div>
            <span
              v-else
              class="text-xs text-text-light"
              >-</span
            >
          </InfoItem>
        </div>
      </BcsContent>

      <BcsContent
        class="mt-2"
        data-testid="env-builtin-vars-section"
        :title="t('内置模板变量')"
      >
        <p class="text-xs text-text-light mb-3 mt-0">
          {{ t('可在组件配置、配置集和生命周期 Hook 模板中直接引用以下只读变量，点击变量表达式可快速复制。') }}
        </p>
        <div class="max-w-250 border border-border rounded-sm overflow-hidden">
          <table class="w-full text-xs border-collapse">
            <thead class="bg-table-header text-content">
              <tr>
                <th class="text-left px-3 py-2 font-medium w-[240px]">{{ t('变量引用') }}</th>
                <th class="text-left px-3 py-2 font-medium">{{ t('当前值') }}</th>
                <th class="text-left px-3 py-2 font-medium w-[88px]">{{ t('类型') }}</th>
                <th class="text-left px-3 py-2 font-medium">{{ t('说明') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="item in builtinVariables"
                :key="item.key"
                class="border-t border-border"
                :data-testid="`env-builtin-var-${item.key}`"
              >
                <td class="px-3 py-2 font-mono">
                  <span
                    class="group inline-flex items-center gap-1.5 cursor-pointer text-primary"
                    @click="copyText(item.expr, t('已复制变量引用'))"
                  >
                    <span>{{ item.expr }}</span>
                    <i
                      class="shrink-0 inline-flex items-center text-text-light opacity-0 transition-opacity duration-150 group-hover:opacity-100"
                      :title="t('复制')"
                    >
                      <Copy :size="13" />
                    </i>
                  </span>
                </td>
                <td class="px-3 py-2 break-all">
                  <bk-tag
                    v-if="item.pending"
                    theme="warning"
                  >
                    {{ t('首次发布时分配') }}
                  </bk-tag>
                  <span
                    v-else
                    :class="item.mono ? 'font-mono' : ''"
                    >{{ item.value }}</span
                  >
                </td>
                <td class="px-3 py-2">
                  <span class="inline-block px-1.5 py-0.5 rounded-sm bg-[#F0F1F5] text-content font-mono text-[11px]">
                    {{ item.type }}
                  </span>
                </td>
                <td class="px-3 py-2 text-text-light">{{ item.description }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </BcsContent>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Message } from 'bkui-vue';
  import { Copy } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import BcsContent from '@/components/common/BcsContent.vue';
  import InfoItem from '@/components/common/InfoItem.vue';
  import { formatTime } from '@/utils/time';

  import type { Environment } from '@/api/environmentservice/types';

  interface BuiltinEnvVarRow {
    description: string;
    expr: string;
    key: string;
    mono?: boolean;
    pending?: boolean;
    type: string;
    value: string;
  }

  const props = defineProps<{
    env: Environment | null;
  }>();

  const { t } = useI18n();

  const displayValue = (value: unknown): string => {
    if (value === undefined || value === null || value === '') {
      return '-';
    }
    return String(value);
  };

  const builtinVariables = computed<BuiltinEnvVarRow[]>(() => {
    const env = props.env;
    const rows: BuiltinEnvVarRow[] = [
      {
        key: 'id',
        expr: '{{ .__env.id }}',
        value: displayValue(env?.environmentId),
        type: 'string',
        mono: true,
        description: t('环境全局唯一 ID'),
      },
      {
        key: 'name',
        expr: '{{ .__env.name }}',
        value: displayValue(env?.name),
        type: 'string',
        mono: true,
        description: t('环境名称（空间内唯一）'),
      },
      {
        key: 'display_name',
        expr: '{{ .__env.display_name }}',
        value: displayValue(env?.displayName),
        type: 'string',
        description: t('环境显示名称'),
      },
      {
        key: 'created_by',
        expr: '{{ .__env.created_by }}',
        value: displayValue(env?.createdBy),
        type: 'string',
        description: t('环境创建人'),
      },
      {
        key: 'space_id',
        expr: '{{ .__env.space_id }}',
        value: displayValue(env?.spaceId),
        type: 'string',
        mono: true,
        description: t('所属空间 ID'),
      },
      {
        key: 'bcs_project_code',
        expr: '{{ .__env.bcs_project_code }}',
        value: displayValue(env?.bcsProjectCode),
        type: 'string',
        mono: true,
        description: t('关联容器项目标识'),
      },
    ];

    if (env?.numbering) {
      const isBound = env.numbering.status === 'BOUND';
      const numbersText =
        isBound && env.numbering.numbers && env.numbering.numbers.length > 0
          ? `[${env.numbering.numbers.join(', ')}]`
          : '-';
      rows.push(
        {
          key: 'number',
          expr: '{{ .__env.number }}',
          value: isBound ? displayValue(env.numbering.number) : '',
          type: 'int',
          mono: true,
          pending: !isBound,
          description: t('环境主编号（GAME_ENV_ID）'),
        },
        {
          key: 'numbers',
          expr: '{{ .__env.numbers }}',
          value: numbersText,
          type: 'int[]',
          mono: true,
          pending: !isBound,
          description: t('环境完整连续编号列表'),
        },
      );
    }

    return rows;
  });

  const copyToClipboard = async (text: string): Promise<boolean> => {
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch {
        // Clipboard API 不可用或无权限时走 fallback
      }
    }
    const textarea = document.createElement('textarea');
    textarea.value = text;
    textarea.style.cssText = 'position:fixed;left:-9999px;opacity:0';
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(textarea);
    return ok;
  };

  const copyText = async (text: string, successMessage: string) => {
    const ok = await copyToClipboard(text);
    Message({
      theme: ok ? 'success' : 'error',
      message: ok ? successMessage : t('复制失败，请手动复制'),
    });
  };
</script>
