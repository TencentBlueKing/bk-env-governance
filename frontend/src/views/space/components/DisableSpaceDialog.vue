<template>
  <bk-dialog
    v-model:is-show="dialogVisible"
    :title="t('禁用空间')"
    width="480"
    @confirm="handleConfirm"
  >
    <div class="rounded-sm border border-warning bg-[#FFF3E1] p-4">
      <p class="m-0 mb-2">
        {{ t('您正在禁用空间') }} <strong>{{ space?.displayName || space?.name }}</strong>
      </p>
      <p class="m-0 text-xs text-text-light">
        {{ t('禁用后空间内的环境将无法访问，但数据会保留。确定要继续吗？') }}
      </p>
    </div>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { DisableSpace } from '@/api/spaceservice/api';

  import type { Space } from '@/api/spaceservice/types';

  interface Props {
    /** 控制弹窗显示 */
    isShow: boolean;
    /** 要操作的空间对象 */
    space?: null | Space;
  }

  const props = defineProps<Props>();

  const emit = defineEmits<{
    /** 禁用/启用成功后触发 */
    success: [];
    /** 更新弹窗显示状态 */
    'update:isShow': [value: boolean];
  }>();

  const { t } = useI18n();

  const dialogVisible = computed({
    get: () => props.isShow,
    set: (val: boolean) => emit('update:isShow', val),
  });

  /** 确认禁用空间 */
  const handleConfirm = async () => {
    const space = props.space;
    const id = space?.spaceId;
    if (!id) return;

    try {
      await DisableSpace({ spaceId: space.spaceId });
      Message({ theme: 'success', message: t('空间 "{name}" 已禁用', { name: space.name }) });
      dialogVisible.value = false;
      emit('success');
    } catch (error) {
      console.error('Failed to disable space:', error);
    }
  };
</script>
