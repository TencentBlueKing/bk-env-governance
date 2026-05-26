Feature: 全局导航
  作为平台用户
  我想通过顶部导航快速访问各功能模块
  以便高效地管理环境资源

  Scenario: 查看顶部导航栏
    Given 我在"spaces"页面
    Then 我应该看到"蓝鲸环境治理平台"

  Scenario: 从空间列表导航到组件市场
    Given 我在"spaces"页面
    When 我点击导航菜单"组件市场"
    Then 页面标题应包含"组件市场"

  Scenario: 从空间列表导航到审计日志
    Given 我在"spaces"页面
    When 我点击导航菜单"审计日志"
    Then 页面标题应包含"审计日志"

  Scenario: 根路径重定向到空间列表
    Given 我在""页面
    Then 页面标题应包含"空间"

  Scenario: 旧路径兼容性重定向
    Given 我在"operation-logs"页面
    Then 页面标题应包含"审计日志"

  Scenario: 创建空间后导航栏下拉框显示该空间
    Given 系统中存在名为"导航下拉测试空间"的空间
    And 我在空间"导航下拉测试空间"的详情页
    Then 空间选择器在非空间列表页应显示
    When 我点击导航栏空间下拉框
    Then 空间下拉列表中应该显示"导航下拉测试空间"
