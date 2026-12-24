-- dbench:query
SELECT i, qty FROM dbench_c_stock WHERE w = 1 AND i = 1
-- dbench:query
SELECT COUNT(*) FROM dbench_c_pending WHERE w = 1
