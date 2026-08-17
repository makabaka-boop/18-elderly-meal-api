-- 0002_delivery_batches.sql: iteration 2 delivery batches, batch task details,
-- route nodes and per-person single delivery capacity.

-- Per-delivery capacity for delivery persons (max tasks one delivery may hold).
-- Guarded by an information_schema check so the migration is re-runnable: the
-- ALTER only runs when the column is not already present.
SET @col_exists := (
    SELECT COUNT(*) FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 'delivery_persons' AND column_name = 'max_per_delivery'
);
SET @ddl := IF(@col_exists = 0,
    'ALTER TABLE delivery_persons ADD COLUMN max_per_delivery INT NOT NULL DEFAULT 10 COMMENT ''single delivery task capacity upper bound''',
    'SELECT ''max_per_delivery already exists''');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- A delivery batch groups confirmed delivery tasks for a serve date, meal type
-- and community area so they can be dispatched and completed together.
CREATE TABLE IF NOT EXISTS delivery_batches (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    serve_date DATE NOT NULL,
    meal_type VARCHAR(16) NOT NULL COMMENT 'breakfast|lunch|dinner',
    community_area VARCHAR(64) NOT NULL,
    delivery_person_id BIGINT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'draft' COMMENT 'draft|delivering|finished',
    started_at DATETIME NULL,
    finished_at DATETIME NULL,
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_batch_date_meal_area (serve_date, meal_type, community_area),
    INDEX idx_batch_person (delivery_person_id),
    INDEX idx_batch_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Batch task detail: a confirmed delivery task attached to a batch with a
-- delivery sequence and outcome. A task belongs to at most one valid batch
-- (draft or delivering); once the batch finishes the task is released and may
-- be re-batched, which is why uniqueness is enforced at the application layer
-- against active batches rather than via a hard unique index.
CREATE TABLE IF NOT EXISTS delivery_batch_tasks (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    batch_id BIGINT NOT NULL,
    task_id BIGINT NOT NULL,
    seq INT NOT NULL COMMENT 'delivery order within the batch, starts at 1',
    status VARCHAR(24) NOT NULL DEFAULT 'pending' COMMENT 'pending|signed|rejected|unreachable',
    note VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_batch_task (batch_id, task_id),
    UNIQUE KEY uk_batch_seq (batch_id, seq),
    INDEX idx_btask_task (task_id),
    INDEX idx_btask_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Route nodes describe the ordered stops a delivery person follows for a batch.
-- Sequence numbers must be contiguous starting at 1 and unique within a batch.
CREATE TABLE IF NOT EXISTS delivery_route_nodes (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    batch_id BIGINT NOT NULL,
    seq INT NOT NULL COMMENT 'node order, starts at 1, contiguous, no gaps',
    name VARCHAR(128) NOT NULL,
    address VARCHAR(255) NOT NULL DEFAULT '',
    community_area VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_route_batch_seq (batch_id, seq),
    INDEX idx_route_batch (batch_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
