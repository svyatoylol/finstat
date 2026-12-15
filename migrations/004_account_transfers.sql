CREATE TABLE account_transfers (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    from_account_id BIGINT,
    to_account_id BIGINT,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    transfer_date DATE NOT NULL,
    idempotency_key VARCHAR(128),
    UNIQUE (user_id, idempotency_key),
    FOREIGN KEY (user_id, from_account_id) REFERENCES capital_items (user_id, id),
    FOREIGN KEY (user_id, to_account_id) REFERENCES capital_items (user_id, id),
    CHECK (from_account_id IS DISTINCT FROM to_account_id)
);
