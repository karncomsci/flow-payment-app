INSERT INTO catalog_skus (id, name, category, description, amount_minor, currency, is_active)
VALUES (
    'sku_demo_thb_19900',
    'Pro Checkout Starter Kit',
    'Digital Tools',
    'Flagship server-priced THB sample item for Guest Card Checkout verification.',
    19900,
    'thb',
    TRUE
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO catalog_skus (id, name, category, description, amount_minor, currency, is_active)
SELECT
    format('sku_demo_thb_%03s', gs),
    format(
        '%s %s #%s',
        (ARRAY['Essential', 'Studio', 'Compact', 'Express', 'Creator', 'Pro'])[((gs - 1) % 6) + 1],
        (ARRAY['Digital Tool', 'Lab Kit', 'Design Template', 'Study Voucher'])[((gs - 1) % 4) + 1],
        lpad(gs::text, 3, '0')
    ),
    (ARRAY['Digital Tools', 'Lab Kits', 'Templates', 'Vouchers'])[((gs - 1) % 4) + 1],
    format(
        'Server-priced sample catalog item #%s in %s priced in Thai Baht (THB).',
        lpad(gs::text, 3, '0'),
        (ARRAY['Digital Tools', 'Lab Kits', 'Templates', 'Vouchers'])[((gs - 1) % 4) + 1]
    ),
    LEAST(19900, 1000 + ((gs - 1) * 160)),
    'thb',
    TRUE
FROM generate_series(1, 119) AS gs
ON CONFLICT (id) DO NOTHING;
