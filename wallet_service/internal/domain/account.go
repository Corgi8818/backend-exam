package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// Account 帳戶實體，對應 accounts 表。
// balance 以 NUMERIC 精確表示金額，DB 端 CHECK (balance >= 0) 為金額不為負的最後防線。
type Account struct {
	ID        string          `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Name      string          `gorm:"not null"`
	Balance   decimal.Decimal `gorm:"type:numeric(20,2);not null;default:0"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Transfer 轉帳紀錄實體，對應 transfers 表（稽核用途）。
type Transfer struct {
	ID        string          `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	FromID    string          `gorm:"type:uuid;not null"`
	ToID      string          `gorm:"type:uuid;not null"`
	Amount    decimal.Decimal `gorm:"type:numeric(20,2);not null"`
	CreatedAt time.Time
}
