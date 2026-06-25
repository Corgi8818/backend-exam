-- 帳戶表
-- balance 使用 NUMERIC 精確表示金額，CHECK (balance >= 0) 作為金額不為負的最後防線。
CREATE TABLE IF NOT EXISTS accounts (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT           NOT NULL,
    balance    NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    created_at TIMESTAMPTZ    NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ    NOT NULL DEFAULT now()
);

-- 轉帳紀錄表（稽核用途）
CREATE TABLE IF NOT EXISTS transfers (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_id    UUID           NOT NULL REFERENCES accounts (id),
    to_id      UUID           NOT NULL REFERENCES accounts (id),
    amount     NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ    NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_transfers_from_id ON transfers (from_id);
CREATE INDEX IF NOT EXISTS idx_transfers_to_id ON transfers (to_id);
