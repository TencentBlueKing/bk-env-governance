<template>
  <bk-dialog
    v-model:is-show="dialogVisible"
    :title="t('删除空间')"
    width="480"
  >
    <div class="mb-5 rounded-sm border border-warning bg-[#FFF3E1] p-4">
      <p class="m-0 mb-2">
        {{ t('您正在删除空间') }} <strong>{{ space?.name }}</strong>
      </p>
      <p class="m-0 text-xs text-text-light">
        {{ t('此操作将删除空间内所有环境、组件和配置数据，且无法恢复！') }}
      </p>
    </div>
    <div class="mb-5 rounded-sm border border-warning bg-[#FFF3E1] px-4 py-3">
      <p class="m-0 mb-2 text-sm text-content">{{ t('删除后以下内容将被清除：') }}</p>
      <ul class="m-0 pl-5">
        <li class="mb-1 text-xs text-text-light">{{ t('所有环境及其配置') }}</li>
        <li class="mb-1 text-xs text-text-light">{{ t('所有组件实例') }}</li>
        <li class="mb-1 text-xs text-text-light">{{ t('所有环境变量和密钥') }}</li>
        <li class="mb-1 text-xs text-text-light">{{ t('所有操作日志') }}</li>
      </ul>
    </div>
    <div class="mb-5">
      <label class="mb-2 block text-sm">{{ t('确认删除') }}</label>
      <p class="mb-2 text-xs text-text-light">
        {{ t('请输入空间 ID') }} <strong>{{ space?.name }}</strong> {{ t('以确认删除') }}
      </p>
      <bk-input
        v-model="confirmName"
        :placeholder="t('请输入空间 ID')"
        type="text"
      />
    </div>
    <template #footer>
      <bk-button @click="dialogVisible = false">{{ t('取消') }}</bk-button>
      <bk-button
        class="ml-2"
        :disabled="confirmName !== space?.name"
        theme="danger"
        @click="handleConfirm"
      >
        {{ t('确认删除') }}
      </bk-button>
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { DeleteSpace } from '@/api/spaceservice/api';

  import type { Space } from '@/api/spaceservice/types';

  interface Props {
    /** 控制弹窗显示 */
    isShow: boolean;
    /** 要删除的空间对象 */
    space?: null | Space;
  }

  const props = defineProps<Props>();

  const emit = defineEmits<{
    /** 删除成功后触发 */
    success: [];
    /** 更新弹窗显示状态 */
    'update:isShow': [value: boolean];
  }>();

  const { t } = useI18n();
  const confirmName = ref('');

  const dialogVisible = computed({
    get: () => props.isShow,
    set: (val: boolean) => emit('update:isShow', val),
  });

  // 弹窗打开时重置确认输入
  watch(
    () => props.isShow,
    (val: boolean) => {
      if (val) {
        confirmName.value = '';
      }
    },
  );

  /** 确认删除空间 */
  const handleConfirm = async () => {
    const space = props.space;
    const id = space?.spaceId;
    if (!id) return;
    if (confirmName.value !== space.name) return;

    try {
      await DeleteSpace({ spaceId: id });
      Message({ theme: 'success', message: t('空间 "{name}" 已删除', { name: space.name }) });
      dialogVisible.value = false;
      emit('success');
    } catch (error) {
      console.error('Failed to delete space:', error);
    }
  };
</script>
