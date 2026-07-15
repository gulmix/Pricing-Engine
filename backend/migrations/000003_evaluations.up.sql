CREATE TABLE evaluations (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID REFERENCES users(id) ON DELETE SET NULL,
    price_list_id UUID NOT NULL REFERENCES price_lists(id) ON DELETE CASCADE,
    sku           TEXT NOT NULL,
    base_price    NUMERIC(18, 4) NOT NULL,
    final_price   NUMERIC(18, 4) NOT NULL,
    currency      CHAR(3) NOT NULL,
    applied_rules JSONB NOT NULL DEFAULT '[]'::jsonb,
    cache_hit     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_evaluations_created_at ON evaluations(created_at DESC);
CREATE INDEX idx_evaluations_sku ON evaluations(sku);