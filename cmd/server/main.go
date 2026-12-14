package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"

	"rizetki-kabelya-international/internal/config"
	"rizetki-kabelya-international/internal/database"
	"rizetki-kabelya-international/internal/httpapi"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	startupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := database.Connect(startupCtx, cfg)
	if err != nil {
		log.Fatalf("не удалось подключиться к PostgreSQL: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(startupCtx, pool); err != nil {
		log.Fatalf("ошибка миграции базы данных: %v", err)
	}
	if err := database.Seed(startupCtx, pool, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		log.Fatalf("ошибка начальной настройки базы данных: %v", err)
	}

	app := httpapi.New(cfg, pool)
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.ShutdownWithContext(ctx); err != nil {
			log.Printf("ошибка остановки HTTP-сервера: %v", err)
		}
	}()

	log.Printf("%s запущена на %s", cfg.AppName, cfg.AppAddr)
	if err := app.Listen(cfg.AppAddr, fiber.ListenConfig{DisableStartupMessage: false}); err != nil {
		log.Fatal(err)
	}
}
