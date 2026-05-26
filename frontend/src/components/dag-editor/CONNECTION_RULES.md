# DAG 编辑器 — 组件端口连线规则

## 概述

DAG 编辑器中，组件节点之间的连线表示**依赖关系**（source 被 target 依赖）。连线经过四层校验才能生效：端口结构 → 类型依赖 → 重复边 → 循环检测。

## 1. 端口结构

每个组件节点有且仅有 **2 个端口**，由 `buildPorts()` 创建（`composables/helpers.ts`）：

| 端口 | 位置 | ID 格式 | magnet | 作用 |
|------|------|---------|--------|------|
| `in` | 左侧 | `{nodeId}-in` | `passive`（只接受连入） | 连线的**目标端** |
| `out` | 右侧 | `{nodeId}-out` | `true`（可拖拽发起连线） | 连线的**源端** |

- 连线方向固定为：**源节点 `out`（右侧） → 目标节点 `in`（左侧）**
- 只读模式下 `out` 端口也变为 `passive`，禁止发起连线

## 2. 连线校验

类型约束校验已移除，`validateConnection()` 始终放行所有连线。

### 校验流程

| 检查项 | 行为 |
|--------|------|
| 只读模式 | 禁止连线 |
| 重复边 | 同一对节点不允许重复连线 |
| 循环依赖 | 不允许形成环路 |

> 注：组件类型依赖约束（`componentTypeDependencies`）已被移除，不再限制组件之间的连线类型。

## 3. 重复边检查

边的 ID 格式为 `{sourceId}-{targetId}`，同一对节点之间**不允许重复连线**：

```
ctx.edges.value.some(item => item.id === nextEdge.id)
```

## 4. 循环依赖检测

由 `detectCycle()`（`utils/dag/cycleDetection.ts`）实现，使用 **DFS 三色标记法**：

- White（未访问）→ Gray（正在访问）→ Black（已完成）
- 将新边临时加入邻接表后做完整图遍历
- 若检测到 Gray→Gray 的回边，说明存在环 → **拒绝连线**

## 5. 完整连线流程

```
用户拖拽连线（out → in）
  │
  ├─ ① 只读检查 → 只读模式则移除边，终止
  │
  ├─ ② 重复边检查 → 已存在则静默忽略
  │
  ├─ ③ detectCycle 环检测
  │     → 有环则移除边 + 提示错误
  │
  └─ ④ 全部通过
        ├─ 写入 edges 数据
        ├─ 渲染到画布（X6 addEdge）
        ├─ 标记 isDirty
        └─ 触发 cache:schedule 和 edge:created 事件
```

## 6. 边的类型与样式

| 依赖类型 | `dependencyType` | 线条样式 | 颜色 |
|----------|-----------------|----------|------|
| 必需依赖 | `required` | 实线 | 蓝色 `#3A84FF` |
| 可选依赖 | `optional` | 虚线 `6 4` | 灰色 `#979BA5` |

两种类型的边末端都带经典箭头（`targetMarker: classic`）。

## 7. 相关源文件

| 文件 | 职责 |
|------|------|
| `composables/useDagEdges.ts` | 连线操作入口（添加、删除、验证、事件处理） |
| `composables/helpers.ts` | 端口构建、边属性、工具函数 |
| `utils/dag/dependencyValidation.ts` | 类型依赖校验、缺失依赖检测、自动依赖规划 |
| `utils/dag/cycleDetection.ts` | DFS 三色法循环检测 |
| `types.ts` | `DagEdge`、`DagNode`、`ComponentTemplate` 等类型定义 |
