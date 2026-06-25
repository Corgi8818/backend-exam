package domain

import (
	"context"

	"github.com/shopspring/decimal"
)

// Repository 定義帳戶資料存取的介面（port），由 infrastructure 層實作。
// 介面定義在 domain，使 service 依賴抽象而非具體實作，符合依賴反轉原則。
type Repository interface {
	// Create 新增帳戶。
	Create(ctx context.Context, account *Account) error
	// GetByID 依 ID 查詢帳戶；查無時回傳 ErrAccountNotFound。
	GetByID(ctx context.Context, id string) (*Account, error)
	// Atomically 在單一資料庫交易內執行 fn，fn 中對 TxRepository 的所有操作
	// 要嘛全部提交、要嘛全部回滾。
	Atomically(ctx context.Context, fn func(TxRepository) error) error
}

// TxRepository 是交易範圍內可用的資料存取操作，僅在 Repository.Atomically 的回呼中取得。
type TxRepository interface {
	// LockByID 以 SELECT ... FOR UPDATE 鎖定並讀取帳戶；查無時回傳 ErrAccountNotFound。
	LockByID(ctx context.Context, id string) (*Account, error)
	// UpdateBalance 更新指定帳戶的餘額。
	UpdateBalance(ctx context.Context, id string, balance decimal.Decimal) error
	// CreateTransfer 寫入一筆轉帳紀錄。
	CreateTransfer(ctx context.Context, transfer *Transfer) error
}
