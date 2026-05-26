<template>
  <div
    v-bkloading="{ loading }"
    class="p-6 h-[calc(100%-52px)] flex flex-col min-h-0"
  >
    <!-- <div class="mb-4">
      <h1 class="text-2xl font-semibold text-title mb-2">{{ t('组件市场') }}</h1>
      <p class="text-sub text-sm">{{ t('发现各种中间件、数据库和工具组件') }}</p>
    </div> -->

    <div class="flex-1 flex gap-6 min-h-0">
      <aside class="w-[200px] shrink-0 h-full bg-white border border-border">
        <div
          v-for="cat in sidebarCategories"
          :key="cat.id"
          :class="[
            'flex items-center gap-3 px-4 py-3 cursor-pointer text-sm transition-all duration-300',
            activeCategory === cat.id
              ? 'bg-[#e1ecff] text-primary font-medium'
              : 'text-content hover:(bg-bg text-primary)',
          ]"
          @click="activeCategory = cat.id"
        >
          <component
            :is="cat.icon"
            v-if="cat.icon"
            :size="16"
          />
          <span>{{ t(cat.name) }}</span>
        </div>
      </aside>

      <main class="flex-1 min-h-0 flex flex-col">
        <bk-input
          v-model="searchQuery"
          class="!w-[320px] mb-6"
          :clearable="true"
          :placeholder="t('搜索组件名称或描述')"
          type="search"
        />
        <!-- 错误状态 -->
        <div
          v-if="error"
          class="py-15 text-center"
        >
          <p>{{ error }}</p>
          <button
            class="px-4 py-2 rounded-sm text-sm cursor-pointer border border-primary bg-primary text-white hover:opacity-90"
            @click="fetchComponents"
          >
            {{ t('重试') }}
          </button>
        </div>

        <!-- 空状态 -->
        <div
          v-else-if="!loading && filteredComponents.length === 0"
          class="py-15"
        >
          <bk-exception type="empty">
            <span>{{ t('暂无可用组件') }}</span>
          </bk-exception>
        </div>

        <div
          v-else
          class="flex-1 min-h-0 overflow-y-auto pt-1"
        >
          <div class="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-5">
            <div
              v-for="comp in filteredComponents"
              :key="comp.id"
              class="bg-white border border-border rounded-sm p-5 cursor-pointer transition-all duration-300 hover:(shadow-[0_4px_12px_rgba(0,0,0,0.08)] -translate-y-0.5 border-primary) focus-visible:(outline-2 outline-primary outline-offset-2)"
              role="button"
              tabindex="0"
              @click="viewDetail(comp)"
              @keydown.enter="viewDetail(comp)"
              @keydown.space.prevent="viewDetail(comp)"
            >
              <div class="flex items-center gap-3 mb-4">
                <div class="w-10 h-10 bg-[#f0f5ff] text-primary flex-center rounded-md text-xl">
                  <img
                    v-if="comp.icon"
                    :alt="comp.displayName || comp.name"
                    class="w-full h-full object-cover rounded-md"
                    :src="comp.icon"
                  />
                  <span v-else>{{ (comp.name || '').charAt(0).toUpperCase() || '' }}</span>
                </div>
                <div>
                  <h3 class="text-base font-semibold mb-1">{{ comp.displayName || comp.name }}</h3>
                  <div class="flex gap-1">
                    <span class="text-[10px] bg-btn-secondary text-sub px-1 py-px rounded-sm">{{ comp.version }}</span>
                  </div>
                </div>
              </div>
              <p class="text-xs text-sub leading-relaxed mb-3 h-[38px] overflow-hidden">{{ comp.description }}</p>
              <div
                v-if="comp.tags && comp.tags.length"
                class="flex flex-wrap gap-1 mb-2"
              >
                <span
                  v-for="tag in comp.tags"
                  :key="tag"
                  class="text-[10px] bg-btn-secondary text-sub px-1.5 py-0.5 rounded-sm"
                  >{{ tag }}</span
                >
              </div>
            </div>
          </div>
        </div>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue';

  import { LayoutGrid } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import { ListTemplates } from '@/api/componentservice/api';
  import { COMPONENT_CATEGORIES } from '@/constants/componentCategories';
  import { ROUTE_NAMES } from '@/router/constants';

  import type { ComponentTemplate } from '@/api/componentservice/types';
  import type { CategoryDef } from '@/constants/componentCategories';

  const { t } = useI18n();
  const router = useRouter();
  const route = useRoute();

  const spaceId = computed(() => String(route.params.spaceId || ''));
  const loading = ref(false);
  const error = ref<null | string>(null);
  const searchQuery = ref('');
  const activeCategory = ref('all');
  const marketComponents = ref<ComponentTemplate[]>([]);

  const sidebarCategories: CategoryDef[] = [
    { id: 'all', name: t('全部组件'), icon: LayoutGrid },
    ...COMPONENT_CATEGORIES,
  ];

  const fetchComponents = async (): Promise<void> => {
    loading.value = true;
    error.value = null;
    try {
      const res = await ListTemplates({
        spaceId: spaceId.value || '-',
        status: 'published',
        enabled: true,
        pageSize: 100,
      });
      marketComponents.value = res.templates || [];
    } catch (e: unknown) {
      error.value = e instanceof Error ? e.message : t('加载组件列表失败');
    } finally {
      loading.value = false;
    }
  };

  const filteredComponents = computed<ComponentTemplate[]>(() => {
    // return [];
    return marketComponents.value.filter(comp => {
      const matchesSearch =
        !searchQuery.value ||
        comp.name.toLowerCase().includes(searchQuery.value.toLowerCase()) ||
        comp.description.toLowerCase().includes(searchQuery.value.toLowerCase());
      const matchesCategory = activeCategory.value === 'all' || comp.category === activeCategory.value;
      return matchesSearch && matchesCategory;
    });
  });

  const viewDetail = (comp: ComponentTemplate): void => {
    const componentId = comp.templateId || comp.id;
    if (!componentId) return;
    router.push({ name: ROUTE_NAMES.MARKET_DETAIL, params: { spaceId: spaceId.value, componentId } });
  };

  onMounted(() => {
    fetchComponents();
  });
</script>
