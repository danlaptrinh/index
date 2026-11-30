-- PostgreSQL 13+ provides gen_random_uuid() natively without pgcrypto.

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    phone TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'customer',
    balance BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_code TEXT NOT NULL UNIQUE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL,
    product_name TEXT NOT NULL,
    category_type INT NOT NULL,
    category_name TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL DEFAULT '',
    unit TEXT NOT NULL DEFAULT '',
    period TEXT NOT NULL DEFAULT '1',
    quantity INT NOT NULL CHECK (quantity > 0),
    unit_price BIGINT NOT NULL,
    cost_price BIGINT NOT NULL,
    total_amount BIGINT NOT NULL,
    status TEXT NOT NULL,
    fulfillment_mode TEXT NOT NULL,
    proxy_credentials JSONB NOT NULL DEFAULT '[]'::jsonb,
    upstream_response JSONB,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS wallet_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tx_code TEXT NOT NULL UNIQUE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    amount BIGINT NOT NULL,
    balance_before BIGINT NOT NULL,
    balance_after BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'completed',
    description TEXT NOT NULL DEFAULT '',
    ref_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_orders_user_created ON orders (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_wallet_tx_user_created ON wallet_transactions (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS indexer_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    campaign_name TEXT NOT NULL,
    n_days INT NOT NULL DEFAULT 1,
    link_count INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'submitted',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_indexer_logs_user_created ON indexer_logs (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS app_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS instant_indexer_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'normal',
    urls_submitted INT NOT NULL DEFAULT 0,
    credit_per_url INT NOT NULL DEFAULT 1,
    credits_used INT NOT NULL DEFAULT 0,
    credits_remaining BIGINT NOT NULL DEFAULT 0,
    urls JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_instant_indexer_logs_user_created ON instant_indexer_logs (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS indexnow_sites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    host TEXT NOT NULL,
    api_key TEXT NOT NULL,
    key_location TEXT NOT NULL DEFAULT '',
    verified BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, host)
);

CREATE TABLE IF NOT EXISTS indexnow_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    host TEXT NOT NULL,
    endpoint TEXT NOT NULL,
    url_count INT NOT NULL DEFAULT 0,
    http_status INT NOT NULL DEFAULT 200,
    message TEXT NOT NULL DEFAULT '',
    urls JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_indexnow_logs_user_created ON indexnow_logs (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS google_service_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label TEXT NOT NULL DEFAULT '',
    client_email TEXT NOT NULL,
    project_id TEXT NOT NULL DEFAULT '',
    encrypted_json TEXT NOT NULL,
    daily_limit INT NOT NULL DEFAULT 200,
    used_today INT NOT NULL DEFAULT 0,
    quota_date DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, client_email)
);

CREATE TABLE IF NOT EXISTS google_indexing_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_email TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL,
    action_type TEXT NOT NULL DEFAULT 'URL_UPDATED',
    http_status INT NOT NULL DEFAULT 200,
    message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_google_indexing_logs_user_created ON google_indexing_logs (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS index_queue_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    target_url TEXT NOT NULL,
    options JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INT NOT NULL DEFAULT 0,
    last_http_status INT NOT NULL DEFAULT 0,
    last_message TEXT NOT NULL DEFAULT '',
    next_run_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_index_queue_status_run ON index_queue_jobs (status, next_run_at);
CREATE INDEX IF NOT EXISTS idx_index_queue_user_created ON index_queue_jobs (user_id, created_at DESC);
