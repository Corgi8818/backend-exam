# Wallet Service 高併發錢包系統

簡化版錢包系統，支援使用者之間的轉帳。在高併發情境下保證金額正確、不產生 race condition，且餘額永不為負。

## 技術棧

- Go 標準庫 `net/http`（Go 1.22 `ServeMux` 方法 + 路徑參數路由）
- GORM + PostgreSQL 16
- `shopspring/decimal` 精確處理金額
- `golang-migrate` 套件管理 schema migration，程式啟動以 `embed` 自動套用

## 架構

採 controller / service / repository 分層，依賴方向由外而內收斂到 `domain`：

```
controller ──▶ service ──▶ domain ◀── repository
   (HTTP)      (業務邏輯)   (實體/介面)   (GORM 資料存取)
```

`domain` 定義 repository 介面（port），`repository` 實作之；`service` 只依賴介面而非具體實作（依賴反轉），因此業務邏輯可用 fake 獨立測試。

## 目錄結構

```
wallet_service/
├── main.go                          # 進入點：遷移、連線、組裝各層、啟動 server（含優雅關閉）
├── migrations/                      # golang-migrate 遷移檔（需提交的 migrate 文件）
│   ├── 000001_init.up.sql
│   └── 000001_init.down.sql
├── internal/
│   ├── domain/                      # 實體與 repository 介面（無外部依賴）
│   │   ├── account.go               #   Account / Transfer
│   │   ├── errors.go                #   業務領域錯誤
│   │   └── repository.go            #   Repository / TxRepository 介面
│   ├── repository/account.go        # GORM 實作（FOR UPDATE 鎖定、交易）
│   ├── service/wallet.go            # 業務邏輯（一致性核心）
│   ├── controller/wallet.go         # HTTP handlers（JSON / YAML）
│   └── database/migrate.go          # golang-migrate 遷移執行
├── docker-compose.yml               # 一鍵起一個本機 PostgreSQL
└── .env.example
```

## 快速開始

連線一律由環境變數 `DATABASE_URL` 注入，可任選下列其一。

### 方式 A：使用 docker compose 自帶的 PostgreSQL

```bash
docker compose up -d
export DATABASE_URL='postgres://wallet:wallet@localhost:5432/wallet?sslmode=disable'
go run .
```

### 方式 B：連既有的 PostgreSQL（dev-infra）

```bash
export DATABASE_URL='postgres://msgmesh:msgmesh@192.168.1.126:5432/wallet?sslmode=disable'
go run .
```

服務預設監聽 `:8080`（可用 `PORT` 覆寫）。啟動時自動套用遷移，無需手動建表。

> 遷移檔同時相容 `golang-migrate` CLI：
> `migrate -path migrations -database "$DATABASE_URL" up`

## API

| 方法 | 路徑 | 說明 |
|------|------|------|
| POST | `/accounts` | 建立帳戶，預設餘額 10000，回傳 id / name / balance |
| GET | `/accounts/{id}` | 查詢餘額；`Accept: application/x-yaml` 回 YAML，否則回 JSON |
| POST | `/transfer` | 轉帳，回傳雙方 id / name / balance |

詳細請求範例見 [api.http](api.http)。

```bash
# 建立帳戶
curl -X POST localhost:8080/accounts -d '{"name":"Alice"}'

# 查詢（YAML）
curl localhost:8080/accounts/<id> -H 'Accept: application/x-yaml'

# 轉帳
curl -X POST localhost:8080/transfer \
  -d '{"from_id":"<A>","to_id":"<B>","amount":"11.11"}'
```

錯誤狀態碼：餘額不足 `422`、金額格式錯誤 / 自我轉帳 `400`、帳戶不存在 `404`。

## 一致性與併發設計

1. **單一交易**：轉帳的鎖定、檢查、扣加款、稽核紀錄全在一個資料庫交易內完成，要嘛全成功要嘛全回滾。
2. **悲觀鎖避免 lost update**：依 `id` 由小到大逐筆 `SELECT ... FOR UPDATE` 鎖定雙方帳戶。固定鎖定順序使並行的反向轉帳（A→B 與 B→A）不會互相等待，**杜絕死鎖**。
3. **金額不為負的雙重保障**：應用層先檢查餘額是否充足；資料庫再以 `CHECK (balance >= 0)` 作為最後防線。
4. **精確金額**：DB 用 `NUMERIC(20,2)`，Go 端用 `decimal`，杜絕浮點誤差。
5. **分布式安全**：鎖定集中於單一資料庫，即使服務多節點部署，並行轉帳仍正確。

## 測試

整合測試會連線 `DATABASE_URL`（未設定時預設 dev-infra 的 `wallet` 庫），自動套用遷移並於每次測試前清空資料；無法連線時自動跳過。

```bash
export DATABASE_URL='postgres://wallet:wallet@localhost:5432/wallet?sslmode=disable'
go test -race ./...
```

涵蓋重點：

- **service 整合測試**（連真實 DB）：建立帳戶預設 10000、查詢、轉帳金額正確、餘額不足 / 自我轉帳 / 非正數金額遭拒
- **1000 筆併發雙向轉帳：總額守恆、餘額不為負**（驗證無 race condition）
- **餘額逼近 0 時併發轉出：恰好成功到歸零、永不為負**
- **controller 單元測試**（fake service，不依賴 DB）：JSON / YAML 回應與各錯誤狀態碼
