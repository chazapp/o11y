package http

import (
	"context"
	"fmt"

	"math/rand/v2"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	o11y "github.com/chazapp/o11y/lib/observability/v1"
	"github.com/chazapp/services/url-shortner/models"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/plugin/opentelemetry/tracing"
)

type URLShortnerRouter struct {
	db *gorm.DB
}

type CreateShortLinkRequest struct {
	URL string `json:"url"`
}

func NewURLShortnerRouter(dbConn string) (*URLShortnerRouter, error) {
	db, err := gorm.Open(postgres.Open(dbConn), &gorm.Config{})
	if err != nil {
		log.Err(err).Msg("gorm: failed to connect to database")
		return nil, err
	}
	if err := db.Use(tracing.NewPlugin(tracing.WithoutMetrics())); err != nil {
		log.Err(err).Msg("gorm: failed to enable tracing plugin")
		return nil, err
	}
	err = db.AutoMigrate(&models.ShortLink{})
	if err != nil {
		log.Err(err).Msg("gorm: failed to enable tracing plugin")
		return nil, err
	}
	return &URLShortnerRouter{
		db: db,
	}, nil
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

func Run(ctx context.Context, port int, host string, db string) error {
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

	urlShortnerRouter, err := NewURLShortnerRouter(db)
	if err != nil {
		return err
	}

	engine.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})
	engine.POST("/", urlShortnerRouter.CreateShortLink)
	engine.GET("/s/:short_url", urlShortnerRouter.GetShortLink)
	srv := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", host, port),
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

func generateShortURL() string {
	// Placeholder function to generate a short URL
	const charset = "abcdefghijklmnopqrstuvwxyz"
	result := make([]byte, 15)
	for i := range result {
		result[i] = charset[rand.IntN(len(charset))]
	}
	return string(result)
}

func getAuthorFromJWTClaims(c *gin.Context) string {
	auth := c.Request.Header.Get("Authorization")
	if auth == "" {
		return "Anon"
	}
	return "NotAnon"
}

func (r *URLShortnerRouter) CreateShortLink(c *gin.Context) {
	var req CreateShortLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "Invalid request"})
		return
	}

	shortLink := models.ShortLink{
		URL:      req.URL,
		ShortURL: generateShortURL(),
		Author:   getAuthorFromJWTClaims(c),
	}
	if err := r.db.WithContext(c.Request.Context()).Create(&shortLink).Error; err != nil {
		c.JSON(500, gin.H{"error": "Failed to create short link"})
		return
	}
	c.JSON(201, gin.H{"short_url": shortLink.ShortURL})
}

func (r *URLShortnerRouter) GetShortLink(c *gin.Context) {
	shortURL := c.Param("short_url")
	var shortLink models.ShortLink
	if err := r.db.WithContext(c.Request.Context()).Where("short_url = ?", shortURL).First(&shortLink).Error; err != nil {
		c.JSON(404, gin.H{"error": "Short link not found"})
		return
	}
	c.Header("Location", shortLink.URL)
	c.JSON(301, gin.H{"url": shortLink.URL})
}
