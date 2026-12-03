package bootstrap

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth"
	"golang_boilerplate_module/internal/modules/health"
	"golang_boilerplate_module/internal/modules/payments"
	"golang_boilerplate_module/internal/modules/plans"
	"golang_boilerplate_module/internal/modules/security"
	"golang_boilerplate_module/internal/modules/users"
	"golang_boilerplate_module/internal/shared/domain/providers"
	sharedfx "golang_boilerplate_module/internal/shared/infra"
	"golang_boilerplate_module/internal/shared/infra/http/middleware"
	"golang_boilerplate_module/internal/shared/infra/persistence"
	"golang_boilerplate_module/internal/shared/infra/providers/background"

	otelfiber "github.com/gofiber/contrib/otelfiber/v2"
	"github.com/gofiber/fiber/v2"
	fibercors "github.com/gofiber/fiber/v2/middleware/cors"
	fiberrecover "github.com/gofiber/fiber/v2/middleware/recover"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

// corsMaxAgeSeconds is how long a browser may cache a preflight answer.
const corsMaxAgeSeconds = 600

func NewFiberApp(cfg *config.Config, logger providers.LoggerProvider, limits *middleware.RateLimits) (*fiber.App, error) {
	trustedProxies, err := middleware.ParseTrustedProxies(cfg.HTTP.TrustedProxies)
	if err != nil {
		return nil, err
	}

	app := fiber.New(fiber.Config{
		ErrorHandler: middleware.NewErrorHandler(logger),

		// Limits: a slow or oversized request must not hold a connection
		// (and its memory) forever.
		BodyLimit:    cfg.HTTP.BodyLimitBytes,
		ReadTimeout:  time.Duration(cfg.HTTP.ReadTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(cfg.HTTP.WriteTimeoutSeconds) * time.Second,
		IdleTimeout:  time.Duration(cfg.HTTP.IdleTimeoutSeconds) * time.Second,

		// Forwarded headers (scheme, host) are only honoured when the socket
		// peer is one of our proxies. The client address is resolved by
		// middleware.ResolveClientIP.
		EnableTrustedProxyCheck: true,
		TrustedProxies:          cfg.HTTP.TrustedProxies,

		DisableStartupMessage: cfg.App.IsProduction(),
	})

	// Outermost: the HTTP engine does not recover handler panics, so without
	// this one panic in any handler ends the process.
	app.Use(fiberrecover.New())
	app.Use(otelfiber.Middleware(
		// The request metrics are recorded by middleware.HTTPMetrics with
		// bounded labels; the ones of otelfiber are labelled with the Host
		// header and the raw method, which the client controls.
		otelfiber.WithoutMetrics(true),
		// The client address is personal data and, behind a proxy, the
		// proxy's. The resolved address is not needed in traces.
		otelfiber.WithCollectClientIP(false),
		otelfiber.WithCustomAttributes(middleware.RedactedURLAttributes),
	))
	app.Use(middleware.RequestID(logger))
	app.Use(middleware.HTTPMetrics())
	app.Use(middleware.SecurityHeaders(cfg.App.IsProduction()))
	if len(cfg.HTTP.CORSAllowedOrigins) > 0 {
		app.Use(fibercors.New(fibercors.Config{
			AllowOrigins:     strings.Join(cfg.HTTP.CORSAllowedOrigins, ","),
			AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
			AllowHeaders:     "Authorization,Content-Type,X-Request-ID,X-Device-ID",
			ExposeHeaders:    "X-Request-ID,Retry-After",
			AllowCredentials: true,
			MaxAge:           corsMaxAgeSeconds,
		}))
	}
	app.Use(middleware.ResolveClientIP(trustedProxies))
	app.Use(limits.Global())
	app.Use(middleware.BoundedBodyDecode(cfg.HTTP.BodyLimitBytes))

	return app, nil
}

func StartFiberApp(
	lc fx.Lifecycle,
	app *fiber.App,
	cfg *config.Config,
	logger providers.LoggerProvider,
	db *gorm.DB,
	tasks *background.Runner,
) {
	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			addr := fmt.Sprintf(":%d", cfg.App.Port)
			logger.Info("Server starting",
				"addr", addr,
				"env", cfg.App.Env,
				"version", cfg.App.Version,
			)
			go func() {
				if err := app.Listen(addr); err != nil {
					logger.Error("Server stopped with error", "error", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("Shutting down gracefully...")
			_ = app.ShutdownWithContext(ctx)
			// Emails queued by requests already answered still need the
			// database and the SMTP connection.
			if err := tasks.Wait(ctx); err != nil {
				logger.Warn("Background tasks did not finish before shutdown", "error", err.Error())
			}
			_ = persistence.CloseDB(db)
			_ = logger.Sync()
			return nil
		},
	})
}

var App = fx.Options(
	fx.Provide(config.NewConfig),
	fx.Provide(NewFiberApp),
	sharedfx.Module,
	health.Module,
	users.Module,
	security.Module,
	auth.Module,
	payments.Module,
	plans.Module,
	fx.Invoke(StartFiberApp),
)
