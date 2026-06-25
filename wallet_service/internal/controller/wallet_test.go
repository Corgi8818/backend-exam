package controller_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"gopkg.in/yaml.v3"

	"wallet_service/internal/controller"
	"wallet_service/internal/domain"
)

// fakeService 實作 controller.WalletService，讓 HTTP 層測試不必依賴資料庫。
type fakeService struct {
	createFn   func(context.Context, string) (*domain.Account, error)
	getFn      func(context.Context, string) (*domain.Account, error)
	transferFn func(context.Context, string, string, decimal.Decimal) (*domain.Account, *domain.Account, error)
}

func (f *fakeService) CreateAccount(ctx context.Context, name string) (*domain.Account, error) {
	return f.createFn(ctx, name)
}

func (f *fakeService) GetAccount(ctx context.Context, id string) (*domain.Account, error) {
	return f.getFn(ctx, id)
}

func (f *fakeService) Transfer(ctx context.Context, fromID, toID string, amount decimal.Decimal) (*domain.Account, *domain.Account, error) {
	return f.transferFn(ctx, fromID, toID, amount)
}

func newRouter(svc controller.WalletService) http.Handler {
	return controller.New(svc).Router()
}

func acc(id, name, balance string) *domain.Account {
	return &domain.Account{ID: id, Name: name, Balance: decimal.RequireFromString(balance)}
}

func TestCreateAccountAPI(t *testing.T) {
	srv := newRouter(&fakeService{
		createFn: func(_ context.Context, name string) (*domain.Account, error) {
			return acc("acc-1", name, "10000"), nil
		},
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/accounts", strings.NewReader(`{"name":"Alice"}`))
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct{ ID, Name, Balance string }
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != "acc-1" || resp.Name != "Alice" || resp.Balance != "10000" {
		t.Fatalf("回應不符: %+v", resp)
	}
}

func TestCreateAccountAPI_EmptyName(t *testing.T) {
	srv := newRouter(&fakeService{
		createFn: func(context.Context, string) (*domain.Account, error) {
			t.Fatal("空名稱不應呼叫 service")
			return nil, nil
		},
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/accounts", strings.NewReader(`{"name":""}`))
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("空名稱應回 400, got %d", rec.Code)
	}
}

func TestGetAccountAPI_YAML(t *testing.T) {
	srv := newRouter(&fakeService{
		getFn: func(_ context.Context, id string) (*domain.Account, error) {
			return acc(id, "Bob", "10000"), nil
		},
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/accounts/acc-9", nil)
	req.Header.Set("Accept", "application/x-yaml")
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "yaml") {
		t.Fatalf("Content-Type = %q, 應為 yaml", ct)
	}
	var resp struct{ ID, Name, Balance string }
	if err := yaml.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("回應非合法 YAML: %v\n%s", err, rec.Body.String())
	}
	if resp.ID != "acc-9" || resp.Name != "Bob" || resp.Balance != "10000" {
		t.Fatalf("YAML 回應不符: %+v", resp)
	}
}

func TestGetAccountAPI_JSONDefault(t *testing.T) {
	srv := newRouter(&fakeService{
		getFn: func(_ context.Context, id string) (*domain.Account, error) {
			return acc(id, "Carol", "10000"), nil
		},
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/accounts/acc-3", nil)
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "json") {
		t.Fatalf("Content-Type = %q, 預設應為 json", ct)
	}
}

func TestGetAccountAPI_NotFound(t *testing.T) {
	srv := newRouter(&fakeService{
		getFn: func(context.Context, string) (*domain.Account, error) {
			return nil, domain.ErrAccountNotFound
		},
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/accounts/missing", nil)
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在帳戶應回 404, got %d", rec.Code)
	}
}

func TestTransferAPI(t *testing.T) {
	srv := newRouter(&fakeService{
		transferFn: func(_ context.Context, fromID, toID string, amount decimal.Decimal) (*domain.Account, *domain.Account, error) {
			return acc(fromID, "A", "9988.89"), acc(toID, "B", "10011.11"), nil
		},
	})

	body := `{"from_id":"a","to_id":"b","amount":"11.11"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfer", strings.NewReader(body))
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		From   struct{ ID, Balance string }
		To     struct{ ID, Balance string }
		Amount string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.From.ID != "a" || resp.From.Balance != "9988.89" {
		t.Fatalf("轉出方不符: %+v", resp.From)
	}
	if resp.To.ID != "b" || resp.To.Balance != "10011.11" {
		t.Fatalf("轉入方不符: %+v", resp.To)
	}
}

func TestTransferAPI_InsufficientFunds(t *testing.T) {
	srv := newRouter(&fakeService{
		transferFn: func(context.Context, string, string, decimal.Decimal) (*domain.Account, *domain.Account, error) {
			return nil, nil, domain.ErrInsufficientFunds
		},
	})

	body := `{"from_id":"a","to_id":"b","amount":"99999"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfer", strings.NewReader(body))
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("餘額不足應回 422, got %d", rec.Code)
	}
}

func TestTransferAPI_InvalidAmount(t *testing.T) {
	srv := newRouter(&fakeService{
		transferFn: func(context.Context, string, string, decimal.Decimal) (*domain.Account, *domain.Account, error) {
			t.Fatal("金額格式錯誤不應呼叫 service")
			return nil, nil, nil
		},
	})

	body := `{"from_id":"a","to_id":"b","amount":"abc"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfer", strings.NewReader(body))
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("金額格式錯誤應回 400, got %d", rec.Code)
	}
}
