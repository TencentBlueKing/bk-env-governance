<template>
  <router-view />
</template>

<script setup lang="ts"></script>

<style>
  /* 防止蓝鲸报错详情展开时 JSON 键名被强制拆词断行（如 messag / e:） */
  .bk-message-detail,
  .bk-message-content pre,
  .bk-message-content code {
    word-break: normal;
    overflow-wrap: break-word;
  }
</style>
