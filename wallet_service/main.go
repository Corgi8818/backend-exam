package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"wallet_service/internal/controller"
	"wallet_service/internal/database"
	"wallet_service/internal/repository"
	"wallet_service/internal/service"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("環境變數 DATABASE_URL 未設定")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// 以 golang-migrate 套用資料庫遷移（embed 的 migrations 目錄）
	migrationSrc, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		log.Fatalf("讀取遷移檔失敗: %v", err)
	}
	if err := database.Migrate(dsn, migrationSrc); err != nil {
		log.Fatalf("套用遷移失敗: %v", err)
	}
	log.Println("資料庫遷移完成")

	// 建立應用程式連線（GORM）
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("連線資料庫失敗: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("取得連線池失敗: %v", err)
	}
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(time.Hour)

	// 組裝各層：repository → service → controller
	repo := repository.New(db)
	svc := service.New(repo)
	ctrl := controller.New(svc)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      ctrl.Router(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("錢包服務啟動於 :%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服務錯誤: %v", err)
		}
	}()

	// 優雅關閉
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("收到關閉訊號，正在優雅關閉...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("關閉失敗: %v", err)
	}
	log.Println("服務已關閉")
}
