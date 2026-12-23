package http

import (
	"fmt"
	"net/http"

	"github.com/chazapp/o11y/services/auth/jwt"
	"github.com/chazapp/o11y/services/auth/models"
	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/plugin/opentelemetry/tracing"
)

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
			log.Fatal().Err(err).Msg("gorm: failed to connect to database")
		}
		if err := db.Use(tracing.NewPlugin(tracing.WithoutMetrics())); err != nil {
			log.Fatal().Err(err).Msg("gorm: failed to enable tracing plugin")
		}
		err := db.AutoMigrate(&models.User{})
		if err != nil {
			return nil, fmt.Errorf("gorm: failed to automigrate db: %v", err)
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
	if err := r.db.WithContext(c.Request.Context()).Create(&user).Error; err != nil {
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
	if err := r.db.WithContext(c.Request.Context()).Where("email = ?", req.Email).First(&user).Error; err != nil {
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
		_ = c.Error(err)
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
