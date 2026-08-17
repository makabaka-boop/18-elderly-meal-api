-- 0002_meal_plans.sql: recurring meal plans, plan meals and generation logs (iteration 1)

CREATE TABLE IF NOT EXISTS meal_plans (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    elder_id BIGINT NOT NULL,
    effective_date DATE NOT NULL,
    end_date DATE NOT NULL,
    weekdays VARCHAR(20) NOT NULL COMMENT 'comma-separated ISO weekdays 1=Mon..7=Sun',
    default_note VARCHAR(255) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'active' COMMENT 'active|paused',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    archived_at DATETIME NULL,
    INDEX idx_plans_elder (elder_id),
    INDEX idx_plans_status (status),
    INDEX idx_plans_dates (effective_date, end_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS plan_meals (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    plan_id BIGINT NOT NULL,
    meal_type VARCHAR(16) NOT NULL COMMENT 'breakfast|lunch|dinner',
    portions INT NOT NULL,
    note VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_plan_meals_plan (plan_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS generation_logs (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    batch_id VARCHAR(64) NOT NULL,
    plan_id BIGINT NOT NULL,
    serve_date DATE NOT NULL,
    meal_type VARCHAR(16) NOT NULL,
    result VARCHAR(16) NOT NULL COMMENT 'success|skipped|failed',
    reason VARCHAR(255) NOT NULL DEFAULT '',
    order_id BIGINT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_plan_date_meal (plan_id, serve_date, meal_type),
    INDEX idx_genlogs_batch (batch_id),
    INDEX idx_genlogs_date (serve_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
