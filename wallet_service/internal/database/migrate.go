package database

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres" // 註冊 postgres 驅動
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// Migrate 使用 golang-migrate 套件，將 src 中的遷移檔套用至 dsn 指向的資料庫。
// src 可由 main 以 embed 提供、或由測試以 os.DirFS 提供；
// 遷移檔命名（000001_init.up.sql / .down.sql）為 golang-migrate 標準格式。
func Migrate(dsn string, src fs.FS) error {
	sourceDriver, err := iofs.New(src, ".")
	if err != nil {
		return fmt.Errorf("建立遷移來源失敗: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", sourceDriver, dsn)
	if err != nil {
		return fmt.Errorf("初始化遷移失敗: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("套用遷移失敗: %w", err)
	}
	return nil
}
