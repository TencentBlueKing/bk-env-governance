<template>
  <section class="w-full bg-white border border-border rounded-[4px] overflow-visible">
    <div class="flex items-center justify-between gap-3 px-4 py-3 border-b border-line-soft min-h-[44px]">
      <div class="flex items-center gap-2 min-w-0">
        <h2 class="m-0 text-[14px] font-semibold text-title leading-[20px]">
          <slot name="title">{{ title }}</slot>
        </h2>
        <bk-button
          v-if="showEditIcon"
          v-bk-tooltips="editTooltip"
          class="!text-[12px]"
          :class="{ '!hover:text-[#3A84FF]': !editDisabled }"
          :disabled="editDisabled"
          text
          theme="primary"
          @click="handleEdit"
        >
          <EditLine class="mr-0.5" />
          <span>{{ $t('编辑') }}</span>
        </bk-button>
      </div>
      <slot name="extra"></slot>
    </div>
    <div class="p-4">
      <slot></slot>
    </div>
  </section>
</template>
<script lang="ts" setup>
  import { computed } from 'vue';

  import { EditLine } from 'bkui-vue/lib/icon';

  interface Props {
    editDisabled?: boolean;
    editDisabledTips?: string;
    showEditIcon?: boolean;
    title?: string;
  }

  const props = defineProps<Props>();
  const emits = defineEmits(['edit']);

  const editTooltip = computed(() => {
    if (props.editDisabled && props.editDisabledTips) {
      return props.editDisabledTips;
    }
    return { disabled: true };
  });

  const handleEdit = () => {
    emits('edit');
  };
</script>
