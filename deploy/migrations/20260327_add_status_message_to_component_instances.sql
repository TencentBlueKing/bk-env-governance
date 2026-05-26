-- Migration: Add status_message column to component_instances
-- Change: component-status-message
-- Date: 2026-03-27

ALTER TABLE component_instances
    ADD COLUMN status_message TEXT DEFAULT NULL COMMENT '状态描述（失败时记录错误原因，成功时清空）'
    AFTER status;
