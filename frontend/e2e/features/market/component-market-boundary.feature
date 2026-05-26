Feature: 组件市场边界行为
  作为平台用户
  我希望组件添加流程对关键输入进行校验且详情页返回路径正确
  以便避免误创建和导航中断

  Scenario: 组件详情页可返回组件市场
    Given 我在组件"tpl-mysql"的详情页
    When 我点击组件详情页返回按钮
    Then 当前路径应匹配"^/component-market$"
