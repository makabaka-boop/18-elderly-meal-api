-- 0002_subsidy.sql: meal subsidy account module (iteration 3)

-- Price per portion in cents on menus, used to compute order amounts.
ALTER TABLE menus ADD COLUMN unit_price INT NOT NULL DEFAULT 0 COMMENT 'price per portion in cents';

-- Amount fields on orders, all in cents (no floating point).
ALTER TABLE orders ADD COLUMN unit_price INT NOT NULL DEFAULT 0 COMMENT 'snapshot of menu unit price in cents';
ALTER TABLE orders ADD COLUMN original_amount INT NOT NULL DEFAULT 0 COMMENT 'order original amount in cents';
ALTER TABLE orders ADD COLUMN subsidy_amount INT NOT NULL DEFAULT 0 COMMENT 'subsidy deduction amount in cents';
ALTER TABLE orders ADD COLUMN payable_amount INT NOT NULL DEFAULT 0 COMMENT 'payable amount in cents (original - subsidy)';
ALTER TABLE orders ADD COLUMN subsidy_account_id BIGINT NOT NULL DEFAULT 0 COMMENT 'subsidy account used, 0 if none';
ALTER TABLE orders ADD COLUMN subsidy_txn_id BIGINT NOT NULL DEFAULT 0 COMMENT 'freeze txn id, 0 if none';
ALTER TABLE orders ADD INDEX idx_orders_account (subsidy_account_id);

-- Subsidy rules: per community area + dietary tag, deduction per portion and monthly cap.
CREATE TABLE IF NOT EXISTS subsidy_rules (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    community_area VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'empty matches all areas',
    tag_id BIGINT NOT NULL DEFAULT 0 COMMENT '0 matches all tags / no-tag elders',
    deduction_per_portion INT NOT NULL COMMENT 'deduction per portion in cents',
    monthly_cap INT NOT NULL COMMENT 'monthly cap per elder in cents',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '1=enabled, 2=disabled',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_subsidy_rule_area_tag (community_area, tag_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Elder monthly subsidy accounts: one active per elder per month.
CREATE TABLE IF NOT EXISTS subsidy_accounts (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    elder_id BIGINT NOT NULL,
    month VARCHAR(7) NOT NULL COMMENT 'YYYY-MM',
    total_amount INT NOT NULL COMMENT 'monthly quota in cents',
    used_amount INT NOT NULL DEFAULT 0 COMMENT 'actually used (signed) in cents',
    frozen_amount INT NOT NULL DEFAULT 0 COMMENT 'frozen by confirmed orders in cents',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '1=active, 2=frozen',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_elder_month (elder_id, month),
    INDEX idx_subsidy_account_month (month),
    INDEX idx_subsidy_account_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Subsidy transactions (流水): every quota change is recorded.
-- amount is in cents; sign and meaning depend on type:
--   open     +quota       (remaining 0 -> quota)
--   adjust   +delta/-delta (manual quota change)
--   freeze   -F           (remaining decreases by F)
--   release  +F           (frozen restored to remaining)
--   use      +F           (frozen converted to used, remaining unchanged)
-- balance_after is the remaining spendable quota (total - used - frozen) snapshot.
CREATE TABLE IF NOT EXISTS subsidy_txns (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    account_id BIGINT NOT NULL,
    elder_id BIGINT NOT NULL,
    month VARCHAR(7) NOT NULL,
    type VARCHAR(24) NOT NULL COMMENT 'open|adjust|freeze|release|use',
    amount INT NOT NULL COMMENT 'operation amount in cents, signed per type',
    balance_after INT NOT NULL COMMENT 'remaining quota snapshot after txn',
    order_id BIGINT NOT NULL DEFAULT 0,
    note VARCHAR(255) NOT NULL DEFAULT '',
    operator VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_subsidy_txn_account (account_id, created_at),
    INDEX idx_subsidy_txn_elder_month (elder_id, month),
    INDEX idx_subsidy_txn_type (type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
