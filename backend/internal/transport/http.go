package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"

	"sakulab/internal/app"
	"sakulab/internal/delivery"
	d "sakulab/internal/domain"
)

var latency = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Name: "wallet_http_seconds",
		Help: "Latency by route and status",
	},
	[]string{"route", "status"},
)

type API struct {
	S      *app.Service
	Hub    *delivery.Hub
	Redis  *redis.Client
	mu     sync.Mutex
	hits   map[string]int
	minute int64
}

func (a *API) allowed(ctx context.Context, key string, limit int) bool {
	now := time.Now().Unix() / 60
	if a.Redis != nil {
		short, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		defer cancel()
		n, e := a.Redis.Eval(short, "local n=redis.call('INCR',KEYS[1]); if n==1 then "+
			"redis.call('EXPIRE',KEYS[1],65) end; return n ", []string{"sl:" + strconv.FormatInt(now, 10) + ":" + key}).Int()
		if e == nil {
			return n <= limit
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.minute != now {
		a.hits = map[string]int{}
		a.minute = now
	}
	a.hits[key]++
	return a.hits[key] <= limit
}

func read(c echo.Context, v any) error {
	if !strings.HasPrefix(
		strings.ToLower(c.Request().Header.Get("Content-Type")),
		"application/json",
	) {
		return d.Invalid
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(v) != nil || decoder.Decode(new(any)) != io.EOF {
		return d.Invalid
	}
	return nil
}

func reply(c echo.Context, status int) func(any, error) error {
	return func(value any, err error) error {
		if err != nil {
			return err
		}
		return c.JSON(status, value)
	}
}

func (a *API) respond(c echo.Context, r app.Auth, logout bool) error {
	for _, ck := range []*http.Cookie{{Name: "refresh_token", Value: r.Refresh, HttpOnly: true}, {Name: "csrf_token", Value: r.CSRF}} {
		ck.Path = "/"
		ck.SameSite = http.SameSiteStrictMode
		ck.Secure = a.S.C.Secure
		ck.MaxAge = 604800
		if logout {
			ck.MaxAge = -1
		}
		c.SetCookie(ck)
	}
	if logout {
		return c.NoContent(204)
	}
	return c.JSON(200, r)
}

func (a *API) Handler() *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.IPExtractor = echo.ExtractIPDirect()
	e.HTTPErrorHandler = func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}
		var f *d.Fault
		var he *echo.HTTPError
		if !errors.As(err, &f) {
			if errors.As(err, &he) {
				f = d.Fail(he.Code, "HTTP_ERROR", http.StatusText(he.Code))
			} else {
				slog.Error("request failed", "request_id", c.Response().Header().Get("X-Request-ID"), "route", c.Path())
				f = d.Fail(503, "TEMPORARILY_UNAVAILABLE", "Layanan belum siap. Periksa status sebelum mengulang.")
			}
		}
		_ = c.JSON(
			f.Status,
			map[string]string{
				"code":       f.Code,
				"message":    f.Message,
				"request_id": c.Response().Header().Get("X-Request-ID"),
			},
		)
	}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			rid := uuid.NewString()
			h := c.Response().Header()
			h.Set("X-Request-ID", rid)
			h.Set("Cache-Control", "no-store")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			ctx, span := otel.Tracer("api").
				Start(c.Request().Context(), c.Request().Method+" "+c.Path())
			defer span.End()
			span.SetAttributes(attribute.String("request.id", rid))
			c.SetRequest(c.Request().WithContext(ctx))
			err := next(c)
			if err != nil {
				e.HTTPErrorHandler(err, c)
			}
			duration := time.Since(start)
			status := c.Response().Status
			latency.WithLabelValues(c.Path(), strconv.Itoa(status)).Observe(duration.Seconds())
			if strings.HasPrefix(c.Path(), "/v1/") {
				slog.Info(
					"http",
					"request_id",
					rid,
					"route",
					c.Path(),
					"status",
					status,
					"ms",
					duration.Milliseconds(),
					"trace_id",
					span.SpanContext().TraceID().String(),
				)
			}
			return nil
		}
	}, middleware.Recover())
	e.GET("/healthz", func(c echo.Context) error { return c.NoContent(200) })
	e.GET("/readyz", func(c echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), time.Second)
		defer cancel()
		var n int
		if a.S.DB.GetContext(
			ctx,
			&n,
			"SELECT COUNT(*) FROM accounts WHERE id=?",
			d.ClearingID,
		) != nil ||
			n != 1 {
			return c.NoContent(503)
		}
		return c.NoContent(200)
	})
	e.GET("/metrics", echo.WrapHandler(promhttp.Handler()))
	g := e.Group("/v1")
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			origin := c.Request().Header.Get("Origin")
			if origin != "" && origin != a.S.C.Origin {
				return d.Forbidden
			}
			limit := 300
			if c.Path() == "/v1/auth/login" || c.Path() == "/v1/auth/register" {
				limit = 25
			}
			if !a.allowed(c.Request().Context(), c.RealIP()+c.Path(), limit) {
				return d.Limited
			}
			return next(c)
		}
	})
	g.POST("/auth/register", func(c echo.Context) error {
		var in app.Registration
		if er := read(c, &in); er != nil {
			return er
		}
		return reply(c, 201)(a.S.Register(c.Request().Context(), in, false))
	})
	g.POST("/auth/login", func(c echo.Context) error {
		var in struct{ Email, Password string }
		if err := read(c, &in); err != nil {
			return err
		}
		auth, err := a.S.Login(c.Request().Context(), in.Email, in.Password)
		if err != nil {
			return err
		}
		return a.respond(c, auth, false)
	})
	for _, op := range []string{"refresh", "logout"} {
		g.POST("/auth/"+op, func(c echo.Context) error {
			if c.Request().Header.Get("Origin") != a.S.C.Origin {
				return d.Forbidden
			}
			cookie, er := c.Cookie("refresh_token")
			if er != nil {
				return d.Unauthenticated
			}
			auth, er := a.S.Rotate(
				c.Request().Context(),
				cookie.Value,
				c.Request().Header.Get("X-CSRF-Token"),
				op == "logout",
			)
			if er != nil {
				return er
			}
			return a.respond(c, auth, op == "logout")
		})
	}
	a.routes(g)
	return e
}

type endpoint func(echo.Context, context.Context, app.Actor, string, string) error

func (a *API) auth(role string, write bool, next endpoint) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		bearer, ok := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
		if !ok {
			return d.Unauthenticated
		}
		u, err := a.S.Authorize(ctx, bearer)
		if err != nil {
			return err
		}
		if u.Role != role {
			return d.Forbidden
		}
		i, k := c.Param("id"), c.Request().Header.Get("Idempotency-Key")
		if (i != "" && (len(i) != 36 || uuid.Validate(i) != nil)) ||
			(write && (len(k) != 36 || uuid.Validate(k) != nil)) {
			return d.Invalid
		}
		return next(c, ctx, u, i, k)
	}
}
