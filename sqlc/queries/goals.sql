-- name: GetGoal :one
SELECT name,target_minor,target_on FROM savings_goals WHERE family_id=$1;

-- name: SaveGoal :exec
INSERT INTO savings_goals(family_id,name,target_minor,target_on)
VALUES($1,$2,$3,$4) ON CONFLICT(family_id) DO UPDATE SET name=EXCLUDED.name,target_minor=EXCLUDED.target_minor,target_on=EXCLUDED.target_on;

-- name: GoalAllocations :many
SELECT wallet_id,amount_minor FROM goal_allocations WHERE family_id=$1;

-- name: SaveGoalAllocation :exec
INSERT INTO goal_allocations(family_id,wallet_id,amount_minor) VALUES($1,$2,$3)
ON CONFLICT(family_id,wallet_id) DO UPDATE SET amount_minor=EXCLUDED.amount_minor;
