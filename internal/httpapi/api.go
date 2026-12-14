package httpapi

import (
	"errors"
	"io/fs"
	"log"
	"mime"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/jackc/pgx/v5/pgxpool"

	"rizetki-kabelya-international/internal/config"
	"rizetki-kabelya-international/internal/web"
)

type loginAttempt struct {
	failures int
	resetAt  time.Time
}

type API struct {
	cfg           config.Config
	db            *pgxpool.Pool
	loginMu       sync.Mutex
	loginAttempts map[string]loginAttempt
}

func New(cfg config.Config, db *pgxpool.Pool) *fiber.App {
	a := &API{cfg: cfg, db: db, loginAttempts: make(map[string]loginAttempt)}
	app := fiber.New(fiber.Config{
		AppName:      cfg.AppName,
		BodyLimit:    2 * 1024 * 1024,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		ErrorHandler: func(c fiber.Ctx, err error) error {
			var fe *fiber.Error
			if errors.As(err, &fe) {
				return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
			}
			log.Printf("HTTP error: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Внутренняя ошибка сервера"})
		},
	})

	app.Use(recover.New())
	app.Use(logger.New(logger.Config{Format: "${time} ${status} ${method} ${path} ${latency}\n"}))
	app.Use(func(c fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "same-origin")
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		return c.Next()
	})

	api := app.Group("/api")
	api.Get("/health", func(c fiber.Ctx) error {
		if err := db.Ping(c.RequestCtx()); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "database_unavailable"})
		}
		return c.JSON(fiber.Map{"status": "ok", "application": cfg.AppName})
	})

	api.Post("/login", a.login)
	private := api.Group("", a.requireAuth)
	private.Get("/me", a.me)
	private.Post("/logout", a.logout)
	private.Post("/account/password", a.changePassword)
	a.registerCatalogRoutes(private)
	a.registerOperationRoutes(private)
	a.registerReportRoutes(private)

	app.Get("/", a.index)
	app.Get("/assets/*", a.asset)
	app.Get("/favicon.svg", a.favicon)
	return app
}

func (a *API) index(c fiber.Ctx) error {
	data, err := fs.ReadFile(web.Assets, "assets/index.html")
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "Не удалось открыть интерфейс")
	}
	c.Type("html", "utf-8")
	return c.Send(data)
}

func (a *API) asset(c fiber.Ctx) error {
	requestPath := c.OriginalURL()
	if queryIndex := strings.IndexByte(requestPath, '?'); queryIndex >= 0 {
		requestPath = requestPath[:queryIndex]
	}
	name := strings.TrimPrefix(requestPath, "/assets/")
	name = path.Clean(name)
	if name == "." || strings.HasPrefix(name, "..") || strings.Contains(name, "/..") {
		return fiber.ErrNotFound
	}
	data, err := fs.ReadFile(web.Assets, "assets/"+name)
	if err != nil {
		return fiber.ErrNotFound
	}
	if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
		c.Set("Content-Type", contentType)
	}
	c.Set("Cache-Control", "public, max-age=3600")
	return c.Send(data)
}

func (a *API) favicon(c fiber.Ctx) error {
	data, err := fs.ReadFile(web.Assets, "assets/favicon.svg")
	if err != nil {
		return fiber.ErrNotFound
	}
	c.Type("svg", "utf-8")
	return c.Send(data)
}

func jsonError(c fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}

func bindBody(c fiber.Ctx, dst any) error {
	if err := c.Bind().Body(dst); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Проверьте формат отправленных данных")
	}
	return nil
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("неверный идентификатор")
	}
	return id, nil
}
