<template>
  <bk-popover
    :arrow="false"
    ext-cls="!px-0 !py-[4px]"
    :offset="{ mainAxis: 14, crossAxis: 0 }"
    placement="bottom"
    theme="light"
    trigger="click"
  >
    <div
      class="lang-trigger mr-[12px]"
      :title="locale === 'zh-CN' ? 'Switch Language' : '切换语言'"
    >
      <Languages :size="16" />
    </div>
    <template #content>
      <ul class="lang-menu">
        <li
          :class="['lang-menu-item', { 'is-active': locale === 'zh-CN' }]"
          @click="switchLanguage('zh-CN')"
        >
          <svg
            class="lang-icon"
            fill="none"
            height="16"
            viewBox="0 0 24 24"
            width="16"
            xmlns="http://www.w3.org/2000/svg"
          >
            <rect
              height="18"
              rx="2"
              stroke="currentColor"
              stroke-width="1.5"
              width="18"
              x="3"
              y="3"
            />
            <text
              dominant-baseline="central"
              fill="currentColor"
              font-size="11"
              font-weight="600"
              text-anchor="middle"
              x="12"
              y="12"
            >
              中
            </text>
          </svg>
          <span>中文</span>
        </li>
        <li
          :class="['lang-menu-item', { 'is-active': locale === 'en-US' }]"
          @click="switchLanguage('en-US')"
        >
          <svg
            class="lang-icon"
            fill="none"
            height="16"
            viewBox="0 0 24 24"
            width="16"
            xmlns="http://www.w3.org/2000/svg"
          >
            <rect
              height="18"
              rx="2"
              stroke="currentColor"
              stroke-width="1.5"
              width="18"
              x="3"
              y="3"
            />
            <text
              dominant-baseline="central"
              fill="currentColor"
              font-size="11"
              font-weight="600"
              text-anchor="middle"
              x="12"
              y="12"
            >
              EN
            </text>
          </svg>
          <span>English</span>
        </li>
      </ul>
    </template>
  </bk-popover>
</template>

<script setup lang="ts">
  import { Languages } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { setLanguage } from '@/i18n';

  const { locale } = useI18n();

  function switchLanguage(lang: string) {
    if (locale.value === lang) return;
    setLanguage(lang);
    window.location.reload();
  }
</script>

<style scoped>
  .lang-trigger {
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    color: #96a2b9;
    transition: color 0.2s;
  }

  .lang-trigger:hover {
    color: #d3d9e4;
  }

  .lang-menu {
    margin: 0;
    padding: 0;
    list-style: none;
    min-width: 120px;
  }

  .lang-menu-item {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 16px;
    font-size: 14px;
    color: #63656e;
    cursor: pointer;
    transition:
      background-color 0.15s,
      color 0.15s;
  }

  .lang-menu-item:hover {
    background-color: #f5f7fa;
    color: #3a84ff;
  }

  .lang-menu-item.is-active {
    color: #3a84ff;
  }

  .lang-icon {
    flex-shrink: 0;
  }
</style>
