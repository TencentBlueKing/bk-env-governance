Feature: 顶部空间选择器显示逻辑
  作为平台用户
  我希望顶部空间选择器在不同页面呈现一致
  以便避免导航语义混乱

  Scenario: 空间列表页隐藏空间选择器
    Given 我在"spaces"页面
    Then 空间选择器在空间列表页不应显示

  Scenario: 非空间列表页显示空间选择器
    Given 我在"component-market"页面
    Then 空间选择器在非空间列表页应显示
