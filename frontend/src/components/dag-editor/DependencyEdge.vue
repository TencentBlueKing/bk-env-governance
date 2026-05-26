<template>
  <svg
    class="w-full h-6 block"
    preserveAspectRatio="none"
    viewBox="0 0 120 24"
  >
    <defs>
      <marker
        id="edge-arrow"
        markerHeight="8"
        markerWidth="8"
        orient="auto"
        refX="6"
        refY="3"
      >
        <path
          d="M0,0 L6,3 L0,6 Z"
          :fill="strokeColor"
        />
      </marker>
    </defs>
    <line
      marker-end="url(#edge-arrow)"
      :stroke="strokeColor"
      :stroke-dasharray="dashArray"
      stroke-linecap="round"
      stroke-width="2"
      x1="4"
      x2="116"
      y1="12"
      y2="12"
    />
  </svg>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  interface Props {
    type?: 'optional' | 'required';
  }

  const props = defineProps<Props>();

  const isOptional = computed(() => props.type === 'optional');
  const strokeColor = computed(() => (isOptional.value ? '#979BA5' : '#3A84FF'));
  const dashArray = computed(() => (isOptional.value ? '6 4' : ''));
</script>
