Feature: 组件市场
  作为平台用户
  我想浏览和搜索可用的组件模板
  以便选择合适的组件添加到环境中

  Scenario: 浏览组件市场页面
    Given 我在"component-market"页面
    Then 页面标题应包含"组件市场"
    And 我应该看到"组件市场"

  Scenario: 查看组件分类侧边栏
    Given 我在"component-market"页面
    Then 我应该看到组件分类列表

  Scenario: 搜索组件
    Given 我在"component-market"页面
    When 我在搜索框中输入"MySQL"
    Then 搜索结果区域应该可见

  Scenario: 组件市场展示组件卡片区域
    Given 我在"component-market"页面
    Then 搜索结果区域应该可见

  Scenario: 组件市场展示排序选项
    Given 我在"component-market"页面
    Then 我应该看到排序选项区域

  Scenario: 加载 seed 组件模板
    Given 我在"component-market"页面
    Then 我应该看到"BCS 集群"
    And 我应该看到"MySQL"
    And 我应该看到"Etcd"

  Scenario: 分类过滤 - 数据库
    Given 我在"component-market"页面
    When 我点击分类"数据库"
    Then 我应该看到"MySQL"
    And 我不应该看到"BCS 集群"

  Scenario: 分类过滤 - 基础支撑
    Given 我在"component-market"页面
    When 我点击分类"基础支撑"
    Then 我应该看到"BCS 集群"
    And 我不应该看到"MySQL"

  Scenario: 关键词搜索过滤
    Given 我在"component-market"页面
    When 我在搜索框中输入"etcd"
    Then 我应该看到"Etcd"

  Scenario: 组件卡片展示依赖信息
    Given 我在"component-market"页面
    Then MySQL 卡片应展示依赖标签"bcs-cluster"

  Scenario: 无依赖组件展示空依赖
    Given 我在"component-market"页面
    Then "BCS 集群" 卡片应展示依赖为空

  Scenario: 组件卡片不展示操作按钮
    Given 我在"component-market"页面
    Then 组件卡片不应展示操作按钮
