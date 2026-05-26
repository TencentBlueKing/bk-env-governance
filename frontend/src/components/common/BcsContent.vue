<template>
  <div class="w-full rounded-[2px] overflow-visible">
    <div class="flex items-center text-[14px] font-bold text-[#4D4F56] leading-[32px] bg-[#F5F7FA] h-[32px] pl-[16px]">
      <slot name="title">{{ title }}</slot>
      <bk-button
        v-if="showEditIcon"
        v-bk-tooltips="editTooltip"
        class="ml-[10px]"
        :class="{ '!hover:text-[#3A84FF]': !editDisabled }"
        :disabled="editDisabled"
        text
        @click="handleEdit"
      >
        <EditLine />
        <span class="text-[12px] font-400 mt-[1px]">{{ $t('编辑') }}</span>
      </bk-button>
    </div>
    <div class="p-[16px]">
      <slot></slot>
    </div>
  </div>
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
