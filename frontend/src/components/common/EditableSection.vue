<template>
  <div :class="['editable-section inline-flex items-center gap-2', { 'flex-1': editable }]">
    <!-- 内容区：展示态 / 编辑态 -->
    <div
      v-if="!editing"
      :class="['min-w-0', { 'flex-1': !editable }]"
    >
      <slot name="display" />
    </div>
    <slot
      v-else
      name="edit"
    />

    <!-- 操作按钮 -->
    <div
      v-if="editable"
      class="shrink-0 flex items-center gap-2"
    >
      <template v-if="!editing">
        <slot name="actions">
          <bk-button
            text
            @click="handleEdit"
          >
            <slot name="edit-text"> <EditLine class="hover:text-[#3a84ff]" /></slot>
          </bk-button>
        </slot>
      </template>
      <template v-else>
        <bk-button
          :loading="saving"
          text
          theme="primary"
          @click="handleSave"
        >
          {{ $t('保存') }}
        </bk-button>
        <bk-button
          v-if="!saving"
          text
          theme="primary"
          @click="handleCancel"
        >
          {{ $t('取消') }}
        </bk-button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ref } from 'vue';

  import { EditLine } from 'bkui-vue/lib/icon';

  withDefaults(
    defineProps<{
      /** 是否显示编辑按钮 */
      editable?: boolean;
      /** 保存中状态 */
      saving?: boolean;
    }>(),
    {
      editable: true,
      saving: false,
    },
  );

  const emit = defineEmits<{
    /** 取消编辑 */
    cancel: [];
    /** 点击编辑按钮 */
    edit: [];
    /** 保存 */
    save: [];
  }>();

  const editing = ref(false);

  /** 点击编辑按钮 */
  const handleEdit = () => {
    editing.value = true;
    emit('edit');
  };

  /** 点击保存 */
  const handleSave = () => {
    emit('save');
  };

  /** 点击取消 */
  const handleCancel = () => {
    editing.value = false;
    emit('cancel');
  };

  /**
   * 手动切换编辑态
   * @param state 目标状态，不传则取反
   */
  const toggleEditing = (state?: boolean) => {
    editing.value = state ?? !editing.value;
  };

  defineExpose({
    editing,
    toggleEditing,
  });
</script>
