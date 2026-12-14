package httpapi

import (
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type sessionClaims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func (a *API) login(c fiber.Ctx) error {
	clientIP := c.Req().IP()
	if !a.loginAllowed(clientIP) {
		return jsonError(c, fiber.StatusTooManyRequests, "Слишком много попыток входа. Повторите позже")
	}
	var input loginRequest
	if err := bindBody(c, &input); err != nil {
		return err
	}
	if len(input.Username) < 1 || len(input.Username) > 80 || len(input.Password) < 1 || len(input.Password) > 200 {
		return jsonError(c, fiber.StatusBadRequest, "Укажите логин и пароль")
	}

	var id int64
	var username, hash string
	var active bool
	err := a.db.QueryRow(c.RequestCtx(), `SELECT id, username, password_hash, is_active FROM users WHERE username=$1`, input.Username).Scan(&id, &username, &hash, &active)
	if err != nil || !active || bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil {
		a.recordLoginFailure(clientIP)
		return jsonError(c, fiber.StatusUnauthorized, "Неверный логин или пароль")
	}
	a.clearLoginFailures(clientIP)

	now := time.Now()
	claims := sessionClaims{
		UserID:   id,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "rizetki-kabelya-international",
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)),
			ExpiresAt: jwt.NewNumericDate(now.Add(12 * time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(a.cfg.JWTSecret))
	if err != nil {
		return jsonError(c, fiber.StatusInternalServerError, "Не удалось создать сессию")
	}
	c.Res().Cookie(&fiber.Cookie{
		Name:     "rk_session",
		Value:    signed,
		Path:     "/",
		HTTPOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: "Lax",
		MaxAge:   12 * 60 * 60,
	})
	return c.JSON(fiber.Map{"user": fiber.Map{"id": id, "username": username}})
}

func (a *API) requireAuth(c fiber.Ctx) error {
	raw := c.Cookies("rk_session")
	if raw == "" {
		return jsonError(c, fiber.StatusUnauthorized, "Требуется авторизация")
	}
	claims := &sessionClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(a.cfg.JWTSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("rizetki-kabelya-international"))
	if err != nil || token == nil || !token.Valid || claims.UserID <= 0 {
		return jsonError(c, fiber.StatusUnauthorized, "Сессия истекла. Войдите снова")
	}
	c.Locals("userID", claims.UserID)
	c.Locals("username", claims.Username)
	return c.Next()
}

func (a *API) me(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"user": fiber.Map{
		"id":       c.Locals("userID"),
		"username": c.Locals("username"),
	}})
}

func (a *API) logout(c fiber.Ctx) error {
	c.Res().Cookie(&fiber.Cookie{
		Name:     "rk_session",
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: "Lax",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
	return c.JSON(fiber.Map{"status": "ok"})
}

type passwordChangeRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (a *API) changePassword(c fiber.Ctx) error {
	var in passwordChangeRequest
	if err := bindBody(c, &in); err != nil {
		return err
	}
	if len(in.NewPassword) < 12 || len(in.NewPassword) > 200 {
		return jsonError(c, 400, "Новый пароль должен содержать от 12 до 200 символов")
	}
	userID, ok := c.Locals("userID").(int64)
	if !ok || userID <= 0 {
		return jsonError(c, 401, "Требуется авторизация")
	}
	var oldHash string
	if err := a.db.QueryRow(c.RequestCtx(), `SELECT password_hash FROM users WHERE id=$1 AND is_active=TRUE`, userID).Scan(&oldHash); err != nil {
		if err == pgx.ErrNoRows {
			return jsonError(c, 404, "Пользователь не найден")
		}
		return jsonError(c, 500, "Не удалось проверить пароль")
	}
	if bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(in.CurrentPassword)) != nil {
		return jsonError(c, 400, "Текущий пароль указан неверно")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return jsonError(c, 500, "Не удалось сохранить новый пароль")
	}
	if _, err := a.db.Exec(c.RequestCtx(), `UPDATE users SET password_hash=$1 WHERE id=$2`, string(hash), userID); err != nil {
		return jsonError(c, 500, "Не удалось сохранить новый пароль")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (a *API) loginAllowed(ip string) bool {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	now := time.Now()
	for key, value := range a.loginAttempts {
		if now.After(value.resetAt) {
			delete(a.loginAttempts, key)
		}
	}
	entry, ok := a.loginAttempts[ip]
	if !ok || time.Now().After(entry.resetAt) {
		return true
	}
	return entry.failures < 5
}

func (a *API) recordLoginFailure(ip string) {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	now := time.Now()
	entry := a.loginAttempts[ip]
	if entry.resetAt.IsZero() || now.After(entry.resetAt) {
		entry = loginAttempt{resetAt: now.Add(15 * time.Minute)}
	}
	entry.failures++
	a.loginAttempts[ip] = entry
	if len(a.loginAttempts) > 4096 {
		var oldestKey string
		var oldest time.Time
		for key, value := range a.loginAttempts {
			if oldestKey == "" || value.resetAt.Before(oldest) {
				oldestKey, oldest = key, value.resetAt
			}
		}
		delete(a.loginAttempts, oldestKey)
	}
}

func (a *API) clearLoginFailures(ip string) {
	a.loginMu.Lock()
	delete(a.loginAttempts, ip)
	// Bound the in-memory map in case the service receives requests from many addresses.
	if len(a.loginAttempts) > 4096 {
		now := time.Now()
		for key, entry := range a.loginAttempts {
			if now.After(entry.resetAt) {
				delete(a.loginAttempts, key)
			}
		}
	}
	a.loginMu.Unlock()
}
