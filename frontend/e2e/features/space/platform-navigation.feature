@isolated @platform-navigation
Feature: 平台与空间导航
  Background:
    Given 已安装三层页面隔离数据

  Scenario: 无空间上下文时浏览平台模板并选择审计范围
    When 我访问平台首页
    Then 平台入口靠近侧栏顶部
    And 我点击空间导航"模板市场"
    Then 三层市场显示七个模板
    And 平台查询范围为""
    When 我点击空间导航"审计日志"
    Then 平台审计提示选择空间
    When 我选择审计空间"ui-space"
    Then 审计查询仅指向所选空间"ui-space"

  Scenario: 环境筛选和折叠导航
    Given 三层页面视口宽度为 1440
    When 我打开三层环境列表
    Then 平台入口位于折叠按钮上方
    And 我筛选环境名称"staging"
    And 我点击空间导航"配置集"
    And 我点击空间导航"环境"
    Then 环境筛选仍为"staging"
    When 我收起空间导航
    Then 空间导航占用宽度为 60
    And 平台入口位于折叠按钮上方
    And 键盘可从导航进入模板市场

  Scenario: 低窗口可以滚动到平台入口
    Given 三层页面视口宽度为 1440
    When 我打开三层环境列表
    And 我将窗口高度缩小到 360
    And 我点击空间导航"审计日志"
    Then 审计查询仅指向所选空间"ui-space"
