<template>
  <span :class="['wb-status', variant]">{{ label }}</span>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  const props = defineProps<{
    label: string;
  }>();

  const variant = computed(() => {
    const map: Record<string, string> = {
      运行中: 'ok',
      已完成: 'ok',
      成功: 'ok',
      已保留: 'ok',
      使用中: 'ok',
      执行中: 'busy',
      进行中: 'busy',
      部署中: 'busy',
      绑定中: 'busy',
      进程异常: 'warn',
      已超期: 'warn',
      失败: 'danger',
    };
    return map[props.label] || 'stop';
  });
</script>

<style scoped>
  .wb-status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 2px 8px;
    border-radius: 2px;
    font-size: 12px;
    font-weight: 500;
    white-space: nowrap;
  }
  .wb-status::before {
    content: '';
    width: 7px;
    height: 7px;
    border-radius: 50%;
    flex-shrink: 0;
  }
  .wb-status.ok {
    background: #e4faf0;
    color: #14a568;
  }
  .wb-status.ok::before {
    background: #2dcb56;
  }
  .wb-status.busy {
    background: #e1ecff;
    color: #3a84ff;
  }
  .wb-status.busy::before {
    background: #3a84ff;
    animation: wb-pulse 1.2s infinite;
  }
  .wb-status.warn {
    background: #fff3e1;
    color: #cc7a00;
  }
  .wb-status.warn::before {
    background: #ff9c01;
  }
  .wb-status.danger {
    background: #feeeee;
    color: #ea3636;
  }
  .wb-status.danger::before {
    background: #ea3636;
  }
  .wb-status.stop {
    background: #f0f1f5;
    color: #63656e;
  }
  .wb-status.stop::before {
    background: #979ba5;
  }
  @keyframes wb-pulse {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.35;
    }
  }
</style>
