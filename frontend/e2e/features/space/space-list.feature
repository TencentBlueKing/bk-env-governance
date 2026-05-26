Feature: 空间列表管理
  作为平台用户
  我想管理我的工作空间
  以便组织和隔离不同项目的环境

  Scenario: 空数据库时显示空状态
    Given 我在"spaces"页面
    Then 页面标题应包含"空间"

  Scenario: 查看门户统计卡片
    Given 系统中存在名为"统计测试空间"的空间
    And 我在"spaces"页面
    Then 我应该看到"总空间数"
    And 我应该看到"总环境数"
    And 我应该看到"资源总使用率"
    And 我应该看到"健康度分布"

  Scenario: 创建第一个空间
    Given 我在"spaces"页面
    When 我点击"创建空间"按钮
    And 我填写空间名称为"test-space"
    And 我填写空间描述为"用于自动化测试"
    And 我点击"确定"按钮
    Then 我应该看到"test-space"

  Scenario: 创建空间时名称不能为空
    Given 我在"spaces"页面
    When 我点击"创建空间"按钮
    And 我点击"确定"按钮
    Then 创建空间对话框仍然可见

  Scenario: 搜索已有空间
    Given 系统中存在名为"生产空间"的空间
    And 系统中存在名为"开发空间"的空间
    And 我在"spaces"页面
    When 我在搜索框中输入"生产"
    Then 我应该看到"生产空间"

  Scenario: 搜索无结果时显示空状态
    Given 系统中存在名为"搜索空间"的空间
    And 我在"spaces"页面
    When 我在搜索框中输入"不存在的空间xyz"
    Then 我应该看到"没有找到匹配的空间"

  Scenario: 进入空间详情
    Given 系统中存在名为"详情测试空间"的空间
    And 我在"spaces"页面
    When 我点击空间卡片"详情测试空间"
    Then 页面标题应包含"空间详情"

  Scenario: 空间卡片展示基本信息
    Given 系统中存在名为"卡片测试空间"的空间
    And 我在"spaces"页面
    Then 空间卡片"卡片测试空间"应展示环境数量
    And 空间卡片"卡片测试空间"应展示资源使用率
