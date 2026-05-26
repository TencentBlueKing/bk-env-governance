-- Migration: 20260208_add_config_draft_fields
-- Description: Add config draft (pending changes) fields to component_instances table
-- Feature: 后端配置草稿存储方案

-- ============================================================
-- UP Migration
-- ============================================================

-- Add draft config and pending change tracking fields
ALTER TABLE component_instances 
ADD COLUMN desired_config JSON DEFAULT NULL COMMENT '期望配置（待部署草稿）' AFTER input_config,
ADD COLUMN has_pending_changes TINYINT(1) NOT NULL DEFAULT 0 COMMENT '是否有待部署变更' AFTER desired_config,
ADD COLUMN pending_change_type VARCHAR(32) DEFAULT NULL COMMENT '变更类型：config_update/add/remove' AFTER has_pending_changes,
ADD COLUMN last_edited_at DATETIME DEFAULT NULL COMMENT '最后编辑时间' AFTER pending_change_type,
ADD COLUMN last_edited_by VARCHAR(64) DEFAULT NULL COMMENT '最后编辑人' AFTER last_edited_at;

-- Create index for efficient pending changes query
CREATE INDEX idx_env_pending ON component_instances(environment_id, has_pending_changes);

-- Create index for space-level pending changes query
CREATE INDEX idx_space_pending ON component_instances(space_id, has_pending_changes);

-- ============================================================
-- DOWN Migration (Rollback)
-- ============================================================

-- To rollback, run the following commands:
-- 
-- DROP INDEX idx_space_pending ON component_instances;
-- DROP INDEX idx_env_pending ON component_instances;
-- ALTER TABLE component_instances 
-- DROP COLUMN desired_config,
-- DROP COLUMN has_pending_changes,
-- DROP COLUMN pending_change_type,
-- DROP COLUMN last_edited_at,
-- DROP COLUMN last_edited_by;
