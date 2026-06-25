package domain

import "errors"

// 業務領域錯誤，由 service 回傳、controller 對應為適當的 HTTP 狀態碼。
var (
	ErrAccountNotFound   = errors.New("帳戶不存在")
	ErrInsufficientFunds = errors.New("餘額不足")
	ErrSelfTransfer      = errors.New("不可轉帳給自己")
	ErrInvalidAmount     = errors.New("轉帳金額必須為正數")
)
