<template>
  <Select
    ref="selectRef"
    :loading="loading"
    :model-value="modelValue"
    :popover-min-width="300"
    @change="handleChange"
    @toggle="isPopoverOpen = !isPopoverOpen"
  >
    <template #trigger>
      <span
        class="inline-flex items-center gap-1.5 h-[30px] px-2.5 rounded-[2px] bg-[#243147] border border-[#314059] hover:border-primary transition-colors cursor-pointer text-white text-[12px] font-medium min-w-0"
      >
        <Loading
          color="#243147"
          :loading="loading"
          :opacity="1"
          size="small"
          :z-index="100"
        >
          <span
            class="block max-w-[180px] truncate"
            :title="currentSpaceName"
          >
            {{ currentSpaceName }}
          </span>
        </Loading>
        <AngleDownFill
          :class="['text-[10px] text-[#9bb0d1] transition-transform', isPopoverOpen ? '' : 'rotate-180']"
        />
      </span>
    </template>
    <Select.Option
      v-for="item in spaces"
      :id="optionSpaceId(item)"
      :key="optionSpaceId(item)"
      :disabled="item.status === 'disabled'"
      :name="`${getDisplayName(item)}(${optionSpaceId(item)})`"
    />
    <template #extension>
      <div class="flex w-full items-center">
        <div
          class="flex flex-1 cursor-pointer items-center justify-center"
          @click="handleCreate"
        >
          <Plus class="h-5 w-5" />
          <Button
            class="!text-[14px]"
            text
          >
            {{ t('新建') }}
          </Button>
        </div>
        <Divider direction="vertical" />
        <div
          class="flex flex-1 cursor-pointer items-center justify-center"
          @click="handleManage"
        >
          <GragFill class="mr-[5px] h-5 w-5" />
          <Button
            class="!text-[14px]"
            text
          >
            {{ t('空间管理') }}
          </Button>
        </div>
      </div>
    </template>
  </Select>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { Button, Divider, Loading, Select } from 'bkui-vue';
  import { AngleDownFill, GragFill, Plus } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';

  import { Space } from '@/api/spaceservice/types';

  const { t } = useI18n();

  const props = withDefaults(
    defineProps<{
      loading?: boolean;
      modelValue?: string;
      spaces?: Space[];
    }>(),
    {
      spaces: () => [],
      loading: false,
      modelValue: '',
    },
  );

  const emit = defineEmits<{
    change: [spaceId: string];
    create: [];
    manage: [];
    'update:modelValue': [spaceId: string];
  }>();

  const selectRef = ref<InstanceType<typeof Select> | null>(null);
  const isPopoverOpen = ref(false);

  const currentSpaceName = computed(() => {
    if (!props.modelValue || !props.spaces?.length) return t('选择空间');
    const space = props.spaces.find(s => optionSpaceId(s) === props.modelValue);
    return space ? getDisplayName(space) : t('选择空间');
  });

  function getDisplayName(space: Space): string {
    return space.displayName ?? space.name ?? optionSpaceId(space) ?? '';
  }

  function handleChange(spaceId: string) {
    emit('change', spaceId);
    emit('update:modelValue', spaceId);
  }

  function handleCreate() {
    emit('create');
    selectRef.value?.hidePopover();
  }

  function handleManage() {
    emit('manage');
    selectRef.value?.hidePopover();
  }

  function optionSpaceId(space: Space): string {
    return space.spaceId || '';
  }
</script>
