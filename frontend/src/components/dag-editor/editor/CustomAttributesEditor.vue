<template>
  <div class="custom-attributes-editor">
    <div class="custom-attributes-title text-[14px] font-normal leading-5 text-[#63656e] mb-2">
      <span
        v-bk-tooltips="{ content: tipsContent }"
        :aria-label="tipsContent"
        class="custom-attr-tips"
      >
        {{ t('自定义属性') }}
      </span>
    </div>
    <div
      v-if="error"
      class="mb-2 text-sm text-[#ea3636]"
    >
      {{ error }}
    </div>

    <!-- 编辑态：始终渲染，即使 0 条 -->
    <template v-if="!readonly">
      <div
        v-for="(row, index) in rows"
        :key="index"
        class="attr-row flex gap-2 mb-2 items-center"
      >
        <bk-input
          class="w-[38%] shrink-0"
          :model-value="row.name"
          :placeholder="t('属性名')"
          @update:model-value="updateRow(index, 'name', $event)"
        />
        <bk-input
          class="flex-1 min-w-0"
          :model-value="row.value"
          :placeholder="t('属性值')"
          @update:model-value="updateRow(index, 'value', $event)"
        />
        <span
          class="attr-delete-btn"
          role="button"
          tabindex="0"
          :title="t('删除')"
          @click="removeRow(index)"
          @keydown.enter.prevent="removeRow(index)"
          @keydown.space.prevent="removeRow(index)"
        >
          <i class="bk-form-icon icon-close3-shape" />
        </span>
      </div>

      <div
        v-if="!hideAdd || isAtLimit"
        class="flex items-center gap-2"
      >
        <span
          v-if="!hideAdd"
          :aria-disabled="isAtLimit"
          class="attr-add-btn"
          :class="{ 'is-disabled': isAtLimit }"
          role="button"
          :tabindex="isAtLimit ? -1 : 0"
          @click="addRow"
          @keydown.enter.prevent="addRow"
          @keydown.space.prevent="addRow"
        >
          <i class="bk-form-icon icon-plus-circle-shape attr-add-icon" />
          {{ t('添加') }}
        </span>
        <span
          v-if="isAtLimit"
          class="attr-limit-tip text-sm text-text-light"
        >
          {{ t('自定义属性最多 {max} 条', { max: MAX_ATTRIBUTE_COUNT }) }}
        </span>
      </div>
    </template>

    <!-- 只读态：键值 chip，按属性名字典序；0 条不渲染数据行 -->
    <div
      v-else
      class="custom-attributes-list flex flex-wrap gap-2"
    >
      <span
        v-for="row in sortedRows"
        :key="row.name"
        class="attr-chip"
        :title="`${row.name}：${row.value || '-'}`"
      >
        <span
          class="attr-chip-name"
          :data-name="row.name"
        >
          {{ row.name }}
        </span>
        <span
          class="attr-chip-value"
          :data-value="row.value"
        >
          {{ row.value || '-' }}
        </span>
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { MAX_ATTRIBUTE_COUNT } from './customAttributesValidator';

  import type { AttributeRow } from './customAttributesValidator';

  import '@blueking/bkui-form/dist/style.css';

  const CUSTOM_ATTR_TIPS = '用于给当前资源做标注，不会作为创建资源的参数。如备注信息等';

  const props = withDefaults(
    defineProps<{
      error?: string;
      hideAdd?: boolean;
      readonly?: boolean;
      rows: AttributeRow[];
    }>(),
    {
      error: '',
      hideAdd: false,
      readonly: false,
    },
  );

  const emit = defineEmits<{
    'update:rows': [rows: AttributeRow[]];
  }>();

  const { t } = useI18n();
  const tipsContent = computed(() => t(CUSTOM_ATTR_TIPS));

  /**
   * 受控组件：props.rows 是唯一数据源，编辑一律向上 emit 新数组。
   * 不保留本地副本——副本 + watch 回写会在每次按键替换行对象，中文输入法组合期可能丢字。
   */
  const updateRow = (index: number, field: keyof AttributeRow, value: string) => {
    emit(
      'update:rows',
      props.rows.map((row, i) => (i === index ? { ...row, [field]: value } : row)),
    );
  };

  const isAtLimit = computed(() => props.rows.length >= MAX_ATTRIBUTE_COUNT);

  /** 只读态下按属性名 Unicode 字典序排列 */
  const sortedRows = computed(() =>
    [...props.rows].sort((a, b) => {
      if (a.name < b.name) return -1;
      if (a.name > b.name) return 1;
      return 0;
    }),
  );

  const addRow = () => {
    if (isAtLimit.value) return;
    emit('update:rows', [...props.rows, { name: '', value: '' }]);
  };

  const removeRow = (index: number) => {
    emit(
      'update:rows',
      props.rows.filter((_, i) => i !== index),
    );
  };
</script>

<style scoped>
  /* 与 bkui-form 字段 description 一致：标题虚线下划线，hover 出 tooltip */
  .custom-attr-tips {
    cursor: pointer;
    border-bottom: 1px dashed #979ba5;
  }

  /* 与 bkui-form 数组项「添加 / 删除」视觉对齐：文字链 + 小垃圾桶，不用实心按钮 */
  .attr-add-btn {
    color: #3a84ff;
    cursor: pointer;
    align-items: center;
    font-size: 14px;
    line-height: 1;
    display: flex;
    user-select: none;
  }

  .attr-add-icon {
    margin-right: 5px;
  }

  .attr-add-btn.is-disabled {
    cursor: not-allowed;
    color: #dcdee5;
  }

  /* 与 32px 输入框等高的正方形点击区，避免纯图标热区过小 */
  .attr-delete-btn {
    cursor: pointer;
    color: #979ba5;
    border-radius: 2px;
    justify-content: center;
    align-items: center;
    width: 32px;
    height: 32px;
    font-size: 14px;
    transition:
      color 0.15s,
      background-color 0.15s;
    display: inline-flex;
    flex-shrink: 0;
  }

  .attr-delete-btn:hover {
    color: #3a84ff;
    background-color: #f0f1f5;
  }

  /* 只读态：自定义属性语义上是资源标记而非参数，用键值 chip 而非表格，避免与「输出参数」抢视觉重量 */
  .attr-chip {
    border: 1px solid #dcdee5;
    border-radius: 2px;
    max-width: 100%;
    font-size: 12px;
    line-height: 20px;
    display: inline-flex;
    overflow: hidden;
  }

  .attr-chip-name {
    background: #f0f1f5;
    max-width: 160px;
    padding: 0 8px;
    color: #63656e;
    white-space: nowrap;
    text-overflow: ellipsis;
    flex-shrink: 0;
    overflow: hidden;
  }

  .attr-chip-value {
    border-left: 1px solid #dcdee5;
    max-width: 260px;
    padding: 0 8px;
    color: #313238;
    white-space: nowrap;
    text-overflow: ellipsis;
    overflow: hidden;
  }
</style>
