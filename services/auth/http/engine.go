package http

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	o11y "github.com/chazapp/o11y/lib/observability/v1"
	"github.com/chazapp/o11y/services/auth/jwt"
	"github.com/chazapp/o11y/services/auth/models"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	"github.com/rs/zerolog/log"
)

type AuthServer struct {
	Port               int
	Host               string
	Domain             string
	DbConn             string
	JwtPrivateKeyPath  string
	JwtPublicKeyPath   string
	CORSAllowedOrigins []string
}

func (r *AuthRouter) AuthMiddleware() gin.HandlerFunc {
	cleanup := func(c *gin.Context) {
		c.SetCookie("auth", "", -1, "/", r.cfg.Domain, true, true)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header"})
		c.Abort()
	}

	return func(c *gin.Context) {
		token := ""
		authCookie, _ := c.Cookie("auth")
		authHeader := c.GetHeader("Authorization")

		if authCookie != "" {
			token = authCookie
		} else if authHeader != "" {
			tok, found := strings.CutPrefix(authHeader, "Bearer ")
			if !found {
				cleanup(c)
				return
			}
			token = tok
		} else {
			cleanup(c)
			return
		}

		claims, err := jwt.VerifyJWT(token, r.jwkPublic)
		if err != nil {
			cleanup(c)
			return
		}
		var user models.User
		if err := r.db.WithContext(c.Request.Context()).Where("email = ?", claims.Email).First(&user).Error; err != nil {
			cleanup(c)
			return

		}
		c.Set("user", user)
		c.Next()
	}
}

func Shutdown(shutdownFuncs []func(context.Context) error) {
	for _, f := range shutdownFuncs {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := f(ctx); err != nil {
			log.Error().Err(err).Msg("fail to run shutdown func")
		}
	}
	log.Info().Msg("Shutdown gracefully")
}

func (c *AuthServer) Run(ctx context.Context) error {
	engine := gin.New()
	o11yMW, shutdownFuncs, err := o11y.NewObservabilityMiddleware(
		ctx,
		o11y.WithLogFormat("json"),
		o11y.WithSkipPaths([]string{"/health", "/metrics"}),
	)
	if err != nil {
		return fmt.Errorf("failed to create Observability middleware: %v", err)
	}

	engine.Use(o11yMW)
	engine.Use(gin.Recovery())

	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = c.CORSAllowedOrigins
	corsConfig.AllowCredentials = true
	engine.Use(cors.New(corsConfig))

	authRouter, err := NewAuthRouter(c, false)

	if err != nil {
		return fmt.Errorf("failed to create AuthRouter: %v", err)
	}

	engine.POST("/register", authRouter.Register)
	engine.POST("/login", authRouter.Login)
	engine.GET("/me", authRouter.AuthMiddleware(), authRouter.Me)

	engine.GET("/.well-known/jwks.json", func(c *gin.Context) {
		jwks := JWKS{
			Keys: []jose.JSONWebKey{authRouter.jwkPublic},
		}
		c.JSON(200, jwks)
	})

	engine.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	srv := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", c.Host, c.Port),
		Handler: engine,
	}
	shutdownFuncs = append(shutdownFuncs, srv.Shutdown)
	defer Shutdown(shutdownFuncs)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("listen")
		}
	}()

	<-ctx.Done()
	return nil
}
