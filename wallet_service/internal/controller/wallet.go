package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/shopspring/decimal"
	"gopkg.in/yaml.v3"

	"wallet_service/internal/domain"
)

// WalletService 是 controller 依賴的業務介面（由 service.WalletService 實作）。
type WalletService interface {
	CreateAccount(ctx context.Context, name string) (*domain.Account, error)
	GetAccount(ctx context.Context, id string) (*domain.Account, error)
	Transfer(ctx context.Context, fromID, toID string, amount decimal.Decimal) (*domain.Account, *domain.Account, error)
}

// Controller 處理 HTTP 請求並委派給 service。
type Controller struct {
	svc WalletService
}

func New(svc WalletService) *Controller {
	return &Controller{svc: svc}
}

// Router 註冊路由並回傳 http.Handler（使用 Go 1.22 ServeMux 的方法 + 路徑參數）。
func (c *Controller) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", c.createAccount)
	mux.HandleFunc("GET /accounts/{id}", c.getAccount)
	mux.HandleFunc("POST /transfer", c.transfer)
	return mux
}

type accountResponse struct {
	ID      string `json:"id" yaml:"id"`
	Name    string `json:"name" yaml:"name"`
	Balance string `json:"balance" yaml:"balance"`
}

type transferResponse struct {
	From   accountResponse `json:"from" yaml:"from"`
	To     accountResponse `json:"to" yaml:"to"`
	Amount string          `json:"amount" yaml:"amount"`
}

func toAccountResponse(a *domain.Account) accountResponse {
	return accountResponse{ID: a.ID, Name: a.Name, Balance: a.Balance.String()}
}

func (c *Controller) createAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "請求格式錯誤")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, r, http.StatusBadRequest, "name 不可為空")
		return
	}

	account, err := c.svc.CreateAccount(r.Context(), req.Name)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "建立帳戶失敗")
		return
	}
	respond(w, r, http.StatusCreated, toAccountResponse(account))
}

func (c *Controller) getAccount(w http.ResponseWriter, r *http.Request) {
	account, err := c.svc.GetAccount(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		writeError(w, r, http.StatusNotFound, "帳戶不存在")
		return
	case err != nil:
		writeError(w, r, http.StatusInternalServerError, "查詢帳戶失敗")
		return
	}
	respond(w, r, http.StatusOK, toAccountResponse(account))
}

func (c *Controller) transfer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FromID string `json:"from_id"`
		ToID   string `json:"to_id"`
		Amount string `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "請求格式錯誤")
		return
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "金額格式錯誤")
		return
	}

	from, to, err := c.svc.Transfer(r.Context(), req.FromID, req.ToID, amount)
	switch {
	case errors.Is(err, domain.ErrInsufficientFunds):
		writeError(w, r, http.StatusUnprocessableEntity, "餘額不足")
		return
	case errors.Is(err, domain.ErrSelfTransfer) || errors.Is(err, domain.ErrInvalidAmount):
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, domain.ErrAccountNotFound):
		writeError(w, r, http.StatusNotFound, "帳戶不存在")
		return
	case err != nil:
		writeError(w, r, http.StatusInternalServerError, "轉帳失敗")
		return
	}

	respond(w, r, http.StatusOK, transferResponse{
		From:   toAccountResponse(from),
		To:     toAccountResponse(to),
		Amount: amount.String(),
	})
}

// wantsYAML 依 Accept 標頭判斷是否回傳 YAML（對應 GET /accounts 的 application/x-yaml）。
func wantsYAML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "yaml")
}

// respond 依客戶端 Accept 標頭以 JSON 或 YAML 回應。
func respond(w http.ResponseWriter, r *http.Request, status int, data any) {
	if wantsYAML(r) {
		w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
		w.WriteHeader(status)
		_ = yaml.NewEncoder(w).Encode(data)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	respond(w, r, status, map[string]string{"error": msg})
}
