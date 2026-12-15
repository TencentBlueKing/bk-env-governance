Feature: 创建环境
  作为空间管理员
  我想在空间中创建新环境
  以便部署和管理应用组件

  Background:
    Given 系统中存在名为"环境测试空间"的空间

  Scenario: 从空间详情页进入创建环境
    Given 我在空间"环境测试空间"的详情页
    When 我点击"创建环境"按钮
    Then 页面标题应包含"创建环境"
    And 我应该看到"环境名称"

  Scenario: 填写环境基本信息
    Given 我在空间"环境测试空间"的创建环境页面
    When 我填写环境名称为"dev-e2e-01"
    And 我填写环境显示名称为"E2E测试环境"
    Then 环境名称输入框应包含"dev-e2e-01"

  Scenario: 创建环境页面显示步骤向导
    Given 我在空间"环境测试空间"的创建环境页面
    Then 我应该看到"环境名称"
    And 我应该看到"显示名称"

  Scenario: 填写基本信息后进入下一步
    Given 我在空间"环境测试空间"的创建环境页面
    When 我填写环境名称为"step-test-env"
    And 我填写环境显示名称为"步骤测试环境"
    And 我点击"下一步"按钮
    Then 我应该看到"容器项目来源"
    And 我不应该看到"保存画布"
    When 我点击"创建环境"按钮
    Then 当前路径应匹配"^/spaces/[^/]+/envs/[^/]+/components$"
