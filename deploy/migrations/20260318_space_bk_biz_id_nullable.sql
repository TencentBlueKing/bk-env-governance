-- Migration: Make bk_biz_id nullable and replace unique index with regular index
-- Change: space-biz-id-remove-unique-index
-- Date: 2026-03-18

-- Step 1: Drop the unique index (if exists)
ALTER TABLE spaces DROP INDEX IF EXISTS uk_bk_biz_id;

-- Step 2: Modify column to allow NULL
ALTER TABLE spaces MODIFY COLUMN bk_biz_id INT DEFAULT NULL COMMENT '蓝鲸 CMDB 业务 ID，可选绑定';

-- Step 3: Add regular index for query performance
ALTER TABLE spaces ADD INDEX idx_bk_biz_id (bk_biz_id);

-- Note: Existing rows with bk_biz_id = 0 should be updated to NULL if they represent unbound spaces
-- UPDATE spaces SET bk_biz_id = NULL WHERE bk_biz_id = 0;
