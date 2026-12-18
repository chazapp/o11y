package http

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/chazapp/o11y/apps/auth/jwt"
	"github.com/chazapp/o11y/apps/auth/models"
	o11y "github.com/chazapp/o11y/lib/observability/v1"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// port int, host string, db string, jwtPrivateKeyPath string, jwtPublicKeyPath string
type AuthServer struct {
	Port               int
	Host               string
	Domain             string
	DbConn             string
	JwtPrivateKeyPath  string
	JwtPublicKeyPath   string
	CORSAllowedOrigins []string
}

type JWKS struct {
	Keys []jose.JSONWebKey `json:"keys"`
}

type AuthRouter struct {
	cfg        *AuthServer
	db         *gorm.DB
	jwkPublic  jose.JSONWebKey
	jwkPrivate jose.JSONWebKey
}

type AuthRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func NewAuthRouter(authServerCfg *AuthServer, testing bool) (*AuthRouter, error) {
	jwkPrivate, jwkPublic, err := jwt.LoadJWTKeys(authServerCfg.JwtPrivateKeyPath, authServerCfg.JwtPublicKeyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load JWT keys: %v", err)
	}
	var db *gorm.DB
	if !testing {
		db, err = gorm.Open(postgres.Open(authServerCfg.DbConn), &gorm.Config{})
		if err != nil {
			log.Fatal().Err(err).Msg("failed to connect to database")
		}
		err := db.AutoMigrate(&models.User{})
		if err != nil {
			return nil, fmt.Errorf("failed to automigrate db: %v", err)
		}

	}

	return &AuthRouter{
		cfg:        authServerCfg,
		db:         db,
		jwkPublic:  jwkPublic,
		jwkPrivate: jwkPrivate,
	}, nil
}

func (r *AuthRouter) Register(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "Invalid request"})
		return
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	user := models.User{
		Email:    req.Email,
		Password: string(hashedPassword),
	}
	if err := r.db.Create(&user).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	token, err := jwt.GenerateJWT("24h", user.Email, r.jwkPrivate)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}
	c.SetSameSite(http.SameSiteNoneMode)
	c.SetCookie("auth", token, 86400, "/", r.cfg.Domain, true, true)
	c.JSON(http.StatusOK, gin.H{"token": token, "email": user.Email})
}

func (r *AuthRouter) Login(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	var user models.User
	if err := r.db.Where("email = ?", req.Email).First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	token, err := jwt.GenerateJWT("24h", user.Email, r.jwkPrivate)
	if err != nil {
		log.Error().Err(err).Msg("failed to generate JWT")
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}
	c.SetSameSite(http.SameSiteNoneMode)
	c.SetCookie("auth", token, 86400, "/", r.cfg.Domain, true, true)
	c.JSON(200, gin.H{"token": token, "email": user.Email})
}

func (r *AuthRouter) Me(c *gin.Context) {
	u, exist := c.Get("user")
	if !exist {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header"})
		return
	}
	user := u.(models.User)
	c.JSON(http.StatusOK, gin.H{
		"email": user.Email,
	})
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
		if err := r.db.Where("email = ?", claims.Email).First(&user).Error; err != nil {
			cleanup(c)
			return

		}
		c.Set("user", user)
		c.Next()
	}
}

func (c *AuthServer) Run(ctx context.Context) error {
	engine := gin.New()
	o11yMW, shutdownFuncs, err := o11y.NewObservabilityMiddleware(
		ctx,
		o11y.WithLogFormat("json"),
		o11y.WithSkipPaths([]string{"/health", "/metrics"}),
	)

	defer func() {
		for _, f := range shutdownFuncs {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := f(ctx); err != nil {
				log.Error().Err(err).Msg("fail to run shutdown func")
			}
		}
		log.Info().Msg("Shutdown gracefully")
	}()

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
