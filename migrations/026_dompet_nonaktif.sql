-- Dompet yang sudah tidak dipakai (rekening ditutup, kartu dimatikan) tidak
-- bisa dihapus selama riwayatnya masih ada. Dinonaktifkan: hilang dari daftar
-- dan pilihan transaksi baru, riwayatnya tetap utuh.
ALTER TABLE wallets ADD COLUMN archived_at TIMESTAMPTZ;

-- Penjaga terakhir: transaksi baru, atau transaksi yang dipindah, tidak boleh
-- menyentuh dompet nonaktif. Transaksi lama yang sudah ada di sana tetap boleh
-- diubah tanpa memindah dompetnya.
CREATE FUNCTION reject_archived_wallet() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM wallets w
               WHERE w.archived_at IS NOT NULL
                 AND ((w.id = NEW.wallet_id AND (TG_OP = 'INSERT' OR NEW.wallet_id IS DISTINCT FROM OLD.wallet_id))
                   OR (w.id = NEW.to_wallet_id AND (TG_OP = 'INSERT' OR NEW.to_wallet_id IS DISTINCT FROM OLD.to_wallet_id)))) THEN
        RAISE EXCEPTION 'dompet nonaktif tidak bisa dipakai transaksi baru' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER transactions_reject_archived_wallet
    BEFORE INSERT OR UPDATE OF wallet_id, to_wallet_id ON transactions
    FOR EACH ROW EXECUTE FUNCTION reject_archived_wallet();
