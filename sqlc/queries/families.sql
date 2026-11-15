-- name: GetMembers :many
SELECT u.id, us.display_name AS name, u.created_at, us.disabled_at,
       CASE WHEN us.user_id = (SELECT billing_owner_user_id FROM families WHERE id = us.family_id) THEN true ELSE false END AS kepala,
       (SELECT count(*) FROM transactions t WHERE t.family_id = us.family_id AND t.created_by = u.id) AS tx_count
FROM user_spaces us JOIN users u ON u.id = us.user_id WHERE us.family_id = $1 ORDER BY u.id;

-- name: SetMemberActive :execrows
UPDATE user_spaces us SET disabled_at = $1
WHERE us.user_id = $2 AND us.family_id = $3
  AND (SELECT billing_owner_user_id FROM families WHERE id = us.family_id) IS DISTINCT FROM us.user_id;

-- name: LockFamilyByCode :one
SELECT id FROM families
WHERE signup_code = $1 AND signup_code_expires_at > now() AND NOT is_personal FOR UPDATE;

-- name: ClaimFamilyOwnerIfUnset :exec
UPDATE families SET billing_owner_user_id = $2
WHERE id = $1 AND billing_owner_user_id IS NULL;

-- name: LinkUserToFamily :execrows
INSERT INTO user_spaces(user_id, family_id, display_name)
SELECT $2, $1, $3 FROM users u JOIN families f ON f.id = $1 AND NOT f.is_personal WHERE u.id = $2
ON CONFLICT (user_id, family_id) DO NOTHING;

-- name: InsertFamily :one
INSERT INTO families (name, signup_code, billing_owner_user_id)
VALUES ($1, $2, $3)
RETURNING id, name, signup_code, signup_code_expires_at, created_at;

-- name: AssignUserFamily :exec
INSERT INTO user_spaces(user_id, family_id, display_name)
SELECT $2, $1, u.name FROM users u WHERE u.id = $2 ON CONFLICT DO NOTHING;

-- name: SeedFamilyCategories :exec
INSERT INTO categories (family_id, kind, name)
SELECT $1::bigint, 'expense', name
FROM unnest(ARRAY['Belanja', 'Tagihan', 'Transportasi', 'Makanan', 'Kesehatan', 'Lainnya']) AS name
UNION ALL
SELECT $1::bigint, 'income', name
FROM unnest(ARRAY['Gaji', 'Bonus', 'Hadiah', 'Investasi', 'Lainnya']) AS name
ON CONFLICT (family_id, kind, name) DO NOTHING;

-- name: CountFamilyUsers :one
SELECT count(*) FROM user_spaces WHERE family_id = $1 AND disabled_at IS NULL;

-- name: GetFamilyByCode :one
SELECT id, name, signup_code FROM families WHERE signup_code = $1 AND NOT is_personal;

-- name: GetFamilyByID :one
SELECT id, name, signup_code, signup_code_expires_at, period_start_day FROM families WHERE id = $1;

-- name: ListFamilies :many
SELECT f.id, f.name, f.signup_code, f.signup_code_expires_at, f.created_at,
       (SELECT count(*) FROM user_spaces us WHERE us.family_id = f.id AND us.disabled_at IS NULL) AS members,
       (SELECT count(*) FROM wallets w WHERE w.family_id = f.id) AS wallets,
       (SELECT count(*) FROM transactions t WHERE t.family_id = f.id) AS txs
FROM families f ORDER BY f.id;

-- name: UpdateFamily :execrows
UPDATE families SET name = COALESCE(NULLIF(sqlc.arg(name)::text, ''), name),
       signup_code = COALESCE(NULLIF(sqlc.arg(code)::text, ''), signup_code),
       signup_code_expires_at = CASE WHEN sqlc.arg(code)::text = '' THEN signup_code_expires_at ELSE now() + interval '7 days' END
WHERE id = sqlc.arg(id);

-- name: GetFamilyDetail :one
SELECT id, name, signup_code, signup_code_expires_at, created_at, period_start_day
FROM families WHERE id = $1;

-- name: UpdateFamilyPeriodStartDay :execrows
UPDATE families SET period_start_day = $2 WHERE id = $1;
