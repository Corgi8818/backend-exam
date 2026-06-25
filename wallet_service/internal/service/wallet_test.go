package service_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/shopspring/decimal"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"wallet_service/internal/database"
	"wallet_service/internal/domain"
	"wallet_service/internal/repository"
	"wallet_service/internal/service"
)

const defaultTestDSN = "postgres://msgmesh:msgmesh@192.168.1.126:5432/wallet?sslmode=disable"

// newTestService 連線測試資料庫、套用遷移並清空資料，回傳乾淨的 service 與底層 db。
func newTestService(t *testing.T) (*service.WalletService, *gorm.DB) {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = defaultTestDSN
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Skipf("略過整合測試（無法連線 %s）: %v", dsn, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("取得底層 sql.DB 失敗: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		t.Skipf("略過整合測試（無法連線 %s）: %v", dsn, err)
	}
	sqlDB.SetMaxOpenConns(20) // 提高併發度，讓併發測試能真正暴露 race condition

	if err := database.Migrate(dsn, os.DirFS("../../migrations")); err != nil {
		t.Fatalf("套用遷移失敗: %v", err)
	}
	if err := db.Exec("TRUNCATE transfers, accounts CASCADE").Error; err != nil {
		t.Fatalf("清空資料失敗: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	return service.New(repository.New(db)), db
}

func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatalf("無法解析 decimal %q: %v", s, err)
	}
	return d
}

func TestCreateAccount_DefaultBalance10000(t *testing.T) {
	svc, _ := newTestService(t)

	acc, err := svc.CreateAccount(context.Background(), "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if acc.ID == "" {
		t.Fatal("帳戶 ID 應非空")
	}
	if acc.Name != "Alice" {
		t.Fatalf("name = %q, want Alice", acc.Name)
	}
	if !acc.Balance.Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("預設餘額應為 10000, got %s", acc.Balance)
	}
}

func TestGetAccount(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	created, err := svc.CreateAccount(ctx, "Bob")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetAccount(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Name != "Bob" || !got.Balance.Equal(created.Balance) {
		t.Fatalf("got %+v, want %+v", got, created)
	}
}

func TestGetAccount_NotFound(t *testing.T) {
	svc, _ := newTestService(t)

	_, err := svc.GetAccount(context.Background(), "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, domain.ErrAccountNotFound) {
		t.Fatalf("應回 ErrAccountNotFound, got %v", err)
	}
}

func TestTransfer_MovesFunds(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")

	from, to, err := svc.Transfer(ctx, a.ID, b.ID, dec(t, "100.50"))
	if err != nil {
		t.Fatal(err)
	}
	if !from.Balance.Equal(dec(t, "9899.50")) {
		t.Fatalf("轉出方餘額 = %s, want 9899.50", from.Balance)
	}
	if !to.Balance.Equal(dec(t, "10100.50")) {
		t.Fatalf("轉入方餘額 = %s, want 10100.50", to.Balance)
	}
}

func TestTransfer_InsufficientFunds(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")

	_, _, err := svc.Transfer(ctx, a.ID, b.ID, dec(t, "10000.01"))
	if !errors.Is(err, domain.ErrInsufficientFunds) {
		t.Fatalf("應回 ErrInsufficientFunds, got %v", err)
	}

	ga, _ := svc.GetAccount(ctx, a.ID)
	gb, _ := svc.GetAccount(ctx, b.ID)
	if !ga.Balance.Equal(dec(t, "10000")) || !gb.Balance.Equal(dec(t, "10000")) {
		t.Fatalf("失敗的轉帳不應變動餘額: a=%s b=%s", ga.Balance, gb.Balance)
	}
}

func TestTransfer_RejectSelfTransfer(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	_, _, err := svc.Transfer(ctx, a.ID, a.ID, dec(t, "1"))
	if !errors.Is(err, domain.ErrSelfTransfer) {
		t.Fatalf("應拒絕自我轉帳, got %v", err)
	}
}

func TestTransfer_RejectNonPositiveAmount(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")

	for _, amt := range []string{"0", "-5"} {
		_, _, err := svc.Transfer(ctx, a.ID, b.ID, dec(t, amt))
		if !errors.Is(err, domain.ErrInvalidAmount) {
			t.Fatalf("amount=%s 應回 ErrInvalidAmount, got %v", amt, err)
		}
	}
}

// 超過 2 位小數的金額必須被拒絕：否則 Go 端全精度計算與 DB numeric(20,2) 的四捨五入
// 不一致，會憑空產生／吞掉金額而破壞總額守恆。
func TestTransfer_RejectMoreThanTwoDecimals(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")

	for _, amt := range []string{"0.005", "11.111", "0.001"} {
		_, _, err := svc.Transfer(ctx, a.ID, b.ID, dec(t, amt))
		if !errors.Is(err, domain.ErrInvalidAmount) {
			t.Fatalf("amount=%s 超過 2 位小數應回 ErrInvalidAmount, got %v", amt, err)
		}
	}

	// 守恆：被拒絕的轉帳不應變動餘額，總額維持 20000
	ga, _ := svc.GetAccount(ctx, a.ID)
	gb, _ := svc.GetAccount(ctx, b.ID)
	if !ga.Balance.Add(gb.Balance).Equal(decimal.NewFromInt(20000)) {
		t.Fatalf("總額不守恆: %s + %s = %s", ga.Balance, gb.Balance, ga.Balance.Add(gb.Balance))
	}
}

// 恰好 2 位小數仍應正常運作（邊界）
func TestTransfer_AllowsTwoDecimals(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")

	if _, _, err := svc.Transfer(ctx, a.ID, b.ID, dec(t, "0.01")); err != nil {
		t.Fatalf("2 位小數金額應被接受, got %v", err)
	}
}

// 高併發雙向轉帳：總額必須守恆且餘額不為負，藉此驗證無 lost update / race condition。
func TestTransfer_ConcurrentConservesTotal(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")
	total := decimal.NewFromInt(20000)

	const goroutines = 50
	const perGoroutine = 20

	var wg sync.WaitGroup
	var success, failed int64
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				from, to := a.ID, b.ID
				if (i+j)%2 == 0 {
					from, to = b.ID, a.ID
				}
				if _, _, err := svc.Transfer(ctx, from, to, dec(t, "1")); err != nil {
					atomic.AddInt64(&failed, 1)
				} else {
					atomic.AddInt64(&success, 1)
				}
			}
		}(i)
	}
	wg.Wait()

	ga, _ := svc.GetAccount(ctx, a.ID)
	gb, _ := svc.GetAccount(ctx, b.ID)

	if !ga.Balance.Add(gb.Balance).Equal(total) {
		t.Fatalf("總額不守恆: %s + %s = %s, want %s",
			ga.Balance, gb.Balance, ga.Balance.Add(gb.Balance), total)
	}
	if ga.Balance.Sign() < 0 || gb.Balance.Sign() < 0 {
		t.Fatalf("餘額不可為負: a=%s b=%s", ga.Balance, gb.Balance)
	}
	t.Logf("併發轉帳完成: 成功 %d 筆、失敗 %d 筆，A=%s B=%s",
		success, failed, ga.Balance, gb.Balance)
}

// 餘額逼近 0 時的併發單向轉出：必須恰好成功到餘額歸零，且永不為負。
func TestTransfer_ConcurrentNeverNegative(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()

	a, _ := svc.CreateAccount(ctx, "A")
	b, _ := svc.CreateAccount(ctx, "B")
	// 將 A 餘額設為 50，並發嘗試轉出超過此數
	if err := db.Exec("UPDATE accounts SET balance = 50 WHERE id = ?", a.ID).Error; err != nil {
		t.Fatal(err)
	}

	const attempts = 200
	var wg sync.WaitGroup
	var ok int64
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := svc.Transfer(ctx, a.ID, b.ID, dec(t, "1")); err == nil {
				atomic.AddInt64(&ok, 1)
			}
		}()
	}
	wg.Wait()

	ga, _ := svc.GetAccount(ctx, a.ID)
	gb, _ := svc.GetAccount(ctx, b.ID)

	if ga.Balance.Sign() < 0 {
		t.Fatalf("A 餘額為負: %s", ga.Balance)
	}
	if ok != 50 {
		t.Fatalf("應恰好成功 50 筆（餘額 50 / 每筆 1）, got %d", ok)
	}
	if !ga.Balance.Equal(decimal.Zero) {
		t.Fatalf("A 餘額應歸零, got %s", ga.Balance)
	}
	if !gb.Balance.Equal(dec(t, "10050")) {
		t.Fatalf("B 餘額應為 10050, got %s", gb.Balance)
	}
}
