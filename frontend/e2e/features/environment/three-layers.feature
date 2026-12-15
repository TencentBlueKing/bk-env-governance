@three-layers @isolated
Feature: 三层实例浏览
  作为环境管理员
  我希望按资源、组件、应用查看实例与模板
  并保留真实运行状态及配置变更

  Background:
    Given 已安装三层页面隔离数据

  Scenario: 环境列表统计与默认详情入口
    When 我打开三层环境列表
    Then 三层环境列表展示完整实例总数和创建时间
    When 我进入三层生产环境
    Then 三层详情默认显示组件列表

  Scenario: 模板市场筛选取交集
    When 我打开三层模板市场
    Then 三层市场显示七个模板
    When 我筛选三层市场中的应用
    Then 三层市场只显示两个应用模板
    When 我搜索三层市场模板 "binary_app"
    Then 三层市场仅显示二进制应用

  Scenario: 运行状态和配置草稿独立
    When 我打开三层详情实例列表
    When 我筛选三层详情中的应用
    Then 三层详情保留失败和修改草稿

  Scenario: 拓扑保留七条直接关系
    When 我打开三层拓扑
    Then 三层拓扑展示七个实例七条引用
    When 我选中三层拓扑的二进制应用
    Then 三层拓扑仅选中自身且支持缩放重置

  Scenario: 实例加载失败与空结果区分
    Given 三层实例接口暂时失败
    When 我打开三层详情实例列表
    Then 三层实例列表显示重试而不是空环境
    When 三层实例接口恢复后我重试
    Then 三层详情展示完整七个实例

  Scenario: 搜索无结果可以清空筛选
    When 我打开三层模板市场
    When 我搜索三层市场模板 "missing-template"
    Then 三层市场显示无结果并支持清空筛选

  Scenario Outline: 不同视口可浏览三层页面
    Given 三层页面视口宽度为 <width>
    When 我依次浏览三层四个页面
    Then 三层页面内容可见且无页面级横向溢出

    Examples:
      | width |
      | 1440  |
      | 1280  |
      | 1024  |
      | 390   |
