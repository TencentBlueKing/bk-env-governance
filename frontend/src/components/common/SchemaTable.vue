<template>
  <h4
    v-if="title"
    class="text-sm font-semibold text-title mb-3"
  >
    {{ title }}
  </h4>
  <Table
    bordered
    :data="fields"
    hover
    resizable
    row-key="key"
    size="small"
  >
    <TableColumn
      col-key="title"
      ellipsis
      :title="t('字段名')"
      width="120"
    />
    <TableColumn
      col-key="type"
      :title="t('类型')"
      width="80"
    >
      <template #default="{ row }">
        <span class="text-xs text-text-light">{{ typeLabel(row.type) }}</span>
      </template>
    </TableColumn>
    <TableColumn
      v-if="hasOutputValues"
      col-key="value"
      ellipsis
      :title="t('值')"
      width="180"
    >
      <template #default="{ row }">
        <span class="break-all">{{ formatValue(row.key) }}</span>
      </template>
    </TableColumn>
    <TableColumn
      v-if="componentRef"
      col-key="ref"
      ellipsis
      :title="t('变量引用')"
      width="200"
    >
      <template #default="{ row }">
        <span
          class="group inline-flex items-center gap-1.5 cursor-pointer max-w-full"
          @click="copyRef(row.key)"
        >
          <span>{{ refExpr(row.key) }}</span>
          <i
            class="shrink-0 inline-flex items-center text-text-light opacity-0 transition-opacity duration-150 group-hover:opacity-100"
            :title="t('复制')"
          >
            <Copy :size="14" />
          </i>
        </span>
      </template>
    </TableColumn>
    <TableColumn
      col-key="description"
      ellipsis
      :title="t('说明')"
      width="180"
    >
      <template #default="{ row }">
        <div>
          <span class="block whitespace-normal">{{ row.description || '-' }}</span>
          <span
            v-if="row.enumValues"
            class="block text-xs text-text-light mt-1"
          >
            {{ t('可选值') }}: {{ row.enumValues.join(', ') }}
          </span>
          <span
            v-if="row.sensitive"
            class="inline-block text-[10px] bg-[#fff3e1] text-warning px-1 py-px rounded-sm ml-2"
            >{{ t('敏感字段') }}</span
          >
        </div>
      </template>
    </TableColumn>
  </Table>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { Message } from 'bkui-vue';
  import { Copy } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  interface Props {
    componentRef?: string;
    outputValues?: Record<string, unknown>;
    schema?: Record<string, unknown>;
    title?: string;
  }

  const props = withDefaults(defineProps<Props>(), {
    componentRef: '',
    outputValues: undefined,
    schema: () => ({}),
    title: '',
  });

  const hasOutputValues = computed(() => !!props.outputValues);

  const { t } = useI18n();

  const fields = computed(() => {
    const s = props.schema;
    if (!s || !s.properties) return [];
    const properties = s.properties as Record<string, Record<string, unknown>>;
    const required: string[] = (s.required as string[]) || [];
    return Object.entries(properties).map(([key, prop]) => ({
      key,
      title: (prop.title as string) || key,
      type: (prop.type as string) || 'string',
      required: required.includes(key),
      defaultValue: prop.default,
      description: (prop.description as string) || '',
      enumValues: (prop.enum as string[]) || null,
      sensitive: (prop.sensitive as boolean) || false,
    }));
  });

  const typeLabel = (type: string) => {
    const map: Record<string, string> = {
      string: t('文本'),
      integer: t('整数'),
      number: t('数值'),
      boolean: t('布尔'),
      object: t('对象'),
      array: t('数组'),
    };
    return map[type] || type;
  };

  const formatValue = (fieldKey: string): string => {
    const val = props.outputValues?.[fieldKey];
    if (val === undefined || val === null || val === '') return '-';
    if (typeof val === 'object') return JSON.stringify(val);
    return String(val);
  };

  const refExpr = (fieldKey: string) => {
    return `{{ .${props.componentRef}.${fieldKey} }}`;
  };

  const copyToClipboard = async (text: string) => {
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch {
        // Clipboard API 失败（非 HTTPS 或权限不足），走 fallback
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

  const copyRef = async (fieldKey: string) => {
    const text = refExpr(fieldKey);
    const ok = await copyToClipboard(text);
    Message({
      theme: ok ? 'success' : 'error',
      message: ok ? t('已复制变量引用') : t('复制失败，请手动复制'),
    });
  };
</script>
