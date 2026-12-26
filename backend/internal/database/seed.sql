-- IDs 1–12 are hand-authored examples. The remaining rows provide volume.
-- All destinations are synthetic. Consent is independent of address availability.
WITH samples (id, first_name, city, sms, email) AS (
    VALUES
        (1,  'Çağrı',   'İstanbul', true,  true),
        (2,  'İpek',    'İstanbul', true,  false),
        (3,  'Özgür',   'İstanbul', false, true),
        (4,  'Şule',    'İstanbul', false, false),
        (5,  'Ece',     'İstanbul', true,  true),
        (6,  'Ali',     'İstanbul', true,  true),
        (7,  'Esra',    'İstanbul', true,  true),
        (8,  'Bora',    'İstanbul', true,  true),
        (9,  'Gül',     'İstanbul', true,  true),
        (10, 'Can',     'Ankara',   true,  true),
        (11, 'Deniz',   'İstanbul', true,  true),
        (12, 'Abdülkadir', 'İstanbul', true, true)
), audience AS (
    SELECT * FROM samples
    UNION ALL
    SELECT n,
           (ARRAY['Zeynep','Mehmet','Burcu','Uğur','Işıl','Oğuz','Ayşe'])[1 + n % 7],
           (ARRAY['İstanbul','Ankara','İzmir','Bursa','Antalya'])[1 + n % 5],
           (n / 7) % 3 <> 0, (n / 11) % 4 <> 0
    FROM generate_series(13, 3000) AS n
)
INSERT INTO users (id, first_name, city, phone, email, sms_opt_in, email_opt_in)
SELECT id, first_name, city,
       CASE WHEN id <> 12 THEN 'mock-sms-' || id END,
       'user-' || id || '@example.invalid', sms, email
FROM audience;

-- CURRENT_TIMESTAMP is the transaction start, also recorded in seed_runs.
-- Elapsed hours keep boundary cases independent of daylight saving changes.
WITH samples (id, event_type, days_ago) AS (
    VALUES
        (1, 'view_product', 11), (1, 'add_to_cart', 10), (1, 'add_to_cart', 3),
        (2, 'add_to_cart', 5), (3, 'add_to_cart', 5), (4, 'add_to_cart', 5),
        (5, 'add_to_cart', 20), (5, 'purchase', 5),
        (6, 'purchase', 15), (6, 'add_to_cart', 3),
        (7, 'add_to_cart', 31), (8, 'add_to_cart', 30),
        (9, 'purchase', 60), (9, 'add_to_cart', 10),
        (10, 'add_to_cart', 5), (12, 'add_to_cart', 5)
), history AS (
    SELECT * FROM samples
    UNION ALL
    SELECT n, 'view_product', 3 + n % 59 FROM generate_series(13, 3000) AS n
    UNION ALL
    SELECT n, 'add_to_cart', 2 + n % 59 FROM generate_series(13, 3000) AS n WHERE n % 2 = 0
    UNION ALL
    SELECT n, 'purchase', 1 + n % 59 FROM generate_series(13, 3000) AS n WHERE n % 6 = 0
)
INSERT INTO user_events (user_id, event_type, occurred_at)
SELECT id, event_type, CURRENT_TIMESTAMP - days_ago * interval '24 hours'
FROM history;
