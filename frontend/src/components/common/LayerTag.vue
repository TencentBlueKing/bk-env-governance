<template>
  <bk-tag
    class="!m-0 !rounded-[2px] !text-xs"
    :style="{ color: definition.color, backgroundColor: definition.background, borderColor: 'transparent' }"
  >
    <span class="inline-flex items-center gap-1 whitespace-nowrap">
      <component
        :is="definition.icon"
        :size="12"
      />
      {{ t(definition.label) }}
    </span>
  </bk-tag>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';

  const props = defineProps<{ layer?: string }>();
  const { t } = useI18n();
  const definition = computed(() => COMPONENT_LAYERS[resolveComponentLayer(props.layer)]);
</script>
