CREATE TABLE capital_items (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('bank', 'cash', 'savings', 'investment', 'deposit')),
    name TEXT NOT NULL,
    amount NUMERIC(33, 2) NOT NULL,
    annual_rate NUMERIC(5, 2),
    started_on DATE,
    matures_on DATE,
    source_account_id BIGINT,
    funded_from_default BOOLEAN NOT NULL DEFAULT FALSE,
    closed_on DATE,
    destination_account_id BIGINT,
    payout NUMERIC(33, 2),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, source_account_id) REFERENCES capital_items (user_id, id),
    FOREIGN KEY (user_id, destination_account_id) REFERENCES capital_items (user_id, id),
    CHECK ((kind = 'deposit') = (annual_rate IS NOT NULL AND started_on IS NOT NULL)),
    CHECK (matures_on IS NULL OR matures_on > started_on),
    CHECK ((closed_on IS NULL) = (payout IS NULL))
);

ALTER TABLE transactions ADD COLUMN account_id BIGINT,
    ADD FOREIGN KEY (user_id, account_id) REFERENCES capital_items (user_id, id);

CREATE INDEX idx_transactions_user_account ON transactions (user_id, account_id);
