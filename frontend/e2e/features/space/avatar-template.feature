Feature: Avatar 环境模板
  Scenario: 从共享列表新建、编辑和实例化 Avatar 模板
    Given 我打开有独立测试数据的 Avatar 环境模板页
    When 我填写并保存 Avatar 模板
    Then Avatar 新模板出现在共享列表
    When 我打开新模板的 Avatar 编辑表单并重命名
    Then Avatar 模板通过 SaaS 更新并刷新共享列表
    When 我从已编辑的模板创建环境并覆盖多行文件参数
    Then 平台预检及创建请求均保留完整多行正文

  Scenario: 不兼容模板可切换到同一模板的默认 YAML 编辑器
    Given 我打开有独立测试数据的 Avatar 环境模板页
    When 我打开旧模板的 Avatar 编辑表单
    Then Avatar 表单提示不兼容配置且无法保存
    When 我切换到默认 YAML 表单
    Then 默认 YAML 表单保留了旧模板原文
