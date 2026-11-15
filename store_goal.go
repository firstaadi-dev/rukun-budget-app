package main

import (
	"context"
	"errors"
	sqlcdb "github.com/firsta/rukun/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Goal struct {
	Name        string
	TargetMinor int64
	TargetOn    pgtype.Date
}

var errGoalAllocation = errors.New("Alokasi harus antara nol dan saldo dompet yang tersedia.")

func (s *Store) Goal(ctx context.Context, familyID int64) (Goal, error) {
	row, err := sqlcdb.New(s.db).GetGoal(ctx, familyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Goal{}, ErrNotFound
	}
	return Goal{Name: row.Name, TargetMinor: row.TargetMinor, TargetOn: row.TargetOn}, err
}
func (s *Store) SaveGoal(ctx context.Context, familyID int64, g Goal) error {
	return sqlcdb.New(s.db).SaveGoal(ctx, sqlcdb.SaveGoalParams{FamilyID: familyID, Name: g.Name, TargetMinor: g.TargetMinor, TargetOn: g.TargetOn})
}
func (s *Store) GoalAllocations(ctx context.Context, familyID int64) (map[int64]int64, error) {
	rows, err := sqlcdb.New(s.db).GoalAllocations(ctx, familyID)
	if err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	for _, row := range rows {
		out[row.WalletID] = row.AmountMinor
	}
	return out, nil
}
func (s *Store) AllocateGoal(ctx context.Context, familyID, walletID, amount int64) error {
	if _, err := s.Goal(ctx, familyID); err != nil {
		return err
	}
	wallet, err := s.Wallet(ctx, familyID, walletID)
	if err != nil {
		return err
	}
	if wallet.IsCredit() || amount < 0 || amount > max(0, wallet.BalanceMinor) {
		return errGoalAllocation
	}
	return sqlcdb.New(s.db).SaveGoalAllocation(ctx, sqlcdb.SaveGoalAllocationParams{FamilyID: familyID, WalletID: walletID, AmountMinor: amount})
}
