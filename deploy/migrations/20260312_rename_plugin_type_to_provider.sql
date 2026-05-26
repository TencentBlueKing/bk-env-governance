-- Migration: 20260312_rename_plugin_type_to_provider
-- Description: Rename plugin_type column to provider in component_templates and component_instances
-- Feature: 用 provider + component_type 替代 plugin_type 作为唯一标识

-- ============================================================
-- UP Migration
-- ============================================================

-- Rename plugin_type to provider in component_templates
ALTER TABLE component_templates CHANGE COLUMN plugin_type provider VARCHAR(64) DEFAULT NULL COMMENT '组件提供者（system/DBM/Tencent）';

-- Rename plugin_type to provider in component_instances
ALTER TABLE component_instances CHANGE COLUMN plugin_type provider VARCHAR(64) DEFAULT NULL COMMENT '组件提供者（继承自模板）';

-- Migrate existing data: "platform" -> "system"
UPDATE component_templates SET provider = 'system' WHERE provider = 'platform';
UPDATE component_instances SET provider = 'system' WHERE provider = 'platform';

-- ============================================================
-- DOWN Migration (Rollback)
-- ============================================================

-- To rollback, run the following commands:
--
-- UPDATE component_templates SET provider = 'platform' WHERE provider = 'system';
-- UPDATE component_instances SET provider = 'platform' WHERE provider = 'system';
-- ALTER TABLE component_templates CHANGE COLUMN provider plugin_type VARCHAR(64) DEFAULT NULL COMMENT '插件类型';
-- ALTER TABLE component_instances CHANGE COLUMN provider plugin_type VARCHAR(64) DEFAULT NULL COMMENT '插件类型（继承自模板）';
