<template>
  <div class="p-6">
    <!-- 权限内容面板 -->
    <div class="mb-4 py-3 px-4 bg-[#F5F7FA] rounded-sm">
      <div class="text-xs font-bold text-title mb-1">{{ t('权限内容') }}</div>
      <div v-if="isAllPermissions">
        <span class="text-xs text-text-light">{{ t('拥有全部权限') }}</span>
      </div>
      <ul
        v-else
        class="m-0 pl-0 list-none"
      >
        <li
          v-for="item in permissionContent"
          :key="item.resource"
          class="text-xs text-text-light leading-5"
        >
          <span class="font-bold">{{ item.resource }}</span>
          <span>：{{ item.operations.join('、') }}</span>
        </li>
      </ul>
    </div>

    <Table
      bordered
      :columns="tdColumns"
      :data="tableData"
      :loading="loading"
      row-key="permissionCode"
      :rowspan-and-colspan="rowspanAndColspanFn"
      @cell-click="handleCellClick"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, h, onMounted, ref, watch } from 'vue';

  import { Table } from '@blueking/tdesign-ui';
  import { useI18n } from 'vue-i18n';

  import { ListRoles } from '@/api/memberservice/api';

  import type { Role } from '@/api/memberservice/types';
  import type { BaseTableCellParams, PrimaryTableCol, TableRowData } from '@blueking/tdesign-ui';

  interface Props {
    activeRole?: string;
  }
  const props = withDefaults(defineProps<Props>(), {
    activeRole: 'space_admin',
  });

  const emit = defineEmits<{
    change: [value: string];
  }>();

  /** 通过 v-model:roles 将角色数据双向绑定到父组件 */
  const rolesModel = defineModel<Role[]>('roles', { default: () => [] });

  const { t } = useI18n();

  /** 权限 code → 中文映射（同时定义展示顺序） */
  const PERMISSION_MAP: Record<string, { operation: string; resource: string }> = {
    'space:read': { resource: t('空间'), operation: t('查看空间') },
    'space:update': { resource: t('空间'), operation: t('更新空间配置') },
    'space:delete': { resource: t('空间'), operation: t('删除空间') },
    'space:manage_members': { resource: t('空间'), operation: t('管理成员') },
    'env:create': { resource: t('环境'), operation: t('创建环境') },
    'env:read': { resource: t('环境'), operation: t('查看环境') },
    'env:update': { resource: t('环境'), operation: t('更新环境') },
    'env:delete': { resource: t('环境'), operation: t('删除环境') },
    'env:deploy': { resource: t('环境'), operation: t('部署环境') },
    'env:manage_members': { resource: t('环境'), operation: t('管理环境成员') },
    'component:create': { resource: t('组件'), operation: t('创建组件') },
    'component:read': { resource: t('组件'), operation: t('查看组件') },
    'component:update': { resource: t('组件'), operation: t('更新组件') },
    'component:delete': { resource: t('组件'), operation: t('删除组件') },
    'component:operate': { resource: t('组件'), operation: t('操作组件') },
    'audit:read': { resource: t('审计'), operation: t('查看审计日志') },
    'task:read': { resource: t('任务'), operation: t('查看任务') },
    'task:cancel': { resource: t('任务'), operation: t('取消任务') },
  };

  /** 全量权限 code 列表（按 PERMISSION_MAP 声明顺序） */
  const ALL_PERMISSION_CODES = Object.keys(PERMISSION_MAP);

  interface PermissionRow {
    operation: string;
    permissionCode: string;
    resource: string;
    roles: Record<string, boolean>;
    rowspan: number;
  }

  /**
   * 将接口返回的 Role[] 转换为权限矩阵行数据
   */
  function buildPermissionMatrix(roleList: Role[]): PermissionRow[] {
    const rows: PermissionRow[] = ALL_PERMISSION_CODES.map(code => {
      const meta = PERMISSION_MAP[code];
      const roles: Record<string, boolean> = {};
      for (const role of roleList) {
        roles[role.code ?? ''] = role.permissions?.includes(code) ?? false;
      }
      return {
        resource: meta.resource,
        operation: meta.operation,
        permissionCode: code,
        rowspan: 0,
        roles,
      };
    });
    return computeRowspan(rows);
  }

  /**
   * 按 resource 属性分组计算表格单元格跨行数
   */
  function computeRowspan(list: PermissionRow[]): PermissionRow[] {
    const sorted = [...list];

    let groupStartIndex = 0;

    for (let i = 0; i < sorted.length; i++) {
      if (i === 0) {
        sorted[i].rowspan = 1;
        groupStartIndex = 0;
        continue;
      }

      if (sorted[i].resource === sorted[groupStartIndex].resource) {
        sorted[groupStartIndex].rowspan++;
        sorted[i].rowspan = 0;
      } else {
        sorted[i].rowspan = 1;
        groupStartIndex = i;
      }
    }

    return sorted;
  }

  // 状态
  const loading = ref(false);
  const roles = ref<Role[]>([]);
  const tableData = ref<PermissionRow[]>([]);
  const curColumn = ref('');
  const fetched = ref(false);

  // 接口数据获取
  async function fetchRoles() {
    if (fetched.value) return;
    loading.value = true;
    try {
      const res = await ListRoles({});
      roles.value = res.roles ?? [];
      rolesModel.value = roles.value;
      if (roles.value.length > 0) {
        curColumn.value = roles.value[0].code ?? '';
      }
      tableData.value = buildPermissionMatrix(roles.value);
      fetched.value = true;
    } finally {
      loading.value = false;
    }
  }

  // 侧滑面板打开时获取数据
  watch(
    () => props.activeRole,
    val => {
      emit('change', val);
      curColumn.value = val;
    },
  );

  // 动态列配置（tdesign 格式）
  const tdColumns = computed<PrimaryTableCol<TableRowData>[]>(() => {
    const fixedColumns: PrimaryTableCol<TableRowData>[] = [
      {
        title: t('资源类型'),
        colKey: 'resource',
        width: 100,
        className: 'td-resource-col',
      },
      { title: t('操作'), colKey: 'operation', width: 140 },
    ];

    const roleColumns: PrimaryTableCol<TableRowData>[] = roles.value.map(role => ({
      title: t(role.name) ?? role.code ?? '',
      colKey: `role_${role.code}`,
      width: 100,
      className: curColumn.value === role.code ? 'active' : '',
      cell: (_h: typeof h, params: { row: TableRowData }) => {
        const row = params.row as unknown as PermissionRow;
        return h(PermissionIcon, {
          active: curColumn.value === role.code,
          allowed: row.roles[role.code ?? ''] ?? false,
        });
      },
    }));

    return [...fixedColumns, ...roleColumns];
  });

  // rowspanAndColspan 回调
  const rowspanAndColspanFn = ({ row, colIndex }: { colIndex: number; row: TableRowData }) => {
    const permissionRow = row as unknown as PermissionRow;
    // 仅第一列（资源类型）需要合并行
    if (colIndex === 0) {
      return {
        rowspan: permissionRow.rowspan,
        colspan: 1,
      };
    }
    return {
      rowspan: 1,
      colspan: 1,
    };
  };

  // 处理单元格点击事件
  const handleCellClick = (params: BaseTableCellParams<TableRowData>) => {
    // colKey 以 role_ 开头的是角色列
    const colKey = String(params.col?.colKey ?? '');
    if (colKey.startsWith('role_')) {
      const roleCode = colKey.replace('role_', '');
      curColumn.value = roleCode;
      emit('change', roleCode);
    }
  };

  // 当前选中角色是否拥有全部权限
  const isAllPermissions = computed(() => {
    const role = roles.value.find(r => r.code === curColumn.value);
    if (!role?.permissions) return false;
    return ALL_PERMISSION_CODES.every(code => role.permissions!.includes(code));
  });

  // 权限内容面板
  const permissionContent = computed(() => {
    const role = roles.value.find(r => r.code === curColumn.value);
    if (!role?.permissions) return [];
    const map = new Map<string, string[]>();
    for (const code of role.permissions) {
      const meta = PERMISSION_MAP[code];
      if (!meta) continue;
      if (!map.has(meta.resource)) {
        map.set(meta.resource, []);
      }
      map.get(meta.resource)!.push(meta.operation);
    }
    return Array.from(map.entries()).map(([resource, operations]) => ({
      resource,
      operations,
    }));
  });

  // PermissionIcon 内联函数组件
  const PermissionIcon = (props: { active: boolean; allowed: boolean }) => {
    if (props.allowed) {
      return h(
        'svg',
        {
          viewBox: '0 0 24 24',
          width: 18,
          height: 18,
          fill: 'none',
          stroke: props.active ? '#2CAF5E' : '#C4C6CC',
          'stroke-width': 3,
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
        },
        [h('polyline', { points: '20 6 9 17 4 12' })],
      );
    }
    return h(
      'svg',
      {
        viewBox: '0 0 24 24',
        width: 16,
        height: 16,
        fill: 'none',
        stroke: props.active ? '#EA3636' : '#C4C6CC',
        'stroke-width': 3,
        'stroke-linecap': 'round',
        'stroke-linejoin': 'round',
      },
      [h('line', { x1: 18, y1: 6, x2: 6, y2: 18 }), h('line', { x1: 6, y1: 6, x2: 18, y2: 18 })],
    );
  };

  onMounted(() => {
    fetchRoles();
  });
</script>

<style scoped>
  :deep(.t-table) {
    /* 所有角色列可点击 */
    thead th,
    tbody td {
      cursor: pointer;
    }

    /* 选中列 - 表头样式 */
    thead th.active {
      position: relative;
      background-color: #e1ecff !important;
      color: #3a84ff;
      font-weight: 700;
      border-left: 1px solid #3a84ff !important;
      border-right: 1px solid #3a84ff !important;
      border-top: 1px solid #3a84ff !important;
    }

    /* 选中列 - 数据行左右边框 */
    tbody td.active {
      position: relative;
      border-left: 1px solid #3a84ff !important;
      border-right: 1px solid #3a84ff !important;
    }

    /* 选中列 - 最后一行底部边框 */
    tbody tr:last-child td.active {
      border-bottom: 1px solid #3a84ff !important;
    }
  }

  :deep(.td-resource-col) {
    vertical-align: top;
  }
</style>
