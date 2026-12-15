ALTER TABLE account_transfers
    ADD UNIQUE (user_id, id);

DROP INDEX idx_account_transfers_user_id_id;

ALTER TABLE account_transfers
    ADD COLUMN reversal_of_id BIGINT,
    ADD UNIQUE (reversal_of_id),
    ADD FOREIGN KEY (user_id, reversal_of_id) REFERENCES account_transfers (user_id, id),
    ADD CHECK (reversal_of_id <> id);
