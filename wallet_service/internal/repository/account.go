package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"wallet_service/internal/domain"
)

// AccountRepository 以 GORM + PostgreSQL 實作 domain.Repository 與 domain.TxRepository。
type AccountRepository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

// 確保介面被正確實作（編譯期檢查）。
var (
	_ domain.Repository   = (*AccountRepository)(nil)
	_ domain.TxRepository = (*AccountRepository)(nil)
)

func (r *AccountRepository) Create(ctx context.Context, account *domain.Account) error {
	if err := r.db.WithContext(ctx).Create(account).Error; err != nil {
		return fmt.Errorf("建立帳戶失敗: %w", err)
	}
	return nil
}

func (r *AccountRepository) GetByID(ctx context.Context, id string) (*domain.Account, error) {
	return r.findByID(ctx, id, false)
}

// LockByID 以 SELECT ... FOR UPDATE 鎖定並讀取帳戶，須在交易內呼叫。
func (r *AccountRepository) LockByID(ctx context.Context, id string) (*domain.Account, error) {
	return r.findByID(ctx, id, true)
}

// findByID 為 GetByID／LockByID 的共用查詢；lock 為 true 時加上 FOR UPDATE 鎖定。
func (r *AccountRepository) findByID(ctx context.Context, id string, lock bool) (*domain.Account, error) {
	query := r.db.WithContext(ctx)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	var account domain.Account
	if err := query.First(&account, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrAccountNotFound
		}
		return nil, fmt.Errorf("查詢帳戶失敗: %w", err)
	}
	return &account, nil
}

// Atomically 開啟一個 GORM 交易，並以綁定該交易的 AccountRepository 執行 fn。
func (r *AccountRepository) Atomically(ctx context.Context, fn func(domain.TxRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&AccountRepository{db: tx})
	})
}

func (r *AccountRepository) UpdateBalance(ctx context.Context, id string, balance decimal.Decimal) error {
	if err := r.db.WithContext(ctx).
		Model(&domain.Account{}).
		Where("id = ?", id).
		Update("balance", balance).Error; err != nil {
		return fmt.Errorf("更新餘額失敗: %w", err)
	}
	return nil
}

func (r *AccountRepository) CreateTransfer(ctx context.Context, transfer *domain.Transfer) error {
	if err := r.db.WithContext(ctx).Create(transfer).Error; err != nil {
		return fmt.Errorf("寫入轉帳紀錄失敗: %w", err)
	}
	return nil
}
