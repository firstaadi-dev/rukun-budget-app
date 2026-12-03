-- MCP berubah dari antrean impor menjadi akses baca/tulis transaksi langsung.
-- Agent memilih dompet sendiri, jadi sumber dan dompet tetap per koneksi dibuang.
DROP TABLE mcp_imports;
ALTER TABLE mcp_connections DROP CONSTRAINT mcp_connections_mode_check;
-- Constraint gabungan mode/sumber/dompet ikut terhapus bersama kolomnya.
ALTER TABLE mcp_connections DROP COLUMN source, DROP COLUMN wallet_id;
UPDATE mcp_connections SET mode = 'write' WHERE mode <> 'read';
ALTER TABLE mcp_connections ADD CONSTRAINT mcp_connections_mode_check CHECK (mode IN ('read', 'write'));
