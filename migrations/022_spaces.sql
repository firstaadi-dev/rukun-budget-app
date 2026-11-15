ALTER TABLE families
    ADD COLUMN is_personal BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN personal_owner_user_id BIGINT REFERENCES users(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX families_one_personal_space ON families(personal_owner_user_id) WHERE is_personal;
ALTER TABLE families DROP CONSTRAINT families_billing_owner_member_fk;

CREATE TABLE user_spaces (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id BIGINT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    display_name TEXT NOT NULL,
    disabled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, family_id),
    UNIQUE (family_id, user_id)
);
INSERT INTO user_spaces (user_id, family_id, display_name, disabled_at)
SELECT id, family_id, name, disabled_at FROM users WHERE family_id IS NOT NULL;
CREATE UNIQUE INDEX user_spaces_name_idx ON user_spaces(family_id, lower(display_name));

ALTER TABLE transactions DROP CONSTRAINT transactions_created_by_fkey;
ALTER TABLE transactions ADD CONSTRAINT transactions_created_by_fkey
    FOREIGN KEY (family_id, created_by) REFERENCES user_spaces (family_id, user_id);
ALTER TABLE transactions DROP CONSTRAINT transactions_recorder_family_fk;
ALTER TABLE transactions ADD CONSTRAINT transactions_recorder_family_fk
    FOREIGN KEY (family_id, recorder_id) REFERENCES user_spaces (family_id, user_id);
ALTER TABLE families ADD CONSTRAINT families_billing_owner_member_fk
    FOREIGN KEY (id, billing_owner_user_id) REFERENCES user_spaces (family_id, user_id)
    DEFERRABLE INITIALLY DEFERRED;
UPDATE families f SET billing_owner_user_id = (
    SELECT min(us.user_id) FROM user_spaces us
    WHERE us.family_id = f.id AND us.disabled_at IS NULL
)
WHERE f.billing_owner_user_id IS NULL
  AND EXISTS (SELECT 1 FROM user_spaces us WHERE us.family_id = f.id AND us.disabled_at IS NULL);
SET CONSTRAINTS families_billing_owner_member_fk IMMEDIATE;

ALTER TABLE sessions ADD COLUMN active_family_id BIGINT;
UPDATE sessions s SET active_family_id = u.family_id FROM users u WHERE u.id = s.user_id;
ALTER TABLE sessions ADD CONSTRAINT sessions_user_space_fk
    FOREIGN KEY (user_id, active_family_id) REFERENCES user_spaces (user_id, family_id) ON DELETE CASCADE;

-- The legacy/default scope must not own the account or its personal ledger.
ALTER TABLE users DROP CONSTRAINT users_family_id_fkey;
ALTER TABLE users ADD CONSTRAINT users_family_id_fkey
    FOREIGN KEY (family_id) REFERENCES families(id) ON DELETE SET NULL;
