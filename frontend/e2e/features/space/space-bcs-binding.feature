Feature: 创建空间时指定容器项目
  作为平台用户
  我想在创建空间时选择是否关联 BCS 容器项目
  以便后续在该空间的环境中引用容器资源

  Background:
    Given 我在"spaces"页面
    When 我点击"创建空间"按钮

  Scenario: 默认不指定容器项目
    Then 我应该看到"容器项目来源"
    And 我应该看到"不指定"
    And 我应该看到"绑定已有项目"
    And 我应该看到"新建"
    And 容器项目选择器不应可见

  Scenario: 选择绑定已有项目后展示容器项目选择器
    When 我选择容器项目来源"绑定已有项目"
    Then 容器项目选择器应可见

  Scenario: 切回不指定后隐藏容器项目选择器
    When 我选择容器项目来源"绑定已有项目"
    And 我选择容器项目来源"不指定"
    Then 容器项目选择器不应可见

  Scenario: 选择新建时提示按空间名称生成的项目标识
    When 我填写空间名称为"bcs-demo"
    And 我选择容器项目来源"新建"
    Then 我应该看到"bkenv-bcs-demo"

  Scenario: 创建空间表单展示管理员并预填创建者
    Then 我应该看到"管理员"
