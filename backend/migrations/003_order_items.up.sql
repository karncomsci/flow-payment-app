CREATE TABLE IF NOT EXISTS order_items (
    id BIGSERIAL PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    sku_id TEXT NOT NULL REFERENCES catalog_skus(id),
    item_name TEXT NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity >= 1 AND quantity <= 99),
    unit_amount_minor BIGINT NOT NULL CHECK (unit_amount_minor >= 1000 AND unit_amount_minor <= 19900),
    line_amount_minor BIGINT NOT NULL CHECK (line_amount_minor >= 1000 AND line_amount_minor <= 99999900),
    currency TEXT NOT NULL DEFAULT 'thb' CHECK (currency = 'thb'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (order_id, sku_id)
);

CREATE INDEX IF NOT EXISTS idx_order_items_order
    ON order_items (order_id, id);

INSERT INTO order_items (order_id, sku_id, item_name, quantity, unit_amount_minor, line_amount_minor, currency)
SELECT o.id, o.sku_id, o.item_name, 1, o.amount_minor, o.amount_minor, o.currency
FROM orders o
WHERE NOT EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id = o.id);
