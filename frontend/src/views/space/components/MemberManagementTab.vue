<template>
  <!-- 操作栏：新增成员 + Tab 筛选 + 查看权限模型 + 搜索框 -->
  <div class="gov-toolbar shrink-0">
    <div class="flex items-center flex-wrap gap-2">
      <bk-button
        v-bk-tooltips="{
          content: t('无权限'),
          disabled: canManageMembers,
        }"
        :disabled="!canManageMembers"
        theme="primary"
        @click="showAddDialog = true"
      >
        <template #icon>
          <Plus :size="14" />
        </template>
        {{ t('新增成员') }}
      </bk-button>

      <!-- 角色 Tab 筛选（胶囊样式） -->
      <bk-radio-group
        :model-value="activeRoleTab"
        type="capsule"
        @change="handleTabChange"
      >
        <bk-radio-button
          v-for="tab in roleTabs"
          :key="tab.name"
          :label="tab.name"
        >
          {{ tab.label }} ( {{ tabCounts[tab.name] ?? 0 }} )
        </bk-radio-button>
      </bk-radio-group>

      <bk-button
        class="!text-[12px]"
        text
        theme="primary"
        @click="showPermissionDialog = true"
      >
        {{ t('查看权限模型') }}
      </bk-button>
    </div>
    <bk-input
      v-model="searchKeyword"
      class="!w-[260px] max-w-full"
      clearable
      :placeholder="t('搜索用户名')"
      @clear="handleSearch"
      @enter="handleSearch"
    >
      <template #prefix>
        <span class="flex text-[#979ba5] items-center pl-2">
          <Search :size="13" />
        </span>
      </template>
    </bk-input>
  </div>

  <!-- 成员列表表格 -->
  <div
    ref="tableWrapperRef"
    class="flex-1 min-h-0"
  >
    <Table
      class="text-xs"
      :data="members"
      hover
      :loading="isLoading"
      :max-height="maxHeight"
      :pagination="pagination"
      row-key="userId"
      size="small"
      @page-change="onPageChange"
    >
      <TableColumn
        col-key="userName"
        min-width="160"
        :title="t('用户名')"
      >
        <template #default="{ row }">
          <span class="font-semibold text-title">{{ row.userName }}</span>
        </template>
      </TableColumn>

      <TableColumn
        col-key="role"
        min-width="100"
        :title="t('角色')"
      >
        <template #default="{ row }">
          <div class="flex items-center gap-1 flex-wrap">
            <bk-tag
              v-for="tag in getRoleTags(row.role)"
              :key="tag.code"
              :class="tag.class"
            >
              {{ tag.label }}
            </bk-tag>
          </div>
        </template>
      </TableColumn>

      <TableColumn
        col-key="description"
        min-width="360"
        :title="t('权限描述')"
      >
        <template #default="{ row }">
          <span class="text-[#979BA5]">{{ getRoleDisplay(row.role).description }}</span>
        </template>
      </TableColumn>

      <TableColumn
        col-key="operations"
        fixed="right"
        :title="t('操作')"
        width="120"
      >
        <template #default="{ row }">
          <bk-button
            v-bk-tooltips="{
              content: t('无权限'),
              disabled: canManageMembers,
            }"
            class="!text-[12px]"
            :disabled="!canManageMembers"
            text
            theme="danger"
            @click="confirmDeleteMember(row)"
          >
            {{ t('删除成员') }}
          </bk-button>
        </template>
      </TableColumn>
    </Table>
  </div>

  <!-- 删除确认弹窗 -->
  <bk-dialog
    v-model:is-show="showDeleteDialog"
    header-align="left"
    :quick-close="false"
    theme="danger"
    :title="t('确认删除成员')"
    :width="480"
  >
    <div class="bg-[#FFF3E1] border border-warning rounded-sm p-4">
      <p class="m-0 mb-2">
        {{ t('确定要移除成员') }} <strong>{{ pendingDeleteMember?.userName }}</strong> {{ t('吗？') }}
      </p>
      <p class="text-xs text-text-light m-0">
        {{ t('移除后该用户将失去空间访问权限。') }}
      </p>
    </div>
    <template #footer>
      <bk-button @click="showDeleteDialog = false">{{ t('取消') }}</bk-button>
      <bk-button
        class="ml-2"
        :loading="deleteLoading"
        theme="danger"
        @click="handleDeleteMember"
      >
        {{ t('确认删除') }}
      </bk-button>
    </template>
  </bk-dialog>

  <!-- 新增成员侧滑 -->
  <AddMemberSideSlider
    v-model:is-show="showAddDialog"
    :roles="roles"
    :space-id="spaceId"
    @success="handleMemberAdded"
  />

  <!-- 权限模型侧滑 -->
  <bk-sideslider
    v-model:is-show="showPermissionDialog"
    :quick-close="true"
    :title="t('权限模型')"
    :width="960"
  >
    <PermissionModel />
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useDebounceFn } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { Plus, Search } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import AddMemberSideSlider from './AddMemberSideSlider.vue';
  import { getRoleTagClass } from './memberRoleTag';
  import PermissionModel from './PermissionModel.vue';
  import { CheckPermission, ListMembers, RemoveMember } from '@/api/memberservice/api';
  import { usePagination } from '@/composables/usePagination';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { useUser } from '@/composables/useUser';

  import type { Member, Role } from '@/api/memberservice/types';

  const props = defineProps<{
    spaceId: string;
  }>();

  const { t } = useI18n();
  const { user } = useUser();

  // 表格自适应高度
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);

  const emit = defineEmits<{
    (event: 'refresh'): void;
  }>();

  // 角色显示映射
  const ROLE_DISPLAY_MAP = computed<Record<string, { description: string; label: string }>>(() => ({
    space_admin: {
      label: t('空间管理员'),
      description: t('拥有全部权限（角色描述）'),
    },
    env_admin: {
      label: t('环境管理员'),
      description: t('可管理指定环境的所有资源，包括部署、配置和成员管理'),
    },
    developer: {
      label: t('开发者'),
      description: t('专注于应用开发和部署，可以创建和管理应用、部署环境，但无法管理空间和环境的配置'),
    },
    operator: {
      label: t('运维人员'),
      description: t('可执行运维操作，如组件启停、重启等'),
    },
    viewer: {
      label: t('只读用户'),
      description: t('仅可查看资源，不能进行任何修改操作'),
    },
  }));

  // 错误码映射
  const ERROR_MESSAGE_MAP: Record<string, string> = {
    'MBR-VAL-001': '参数校验失败，请检查输入',
    'MBR-VAL-002': '无效的角色，请刷新后重试',
    'MBR-VAL-003': '空间至少需要一名管理员',
    'MBR-VAL-004': '无效的权限范围配置',
    'MBR-VAL-005': '不可更改最后一个管理员的角色',
    'MBR-VAL-006': '环境级角色必须选择至少一个环境',
    'MBR-NF-001': '成员不存在，列表已刷新',
    'MBR-CONF-001': '该用户已是空间成员',
    'MBR-PERM-001': '无权限执行该操作',
    'MBR-PERM-002': '非管理员不可移除管理员',
    'MBR-PERM-003': '无权限修改管理员角色',
    'MBR-QUOTA-001': '成员数量已达上限',
    'MBR-INT-001': '系统繁忙，请稍后重试',
  };

  // 列表数据
  const members = ref<Member[]>([]);
  const isLoading = ref(false);

  // 分页
  const { pagination, handlePageChange, resetPagination } = usePagination();

  // 筛选
  const activeRoleTab = ref('all');
  const searchKeyword = ref('');

  // 角色数据
  const roles = ref<Role[]>([]);

  // Tab 计数
  const tabCounts = reactive<Record<string, number>>({
    all: 0,
    space_admin: 0,
    env_admin: 0,
    operator: 0,
    developer: 0,
    viewer: 0,
  });

  // 弹窗状态
  const showAddDialog = ref(false);
  const showPermissionDialog = ref(false);
  const showDeleteDialog = ref(false);
  const pendingDeleteMember = ref<Member | null>(null);
  const deleteLoading = ref(false);

  // 权限校验
  const canManageMembers = ref(false);

  // 搜索防抖
  const debouncedSearch = useDebounceFn(() => {
    resetPagination();
    fetchMembers();
  }, 300);

  const roleTabs = computed(() => [
    { name: 'all', label: t('全部') },
    { name: 'space_admin', label: t('空间管理员') },
    { name: 'env_admin', label: t('环境管理员') },
    { name: 'developer', label: t('开发者') },
    { name: 'operator', label: t('运维人员') },
    { name: 'viewer', label: t('只读用户') },
  ]);

  const getRoleDisplay = (role: string) => {
    return ROLE_DISPLAY_MAP.value[role] || { description: '', label: role };
  };

  /** 获取角色 tag 列表（支持一个成员展示多个角色标签） */
  const getRoleTags = (role: string) => {
    const display = ROLE_DISPLAY_MAP.value[role];
    return [
      {
        code: role,
        label: display?.label ?? role,
        class: getRoleTagClass(role),
      },
    ];
  };

  const handleApiError = (e: unknown) => {
    const errorCode =
      (e as { message?: string; response?: { data?: { message?: string } } })?.response?.data?.message ||
      (e as Error)?.message ||
      '';
    const friendlyMessage = ERROR_MESSAGE_MAP.value[errorCode];
    Message({ theme: 'error', message: friendlyMessage || errorCode || t('操作失败') });
  };

  // 获取成员列表
  const fetchMembers = async () => {
    isLoading.value = true;
    const role = activeRoleTab.value === 'all' ? undefined : activeRoleTab.value;
    const resp = await ListMembers({
      spaceId: props.spaceId,
      role,
      keyword: searchKeyword.value || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    }).catch(e => {
      handleApiError(e);
      return { members: [], total: 0 };
    });
    members.value = resp.members || [];
    pagination.total = resp.total || 0;
    isLoading.value = false;
  };

  /** 获取各角色 Tab 计数（独立请求，仅在初始化/增删成员时调用） */
  const fetchTabCounts = async () => {
    const resp = await ListMembers({
      spaceId: props.spaceId,
    }).catch(() => ({ members: [], total: 0 }));
    const allMembers = resp.members || [];
    for (const key of Object.keys(tabCounts)) {
      tabCounts[key] = 0;
    }
    tabCounts.all = allMembers.length;
    for (const item of allMembers) {
      if (item.role && tabCounts[item.role] !== undefined) {
        tabCounts[item.role] += 1;
      }
    }
  };

  // 权限校验
  const checkPermission = async () => {
    const currentUser = user.value;
    if (!props.spaceId || !currentUser?.username) {
      canManageMembers.value = false;
      return;
    }
    try {
      const resp = await CheckPermission({
        spaceId: props.spaceId,
        userId: currentUser.username,
        permission: 'space:manage_members',
      });
      canManageMembers.value = !!resp.allowed;
    } catch {
      canManageMembers.value = false;
    }
  };

  // 事件处理
  const handleTabChange = (tab: string) => {
    activeRoleTab.value = tab;
    resetPagination();
    fetchMembers();
  };

  const handleSearch = () => {
    debouncedSearch();
  };

  const onPageChange = handlePageChange(fetchMembers);

  const confirmDeleteMember = (member: Member) => {
    pendingDeleteMember.value = member;
    showDeleteDialog.value = true;
  };

  const handleDeleteMember = async () => {
    if (!pendingDeleteMember.value) return;
    deleteLoading.value = true;
    await RemoveMember({
      spaceId: props.spaceId,
      userId: pendingDeleteMember.value.userId,
    })
      .then(() => {
        Message({ theme: 'success', message: t('成员已删除') });
        showDeleteDialog.value = false;
        pendingDeleteMember.value = null;
        fetchMembers();
        fetchTabCounts();
        emit('refresh');
      })
      .catch(e => {
        handleApiError(e);
        if (e?.response?.data?.message === 'MBR-NF-001') {
          fetchMembers();
          fetchTabCounts();
        }
      })
      .finally(() => {
        deleteLoading.value = false;
      });
  };

  const handleMemberAdded = () => {
    fetchMembers();
    fetchTabCounts();
    emit('refresh');
  };

  // 监听搜索关键字变化做防抖
  watch(searchKeyword, () => {
    handleSearch();
  });

  // 监听 spaceId 变化重新加载
  watch(
    () => props.spaceId,
    (newId, oldId) => {
      if (newId && newId !== oldId) {
        fetchMembers();
        fetchTabCounts();
        checkPermission();
      }
    },
  );

  // 监听用户变化重新校验权限
  watch(
    () => user.value,
    () => {
      checkPermission();
    },
  );

  onMounted(() => {
    if (props.spaceId) {
      fetchMembers();
      fetchTabCounts();
      checkPermission();
    }
  });
</script>
