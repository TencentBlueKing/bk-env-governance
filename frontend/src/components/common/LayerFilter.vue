<template>
  <bk-radio-group
    :model-value="modelValue"
    type="capsule"
    @change="emit('update:modelValue', $event)"
  >
    <bk-radio-button label="all">{{ t('全部') }}</bk-radio-button>
    <bk-radio-button
      v-for="layer in layers"
      :key="layer"
      :label="layer"
    >
      {{ t(COMPONENT_LAYERS[layer].label) }}
    </bk-radio-button>
  </bk-radio-group>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';

  import { COMPONENT_LAYERS } from '@/constants/componentLayers';

  import type { LayerFilterValue } from '@/constants/componentLayers';

  defineProps<{ modelValue: LayerFilterValue }>();
  const emit = defineEmits<{ 'update:modelValue': [value: LayerFilterValue] }>();
  const { t } = useI18n();
  const layers = ['resource', 'component', 'application'] as const;
</script>
