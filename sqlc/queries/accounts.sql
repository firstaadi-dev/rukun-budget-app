-- name: CreateFirebaseUser :one
INSERT INTO users (name, email, firebase_uid)
VALUES ($1, $2, $3)
RETURNING id;

-- name: MarkFirebaseEmailVerified :exec
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, now())
WHERE firebase_uid = $1;

-- name: VerifiedFirebaseUser :one
SELECT u.id, u.name,
       EXISTS (SELECT 1 FROM families f WHERE f.is_personal AND f.personal_owner_user_id = u.id) AS has_personal_space
FROM users u WHERE u.firebase_uid = $1 AND u.email_verified_at IS NOT NULL;

-- name: FirebaseUser :one
SELECT u.id, u.name, u.email, u.firebase_uid, u.email_verified_at,
       COALESCE(u.family_id, 0) AS family_id, COALESCE(f.name, '') AS family_name,
       CASE WHEN f.billing_owner_user_id = u.id THEN true ELSE false END AS kepala,
       u.disabled_at
FROM users u LEFT JOIN families f ON f.id = u.family_id
WHERE u.firebase_uid = $1;

-- name: SessionUser :one
SELECT u.id, active.display_name AS name, u.email, u.firebase_uid, u.email_verified_at,
       s.active_family_id AS family_id, f.name AS family_name, f.is_personal,
       CASE WHEN f.billing_owner_user_id = u.id THEN true ELSE false END AS kepala
FROM sessions s
JOIN users u ON u.id = s.user_id
JOIN user_spaces active ON active.user_id = u.id AND active.family_id = s.active_family_id AND active.disabled_at IS NULL
JOIN families f ON f.id = s.active_family_id
WHERE s.token = $1 AND s.expires_at > now() AND u.firebase_uid IS NOT NULL AND u.email_verified_at IS NOT NULL;

-- name: DeleteUserSessions :exec
DELETE FROM sessions s
WHERE s.user_id = $1 AND s.active_family_id = $2;

-- name: CreateSession :exec
INSERT INTO sessions (token, user_id, expires_at, active_family_id)
SELECT $1, u.id, $3, COALESCE(
    (SELECT us.family_id FROM user_spaces us WHERE us.user_id=u.id AND us.family_id=u.family_id AND us.disabled_at IS NULL),
    (SELECT us.family_id FROM user_spaces us JOIN families f ON f.id=us.family_id WHERE us.user_id=u.id AND us.disabled_at IS NULL AND f.is_personal ORDER BY us.family_id LIMIT 1),
    (SELECT us.family_id FROM user_spaces us WHERE us.user_id=u.id AND us.disabled_at IS NULL ORDER BY us.created_at, us.family_id LIMIT 1)
)
FROM users u
WHERE u.id = $2 AND EXISTS (SELECT 1 FROM user_spaces us WHERE us.user_id=u.id AND us.disabled_at IS NULL);

-- name: DeleteAllUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token = $1;

-- name: PurgeSessions :exec
DELETE FROM sessions WHERE expires_at < now();

-- name: CreatePersonalSpace :one
INSERT INTO families (name, signup_code, is_personal, personal_owner_user_id, billing_owner_user_id)
VALUES ($2, substr(replace(gen_random_uuid()::text, '-', ''), 1, 16), TRUE, $1, $1)
ON CONFLICT (personal_owner_user_id) WHERE is_personal DO UPDATE SET personal_owner_user_id = EXCLUDED.personal_owner_user_id
RETURNING id, name;

-- name: AddUserSpace :exec
INSERT INTO user_spaces (user_id, family_id, display_name) SELECT $1, $2, name FROM users WHERE id = $1
ON CONFLICT (user_id, family_id) DO NOTHING;

-- name: SetLegacyFamilyIfEmpty :exec
UPDATE users SET family_id = $2 WHERE id = $1 AND family_id IS NULL;

-- name: SpacesForUser :many
SELECT f.id, f.name, f.is_personal
FROM user_spaces us JOIN families f ON f.id = us.family_id
WHERE us.user_id = $1 AND us.disabled_at IS NULL
ORDER BY f.is_personal DESC, f.id;

-- name: SetSessionSpace :execrows
UPDATE sessions s SET active_family_id = $3
WHERE s.token = $1 AND s.user_id = $2 AND s.expires_at > now()
  AND EXISTS (SELECT 1 FROM user_spaces us WHERE us.user_id = $2 AND us.family_id = $3 AND us.disabled_at IS NULL);
