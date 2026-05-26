Feature: 组件详情
  作为平台用户
  我想查看组件模板的详细信息
  以便了解输入输出参数后决定是否使用该组件

  Scenario: 从组件市场点击卡片跳转到详情页
    Given 我在"component-market"页面
    When 我点击第一个组件卡片
    Then 页面 URL 应包含"component-market/"

  Scenario: 详情页展示组件基本信息
    Given 我在组件"tpl-mysql"的详情页
    Then 我应该看到"MySQL"
    And 我应该看到"v1.0.0"
    And 我应该看到"中间件"

  Scenario: 详情页展示输入参数表
    Given 我在组件"tpl-mysql"的详情页
    Then 我应该看到"输入参数"
    And 我应该看到"数据库版本"
    And 我应该看到"数据库名称"
    And 我应该看到"用户名"

  Scenario: 详情页展示输出参数表
    Given 我在组件"tpl-mysql"的详情页
    Then 我应该看到"输出参数"
    And 我应该看到"连接地址"

  Scenario: 详情页展示依赖信息
    Given 我在组件"tpl-mysql"的详情页
    Then 我应该看到"bcs-cluster"

  Scenario: 详情页展示标签
    Given 我在组件"tpl-mysql"的详情页
    Then 我应该看到"数据库"
    And 我应该看到"关系型"

  Scenario: 不存在的组件展示404
    Given 我在组件"tpl-nonexistent"的详情页
    Then 我应该看到"组件不存在"
