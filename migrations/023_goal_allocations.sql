-- A target is funded by explicitly earmarked wallet money, never portfolio prices.
CREATE TABLE goal_allocations (
 family_id BIGINT NOT NULL REFERENCES savings_goals(family_id) ON DELETE CASCADE,
 wallet_id BIGINT NOT NULL,
 amount_minor BIGINT NOT NULL CHECK(amount_minor >= 0),
 PRIMARY KEY(family_id,wallet_id),
 FOREIGN KEY(family_id,wallet_id) REFERENCES wallets(family_id,id) ON DELETE CASCADE
);
CREATE TRIGGER goal_allocations_revision AFTER INSERT OR UPDATE OR DELETE ON goal_allocations FOR EACH ROW EXECUTE FUNCTION bump_family_ledger();
