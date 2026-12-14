ALTER TABLE transactions ADD COLUMN operation_date DATE;

CREATE INDEX idx_transactions_user_id_operation_date
    ON transactions (user_id, operation_date) WHERE operation_date IS NOT NULL;
