Feature: 环境详情
  作为空间管理员
  我想查看环境的详细信息
  以便了解环境的运行状态和组件配置

  Background:
    Given 系统中存在名为"详情环境空间"的空间
    And 空间"详情环境空间"下存在环境"dev-detail"

  Scenario: 查看环境基本信息
    Given 我在空间"详情环境空间"中环境"dev-detail"的详情页
    Then 我应该看到"dev-detail"

  Scenario: 查看面包屑导航
    Given 我在空间"详情环境空间"中环境"dev-detail"的详情页
    Then 我应该看到面包屑包含"首页"
    And 我应该看到面包屑包含"详情环境空间"

  Scenario: 查看环境操作按钮
    Given 我在空间"详情环境空间"中环境"dev-detail"的详情页
    Then 我应该看到"部署"按钮
    And 我不应该看到"编排"
    And 我应该看到"删除"按钮

  Scenario: 默认显示组件列表标签页
    Given 我在空间"详情环境空间"中环境"dev-detail"的详情页
    Then 环境标签页"组件列表"应处于激活状态

  Scenario: 切换到环境设置标签页
    Given 我在空间"详情环境空间"中环境"dev-detail"的详情页
    When 我点击环境标签页"环境设置"
    Then 环境标签页"环境设置"应处于激活状态
    And 我应该看到"基本信息"
    And 我应该看到"容器项目"

  Scenario: 查看所有标签页选项
    Given 我在空间"详情环境空间"中环境"dev-detail"的详情页
    Then 我应该看到"组件列表"
    And 我应该看到"拓扑"
    And 我应该看到"审计日志"
    And 我应该看到"环境设置"
