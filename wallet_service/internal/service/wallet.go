package service

import (
	"context"

	"github.com/shopspring/decimal"

	"wallet_service/internal/domain"
)

// 建立帳戶時的預設餘額。
var defaultBalance = decimal.NewFromInt(10000)

// WalletService 封裝錢包的業務邏輯，依賴 domain.Repository 抽象。
type WalletService struct {
	repo domain.Repository
}

func New(repo domain.Repository) *WalletService {
	return &WalletService{repo: repo}
}

// CreateAccount 建立帳戶，預設餘額為 10000。
func (s *WalletService) CreateAccount(ctx context.Context, name string) (*domain.Account, error) {
	account := &domain.Account{Name: name, Balance: defaultBalance}
	if err := s.repo.Create(ctx, account); err != nil {
		return nil, err
	}
	return account, nil
}

// GetAccount 依 ID 查詢帳戶。
func (s *WalletService) GetAccount(ctx context.Context, id string) (*domain.Account, error) {
	return s.repo.GetByID(ctx, id)
}

// Transfer 在單一交易內完成轉帳，確保一致性與金額不為負：
//   - 先做業務規則檢查（不可自我轉帳、金額須為正）
//   - 依 ID 排序逐筆 FOR UPDATE 鎖定雙方帳戶，避免並行交易死鎖
//   - 餘額充足才扣／加款；資料庫的 CHECK (balance >= 0) 為最後防線
//   - 寫入轉帳稽核紀錄
//
// 即使服務分布式部署、多節點並行呼叫，因鎖定集中於單一資料庫，仍保證正確。
func (s *WalletService) Transfer(ctx context.Context, fromID, toID string, amount decimal.Decimal) (*domain.Account, *domain.Account, error) {
	if fromID == toID {
		return nil, nil, domain.ErrSelfTransfer
	}
	if amount.Sign() <= 0 {
		return nil, nil, domain.ErrInvalidAmount
	}
	// 金額最多 2 位小數。否則 Go 端以全精度計算、DB 以 numeric(20,2) 四捨五入儲存，
	// 兩者不一致會憑空產生或吞掉金額而破壞總額守恆，因此直接拒絕。
	if !amount.Equal(amount.Round(2)) {
		return nil, nil, domain.ErrInvalidAmount
	}

	var from, to *domain.Account
	err := s.repo.Atomically(ctx, func(tx domain.TxRepository) error {
		// 以一致的鎖定順序（ID 由小到大）逐筆鎖定，確保並行的反向轉帳不會互相等待而死鎖。
		firstID, secondID := fromID, toID
		if firstID > secondID {
			firstID, secondID = secondID, firstID
		}
		locked := make(map[string]*domain.Account, 2)
		for _, id := range []string{firstID, secondID} {
			account, err := tx.LockByID(ctx, id)
			if err != nil {
				return err
			}
			locked[id] = account
		}

		from, to = locked[fromID], locked[toID]
		if from.Balance.LessThan(amount) {
			return domain.ErrInsufficientFunds
		}

		from.Balance = from.Balance.Sub(amount)
		to.Balance = to.Balance.Add(amount)

		if err := tx.UpdateBalance(ctx, fromID, from.Balance); err != nil {
			return err
		}
		if err := tx.UpdateBalance(ctx, toID, to.Balance); err != nil {
			return err
		}
		return tx.CreateTransfer(ctx, &domain.Transfer{FromID: fromID, ToID: toID, Amount: amount})
	})
	if err != nil {
		return nil, nil, err
	}
	return from, to, nil
}
