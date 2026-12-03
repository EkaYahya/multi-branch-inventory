INSERT INTO locations (id, code, name, kind) VALUES
    (1, 'GUD-PST', 'Gudang Pusat', 'warehouse'),
    (2, 'CBG-JKT', 'Cabang Jakarta', 'branch'),
    (3, 'CBG-BDG', 'Cabang Bandung', 'branch');

INSERT INTO users (id, name, email, password_hash, role, location_id) VALUES
    (1, 'Raka Pratama', 'gudang@demo.local', '+wP4rwsKr9WSSzaGvzSiFg==:5d0fMckoxqOaHi11jiUojN3yc1o1hElkkapdABnCokk=', 'warehouse_admin', 1),
    (2, 'Nadia Putri', 'jakarta@demo.local', 'ma1jjYafhWcAAGXNLV0XtQ==:FNnXfnVLOhRtWg7wTi5qNPWwKhajNG4d6N34tRL5TyQ=', 'branch_staff', 2),
    (3, 'Dimas Santoso', 'bandung@demo.local', 'pvyrauOOmypUHLrEH1iVYw==:06DjgeAj3et9JxZH8bSAmdr2gWAvse+EI9+avhu3cqI=', 'branch_staff', 3);

INSERT INTO products (id, sku, name, unit) VALUES
    (1, 'INV-001', 'Kertas HVS A4 80 gsm', 'rim'),
    (2, 'INV-002', 'Pulpen Gel Hitam 0,5 mm', 'pak'),
    (3, 'INV-003', 'Map Arsip A4 Biru', 'buah'),
    (4, 'INV-004', 'Buku Catatan A5', 'buah'),
    (5, 'INV-005', 'Label Termal 50 × 30 mm', 'rol'),
    (6, 'INV-006', 'Selotip Bening 48 mm', 'rol'),
    (7, 'INV-007', 'Amplop Cokelat F4', 'pak'),
    (8, 'INV-008', 'Binder Clip 25 mm', 'kotak'),
    (9, 'INV-009', 'Tinta Printer Hitam', 'botol'),
    (10, 'INV-010', 'Kardus Kirim 30 × 20 cm', 'buah');

INSERT INTO transfers (id, status, source_id, destination_id, requested_by, note, created_at, updated_at) VALUES
    (1, 'received', 1, 2, 2, 'Pengisian ulang perlengkapan pengemasan.', CURRENT_TIMESTAMP - interval '8 days', CURRENT_TIMESTAMP - interval '6 days'),
    (2, 'cancelled', 1, 3, 3, 'Dibatalkan karena jumlah kebutuhan berubah.', CURRENT_TIMESTAMP - interval '6 days', CURRENT_TIMESTAMP - interval '5 days'),
    (3, 'shipped', 1, 2, 2, 'Untuk persiapan pengiriman pesanan akhir pekan.', CURRENT_TIMESTAMP - interval '4 days', CURRENT_TIMESTAMP - interval '1 day'),
    (4, 'approved', 1, 3, 3, 'Persediaan meja administrasi cabang.', CURRENT_TIMESTAMP - interval '3 days', CURRENT_TIMESTAMP - interval '22 hours'),
    (5, 'requested', 1, 2, 2, 'Stok alat tulis untuk awal bulan.', CURRENT_TIMESTAMP - interval '1 day', CURRENT_TIMESTAMP - interval '1 day'),
    (6, 'requested', 1, 3, 3, 'Keperluan arsip dan pengemasan cabang.', CURRENT_TIMESTAMP - interval '4 hours', CURRENT_TIMESTAMP - interval '4 hours');

INSERT INTO transfer_items (transfer_id, product_id, quantity) VALUES
    (1, 5, 12), (1, 6, 18), (2, 7, 9), (3, 5, 8), (3, 10, 15),
    (4, 3, 10), (4, 8, 4), (5, 2, 6), (5, 4, 12), (6, 3, 8), (6, 10, 24);

INSERT INTO transfer_history (transfer_id, status, user_id, created_at) VALUES
    (1, 'requested', 2, CURRENT_TIMESTAMP - interval '8 days'),
    (1, 'approved', 1, CURRENT_TIMESTAMP - interval '7 days 12 hours'),
    (1, 'shipped', 1, CURRENT_TIMESTAMP - interval '7 days'),
    (1, 'received', 2, CURRENT_TIMESTAMP - interval '6 days'),
    (2, 'requested', 3, CURRENT_TIMESTAMP - interval '6 days'),
    (2, 'approved', 1, CURRENT_TIMESTAMP - interval '5 days 12 hours'),
    (2, 'cancelled', 1, CURRENT_TIMESTAMP - interval '5 days'),
    (3, 'requested', 2, CURRENT_TIMESTAMP - interval '4 days'),
    (3, 'approved', 1, CURRENT_TIMESTAMP - interval '3 days'),
    (3, 'shipped', 1, CURRENT_TIMESTAMP - interval '1 day'),
    (4, 'requested', 3, CURRENT_TIMESTAMP - interval '3 days'),
    (4, 'approved', 1, CURRENT_TIMESTAMP - interval '22 hours'),
    (5, 'requested', 2, CURRENT_TIMESTAMP - interval '1 day'),
    (6, 'requested', 3, CURRENT_TIMESTAMP - interval '4 hours');

INSERT INTO stock_mutations (transfer_id, kind, location_id, product_id, quantity, physical_delta, reserved_delta, user_id, created_at)
SELECT t.id,
       CASE h.status WHEN 'approved' THEN 'reserve' WHEN 'shipped' THEN 'ship' WHEN 'received' THEN 'receive' ELSE 'release' END,
       CASE h.status WHEN 'received' THEN t.destination_id ELSE t.source_id END,
       i.product_id,
       i.quantity,
       CASE h.status WHEN 'shipped' THEN -i.quantity WHEN 'received' THEN i.quantity ELSE 0 END,
       CASE h.status WHEN 'approved' THEN i.quantity WHEN 'shipped' THEN -i.quantity WHEN 'cancelled' THEN -i.quantity ELSE 0 END,
       h.user_id,
       h.created_at
FROM transfer_history h
JOIN transfers t ON t.id = h.transfer_id
JOIN transfer_items i ON i.transfer_id = t.id
WHERE h.status <> 'requested'
ORDER BY h.created_at, h.id, i.product_id;

WITH starting_stock (product_id, warehouse, jakarta, bandung) AS (
    VALUES (1, 120, 23, 19), (2, 64, 8, 6), (3, 48, 10, 5), (4, 86, 9, 4), (5, 56, 7, 10),
           (6, 74, 13, 7), (7, 39, 5, 14), (8, 34, 3, 4), (9, 7, 0, 2), (10, 110, 14, 12)
), ledger AS (
    SELECT location_id, product_id, sum(physical_delta) AS physical, sum(reserved_delta) AS reserved
    FROM stock_mutations
    GROUP BY location_id, product_id
)
INSERT INTO stock (location_id, product_id, physical, reserved)
SELECT l.id, s.product_id,
       CASE l.id WHEN 1 THEN s.warehouse WHEN 2 THEN s.jakarta WHEN 3 THEN s.bandung END + coalesce(m.physical, 0),
       coalesce(m.reserved, 0)
FROM starting_stock s
CROSS JOIN locations l
LEFT JOIN ledger m ON m.location_id = l.id AND m.product_id = s.product_id;

SELECT setval(pg_get_serial_sequence('locations', 'id'), (SELECT max(id) FROM locations));
SELECT setval(pg_get_serial_sequence('users', 'id'), (SELECT max(id) FROM users));
SELECT setval(pg_get_serial_sequence('products', 'id'), (SELECT max(id) FROM products));
SELECT setval(pg_get_serial_sequence('transfers', 'id'), (SELECT max(id) FROM transfers));
