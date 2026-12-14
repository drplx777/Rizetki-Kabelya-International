package database

import (
	"context"
	"embed"
	"fmt"
	"log"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"rizetki-kabelya-international/internal/config"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func Connect(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	u := &url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(cfg.DBHost, cfg.DBPort),
		Path:   cfg.DBName,
		User:   url.UserPassword(cfg.DBUser, cfg.DBPassword),
	}
	q := u.Query()
	q.Set("sslmode", cfg.DBSSLMode)
	u.RawQuery = q.Encode()

	poolCfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, fmt.Errorf("разбор конфигурации PostgreSQL: %w", err)
	}
	poolCfg.MaxConns = cfg.DBMaxConns
	poolCfg.MinConns = 1
	poolCfg.MaxConnLifetime = 60 * time.Minute
	poolCfg.MaxConnIdleTime = 10 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("создание пула PostgreSQL: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("проверка подключения к PostgreSQL: %w", err)
	}
	return pool, nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil {
		return err
	}

	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && len(entry.Name()) > 4 && entry.Name()[len(entry.Name())-4:] == ".sql" {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)
	for _, name := range files {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		contents, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		for _, statement := range strings.Split(string(contents), ";") {
			statement = strings.TrimSpace(statement)
			if statement == "" {
				continue
			}
			if _, err = tx.Exec(ctx, statement); err != nil {
				break
			}
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, name)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("миграция %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		log.Printf("применена миграция %s", name)
	}
	return nil
}

func Seed(ctx context.Context, pool *pgxpool.Pool, username, password string) error {
	// Стартовые единицы, группы и один склад позволяют сразу открыть интерфейс.
	seedStatements := []string{
		`INSERT INTO measurement_units(code,name,short_name) VALUES ('PCS','Штука','шт.'),('M','Метр','м'),('ROLL','Рулон','рул.'),('KG','Килограмм','кг'),('PACK','Упаковка','уп.') ON CONFLICT(code) DO NOTHING`,
		`INSERT INTO nomenclature_groups(name) VALUES ('Кабельная продукция'),('Разъёмы и комплектующие'),('Инструменты'),('Расходные материалы') ON CONFLICT(name) DO NOTHING`,
		`INSERT INTO departments(code,name) VALUES('MAIN','Основное подразделение') ON CONFLICT(code) DO NOTHING`,
		`INSERT INTO warehouses(code,name,department_id) SELECT 'WH-001','Центральный склад',id FROM departments WHERE code='MAIN' ON CONFLICT(code) DO NOTHING`,
	}
	for _, statement := range seedStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			return err
		}
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if username == "" || len(password) < 12 {
			return fmt.Errorf("первый запуск: задайте ADMIN_USERNAME и ADMIN_PASSWORD не короче 12 символов")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `INSERT INTO users(username,password_hash) VALUES($1,$2)`, username, string(hash)); err != nil {
			return err
		}
		log.Printf("создана первоначальная учётная запись приложения: %s", username)
	}
	return nil
}

func IsNoRows(err error) bool { return err == pgx.ErrNoRows }
