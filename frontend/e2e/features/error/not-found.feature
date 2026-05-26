Feature: 404 错误页面
  作为平台用户
  当我访问不存在的页面时
  我应该看到友好的 404 错误提示

  Scenario: 访问不存在的页面显示 404
    Given 我在"this-page-does-not-exist"页面
    Then 我应该看到"404"
    And 我应该看到"页面未找到"

  Scenario: 404 页面提供返回首页按钮
    Given 我在"this-page-does-not-exist"页面
    Then 我应该看到"返回首页"按钮

  Scenario: 从 404 页面返回首页
    Given 我在"non-existent-path-xyz"页面
    When 我点击"返回首页"按钮
    Then 页面标题应包含"空间"
