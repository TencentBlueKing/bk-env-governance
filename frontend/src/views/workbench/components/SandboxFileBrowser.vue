<template>
  <section class="file-browser">
    <nav
      :aria-label="t('当前目录')"
      class="file-breadcrumb"
    >
      <FolderOpen class="text-[14px] text-[#979ba5] shrink-0" />
      <bk-button
        v-if="parts.length"
        size="small"
        text
        theme="primary"
        @click="openDirectory('')"
      >
        /data/home/user00
      </bk-button>
      <span
        v-else
        class="file-breadcrumb-current"
      >
        /data/home/user00
      </span>
      <template
        v-for="(part, index) in parts"
        :key="index"
      >
        <span class="text-[#c4c6cc]">/</span>
        <bk-button
          v-if="index < parts.length - 1"
          size="small"
          text
          theme="primary"
          @click="openDirectory(parts.slice(0, index + 1).join('/'))"
        >
          {{ part }}
        </bk-button>
        <span
          v-else
          class="file-breadcrumb-current"
        >
          {{ part }}
        </span>
      </template>
    </nav>

    <div class="flex flex-wrap items-center justify-between gap-2">
      <bk-input
        v-model="search"
        class="file-search"
        clearable
        :placeholder="t('搜索当前目录')"
        type="search"
        @clear="flushSearch('')"
        @enter="flushSearch()"
        @search="flushSearch()"
      />
      <div class="flex items-center gap-2 shrink-0">
        <bk-button
          :disabled="loading"
          @click="refresh++"
        >
          {{ t('刷新') }}
        </bk-button>
        <bk-button
          :disabled="busy || loading"
          outline
          theme="primary"
          @click="picker?.click()"
        >
          <Upload class="mr-1 text-[14px]" />
          {{ t('上传文件') }}
        </bk-button>
        <input
          ref="picker"
          hidden
          type="file"
          @change="pickFile"
        />
      </div>
    </div>

    <bk-alert
      v-if="error"
      theme="warning"
      :title="error"
    >
      <template #title>
        <div
          class="flex items-center justify-between gap-2"
          role="alert"
        >
          <span>{{ error }}</span>
          <bk-button
            class="shrink-0"
            size="small"
            text
            theme="primary"
            @click="refresh++"
          >
            {{ t('刷新目录') }}
          </bk-button>
        </div>
      </template>
    </bk-alert>

    <div
      v-bkloading="{ loading }"
      class="file-table-wrap"
    >
      <bk-table
        border="outer"
        :data="items"
        row-key="name"
      >
        <bk-table-column
          :label="t('名称')"
          min-width="180"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <bk-button
              v-if="row.type === 'directory'"
              class="file-dir-btn"
              size="small"
              text
              theme="primary"
              @click="openDirectory(childPath(row.name))"
            >
              <Folder class="mr-1 shrink-0 text-[14px]" />
              <span class="truncate">{{ row.name }}</span>
            </bk-button>
            <div
              v-else
              class="flex items-center gap-1.5 min-w-0"
            >
              <TextFile
                v-if="row.type === 'file'"
                class="shrink-0 text-[14px] text-[#979ba5]"
              />
              <span class="truncate text-[#313238]">{{ row.name }}</span>
              <bk-tag
                v-if="row.type !== 'file'"
                class="shrink-0"
                size="small"
              >
                {{ row.type === 'symlink' ? t('符号链接') : t('特殊文件') }}
              </bk-tag>
            </div>
          </template>
        </bk-table-column>

        <bk-table-column
          :label="t('大小')"
          width="92"
        >
          <template #default="{ row }">
            <span
              v-if="row.type === 'file'"
              class="font-mono text-[#63656e]"
              :title="`${row.size.toLocaleString()} B`"
            >
              {{ formatSize(row.size) }}
            </span>
            <span
              v-else
              class="text-[#c4c6cc]"
            >
              —
            </span>
          </template>
        </bk-table-column>

        <bk-table-column
          :label="t('修改时间')"
          width="155"
        >
          <template #default="{ row }">
            <span class="text-[#63656e]">{{ new Date(row.mtime * 1000).toLocaleString() }}</span>
          </template>
        </bk-table-column>

        <bk-table-column
          :label="t('权限')"
          width="74"
        >
          <template #default="{ row }">
            <span class="font-mono text-[#63656e]">{{ row.mode }}</span>
          </template>
        </bk-table-column>

        <bk-table-column
          :label="t('操作')"
          width="168"
        >
          <template #default="{ row }">
            <div
              v-if="row.type === 'file'"
              class="inline-flex items-center gap-2.5 whitespace-nowrap"
            >
              <bk-button
                :disabled="busy"
                size="small"
                text
                theme="primary"
                @click="readFile(row, 'preview')"
              >
                {{ t('预览') }}
              </bk-button>
              <bk-button
                :disabled="busy"
                size="small"
                text
                theme="primary"
                @click="readFile(row, 'download')"
              >
                {{ t('下载') }}
              </bk-button>
              <bk-popover
                :arrow="false"
                ext-cls="!p-0"
                placement="bottom-end"
                theme="light"
                trigger="click"
              >
                <bk-button
                  :disabled="busy"
                  size="small"
                  text
                  theme="primary"
                >
                  {{ t('校验') }}
                  <AngleDown class="ml-0.5 text-[14px]" />
                </bk-button>
                <template #content>
                  <div class="file-checksum-menu">
                    <bk-button
                      class="file-checksum-item"
                      :disabled="busy"
                      size="small"
                      text
                      @click="readFile(row, 'md5')"
                    >
                      MD5
                    </bk-button>
                    <bk-button
                      class="file-checksum-item"
                      :disabled="busy"
                      size="small"
                      text
                      @click="readFile(row, 'sha256')"
                    >
                      SHA-256
                    </bk-button>
                  </div>
                </template>
              </bk-popover>
            </div>
            <span
              v-else
              class="text-[#c4c6cc]"
            >
              —
            </span>
          </template>
        </bk-table-column>

        <template #empty>
          <bk-exception
            :description="effectiveSearch ? t('没有匹配的文件') : t('目录为空')"
            scene="part"
            :type="effectiveSearch ? 'search-empty' : 'empty'"
          />
        </template>
      </bk-table>
    </div>

    <bk-pagination
      v-if="total > pageSize"
      v-model="page"
      align="right"
      :count="total"
      :layout="['total', 'list']"
      :limit="pageSize"
      :show-limit="false"
    />

    <section
      v-if="detail"
      class="file-detail"
    >
      <header class="file-detail-header">
        <div class="flex items-center gap-2 min-w-0">
          <strong class="text-[12px] font-semibold text-[#313238] truncate">{{ detail.title }}</strong>
          <bk-tag
            v-if="detail.atLimit"
            class="shrink-0"
            size="small"
            theme="warning"
          >
            {{ t('预览已达 256 KiB 上限') }}
          </bk-tag>
        </div>
        <div class="flex items-center gap-2 shrink-0">
          <bk-button
            size="small"
            text
            theme="primary"
            @click="copyDetail"
          >
            <Copy class="mr-0.5 text-[13px]" />
            {{ t('复制') }}
          </bk-button>
          <bk-button
            :aria-label="t('关闭')"
            size="small"
            text
            @click="detail = undefined"
          >
            <Close class="text-[14px]" />
          </bk-button>
        </div>
      </header>
      <pre :class="['file-detail-content', detail.kind === 'checksum' ? 'file-detail-checksum' : '']">{{
        detail.text
      }}</pre>
    </section>
  </section>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { refDebounced } from '@vueuse/core';
  import { InfoBox, Message } from 'bkui-vue';
  import { AngleDown, Close, Copy, Folder, FolderOpen, TextFile, Upload } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';

  import { extractErrorMessage, isHttpRequestError } from '@/api/errors';
  import { httpClient } from '@/api/http-client';

  interface Entry {
    mode: string;
    mtime: number;
    name: string;
    size: number;
    type: 'directory' | 'file' | 'other' | 'symlink';
  }
  interface FileDetail {
    atLimit?: boolean;
    kind: 'checksum' | 'preview';
    text: string;
    title: string;
  }

  const props = defineProps<{ componentId: string; envId: string; instanceName: string; spaceId: string }>();
  const { t } = useI18n();
  const base = computed(() => {
    const [space, env, component, instance] = [props.spaceId, props.envId, props.componentId, props.instanceName].map(
      encodeURIComponent,
    );
    return `/api/v1/spaces/${space}/environments/${env}/components/${component}/instances/${instance}/files`;
  });
  const directory = ref('');
  const parts = computed(() => (directory.value ? directory.value.split('/') : []));
  const items = ref<Entry[]>([]);
  const search = ref('');
  const debouncedSearch = refDebounced(search, 300);
  const effectiveSearch = ref('');
  const page = ref(1);
  const pageSize = 20;
  const total = ref(0);
  const refresh = ref(0);
  const loading = ref(false);
  const busy = ref(false);
  const error = ref('');
  const detail = ref<FileDetail>();
  const picker = ref<HTMLInputElement>();
  let current: AbortController;

  const options = (signal: AbortSignal) => ({ cancelOnRouteChange: false, interceptorErr: false, signal });
  const childPath = (name: string) => (directory.value ? `${directory.value}/${name}` : name);

  function flushSearch(value = search.value) {
    effectiveSearch.value = value;
  }

  function formatSize(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    const units = ['KiB', 'MiB', 'GiB', 'TiB'];
    let value = bytes / 1024;
    let unitIndex = 0;
    while (value >= 1024 && unitIndex < units.length - 1) {
      value /= 1024;
      unitIndex += 1;
    }
    const formatted = value >= 100 ? value.toFixed(0) : Number(value.toFixed(1)).toString();
    return `${formatted} ${units[unitIndex]}`;
  }

  function openDirectory(path: string) {
    directory.value = path;
    search.value = '';
    effectiveSearch.value = '';
    page.value = 1;
  }

  watch(debouncedSearch, value => {
    effectiveSearch.value = value;
  });

  watch(
    effectiveSearch,
    () => {
      page.value = 1;
    },
    { flush: 'sync' },
  );

  watch(
    [base, directory, effectiveSearch, page, refresh],
    async (_, __, onCleanup) => {
      const controller = new AbortController();
      current = controller;
      const { signal } = controller;
      onCleanup(() => controller.abort());
      loading.value = true;
      busy.value = false;
      error.value = '';
      detail.value = undefined;
      items.value = [];
      total.value = 0;
      try {
        const { data } = await httpClient.get<{ items: Entry[]; total: number }>(`${base.value}/list`, {
          ...options(signal),
          params: { path: directory.value, search: effectiveSearch.value, page: page.value, pageSize },
        });
        if (signal.aborted) return;
        items.value = data.items ?? [];
        total.value = data.total;
      } catch (err) {
        if (!signal.aborted) error.value = extractErrorMessage(err);
      } finally {
        if (!signal.aborted) loading.value = false;
      }
    },
    { immediate: true },
  );

  function confirmOverwrite(file: File) {
    InfoBox({
      title: t('覆盖同名文件'),
      subTitle: t('当前目录已有同名文件「{name}」，是否覆盖？', { name: file.name }),
      confirmText: t('覆盖'),
      cancelText: t('取消'),
      onConfirm: () => {
        void upload(file, true);
      },
    });
  }

  async function copyDetail() {
    if (!detail.value) return;
    try {
      await navigator.clipboard.writeText(detail.value.text);
      Message({ theme: 'success', message: t('已复制到剪贴板') });
    } catch {
      Message({ theme: 'error', message: t('复制失败，请手动复制') });
    }
  }

  function pickFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (file) void upload(file, false);
  }

  async function readFile(item: Entry, action: 'download' | 'md5' | 'preview' | 'sha256') {
    const { signal } = current;
    const request = { ...options(signal), params: { path: childPath(item.name) } };
    busy.value = true;
    error.value = '';
    detail.value = undefined;
    try {
      if (action === 'md5' || action === 'sha256') {
        const { data } = await httpClient.get<{ digest: string }>(`${base.value}/checksum`, {
          ...request,
          params: { ...request.params, algorithm: action },
        });
        if (!signal.aborted) {
          detail.value = {
            kind: 'checksum',
            title: `${item.name} · ${action.toUpperCase()}`,
            text: data.digest,
          };
        }
      } else if (action === 'download') {
        const { data } = await httpClient.get<Blob>(`${base.value}/download`, {
          ...request,
          timeout: 120000,
          responseType: 'blob',
        });
        if (signal.aborted) return;
        const link = document.createElement('a');
        const url = URL.createObjectURL(data);
        link.href = url;
        link.download = item.name;
        link.click();
        window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      } else {
        const { data } = await httpClient.get<ArrayBuffer>(`${base.value}/preview`, {
          ...request,
          responseType: 'arraybuffer',
        });
        if (signal.aborted) return;
        const bytes = new Uint8Array(data);
        // 日志可能在列目录后增长或轮转，按本次预览的实际长度提示上限。
        const atLimit = bytes.byteLength === 256 * 1024;
        try {
          const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes, { stream: atLimit });
          detail.value = {
            kind: 'preview',
            title: item.name,
            text: bytes.includes(0) ? t('该文件无法作为文本预览') : text,
            atLimit,
          };
        } catch {
          detail.value = {
            kind: 'preview',
            title: item.name,
            text: t('该文件无法作为文本预览'),
          };
        }
      }
    } catch (err) {
      if (signal.aborted) return;
      // 二进制响应中的错误正文不会由 Axios 解码，仍可按服务端状态提示用户。
      if (isHttpRequestError(err) && (action === 'preview' || action === 'download')) {
        const messages: Record<number, string> = {
          403: t('没有权限访问该文件'),
          404: t('实例或文件不存在，请刷新目录'),
          413: t('文件超过大小限制'),
          503: t('实例文件服务不可用，请稍后重试'),
        };
        error.value = messages[err.status] || extractErrorMessage(err);
      } else {
        error.value = extractErrorMessage(err);
      }
    } finally {
      if (!signal.aborted) busy.value = false;
    }
  }

  async function upload(file: File, overwrite: boolean) {
    if (busy.value) return;
    const { signal } = current;
    error.value = '';
    if (file.size > 32 * 1024 * 1024) {
      error.value = t('文件超过 32 MiB，无法上传');
      return;
    }
    busy.value = true;
    let conflictFile: File | undefined;
    try {
      await httpClient.put(`${base.value}/upload`, file, {
        ...options(signal),
        timeout: 120000,
        headers: { 'Content-Type': 'application/octet-stream' },
        params: { path: childPath(file.name), size: file.size, overwrite },
      });
      if (!signal.aborted) {
        Message({ theme: 'success', message: t('已上传「{name}」', { name: file.name }) });
        refresh.value++;
      }
    } catch (err) {
      if (signal.aborted) return;
      if (!overwrite && isHttpRequestError(err) && err.status === 409) conflictFile = file;
      else error.value = extractErrorMessage(err);
    } finally {
      if (!signal.aborted) busy.value = false;
    }
    if (conflictFile && !signal.aborted) {
      confirmOverwrite(conflictFile);
    }
  }
</script>

<style scoped>
  .file-browser {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }

  .file-breadcrumb {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
    padding: 6px 10px;
    background: #f5f7fa;
    border: 1px solid #eaebf0;
    border-radius: 2px;
    font-size: 12px;
    line-height: 20px;
  }

  .file-breadcrumb-current {
    color: #313238;
    font-weight: 500;
    word-break: break-all;
  }

  .file-search {
    width: min(100%, 260px);
  }

  .file-table-wrap {
    min-width: 0;
  }

  .file-dir-btn {
    max-width: 100%;
    overflow: hidden;
  }

  .file-checksum-menu {
    display: flex;
    flex-direction: column;
    min-width: 96px;
    padding: 4px 0;
  }

  .file-checksum-item {
    justify-content: flex-start;
    padding: 6px 12px;
    color: #63656e;
  }

  .file-checksum-item:hover {
    background: #f5f7fa;
    color: #3a84ff;
  }

  .file-detail {
    border: 1px solid #dcdee5;
    border-radius: 2px;
    background: #ffffff;
    overflow: hidden;
  }

  .file-detail-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 12px;
    background: #f5f7fa;
    border-bottom: 1px solid #eaebf0;
  }

  .file-detail-content {
    margin: 0;
    padding: 12px;
    max-height: 320px;
    overflow: auto;
    background: #fafbfd;
    color: #313238;
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    font-size: 12px;
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .file-detail-checksum {
    white-space: nowrap;
    overflow-x: auto;
  }
</style>
