package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	problems_ctrl "sust-oj/back/controllers/v1/problems"
	"sust-oj/back/database"
	v1 "sust-oj/back/routers/v1"
	"sust-oj/back/services"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	_ "sust-oj/back/docs"
)

// @title						SUST OJ API
// @version					1.0
// @description				This is the API server for SUST OJ.
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
func main() {
	if err := LoadConfig(); err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// JUDGE_SERVER_SECRET must always be explicitly set; an empty or default
	// value would leave judge endpoints open to anyone in production.
	if GetConfig().JudgeServerSecret == "" {
		if GetConfig().Environment != "development" {
			log.Fatal("JUDGE_SERVER_SECRET must be set in non-development environments")
		}
		log.Println("WARNING: JUDGE_SERVER_SECRET is not set — judge endpoints are unprotected (development mode only)")
	}

	log.Println("Will listen to port ", GetConfig().Port)

	// Initialize Database connection pool
	log.Println("Connecting to database...")
	if err := database.InitDB(GetConfig().DbDSN); err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	log.Println("Database connection established.")

	// Initialize S3 Storage service
	log.Println("Initializing S3 storage...")
	cfg := GetConfig()

	// Propagate max testcase file size config to controllers
	problems_ctrl.MaxTestcaseFileSize = cfg.MaxTestcaseFileSize

	if err := services.InitS3(cfg.S3Endpoint, cfg.S3Region, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3BucketName); err != nil {
		log.Fatalf("failed to initialize S3 storage: %v", err)
	}
	log.Println("S3 storage initialized successfully.")

	// Initialize Redis connection
	log.Println("Initializing Redis connection...")
	if cfg.RedisAddr != "" {
		if err := services.InitRedis(cfg.RedisAddr); err != nil {
			log.Printf("WARNING: Failed to connect to Redis at %s: %v. Rate limiter will use in-memory fallback.", cfg.RedisAddr, err)
		} else {
			log.Println("Redis connected successfully.")
		}
	} else {
		log.Println("Redis address is empty. Rate limiter will use in-memory fallback.")
	}

	// Initialize Email service
	log.Println("Initializing Email service...")
	services.InitEmailService(
		cfg.SMTPHost,
		cfg.SMTPPort,
		cfg.SMTPUsername,
		cfg.SMTPPassword,
		cfg.SMTPSender,
	)
	log.Println("Email service initialized successfully.")

	// Initialize RabbitMQ service
	log.Println("Initializing RabbitMQ service...")
	if err := services.InitRabbitMQ(cfg.RabbitMQURL); err != nil {
		log.Fatalf("failed to initialize RabbitMQ service: %v", err)
	}
	defer services.CloseRabbitMQ()
	log.Println("RabbitMQ service initialized successfully.")

	// Start background worker for session cleanup (runs hourly)
	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())
	defer cleanupCancel()
	services.StartExpiredSessionCleanupWorker(cleanupCtx, 1*time.Hour)
	services.StartOrphanedS3CleanupWorker(cleanupCtx, 1*time.Hour)
	
	// Start background worker to republish stale PENDING submissions to RabbitMQ
	services.StartStaleSubmissionsRecoveryWorker(cleanupCtx, 1*time.Minute, 5*time.Minute)

	// Initialize Unified Telemetry (Traces + Logs direct to OTel)
	log.Println("Setting up telemetry...")
	shutdownTelemetry, err := SetupTelemetry("sustoj-backend")
	log.Println("Telemetry setup complete.")
	if err != nil {
		log.Fatalf("failed to init telemetry: %v", err)
	}

	defer func() {
		if err := shutdownTelemetry(context.Background()); err != nil {
			// Fallback to standard log since slog is shutting down
			log.Printf("failed to shutdown telemetry: %v", err)
		}
	}()

	///////////////////////////////////////////
	// Gin setup
	///////////////////////////////////////////
	r := gin.New()
	if err := r.SetTrustedProxies(GetConfig().TrustedProxies); err != nil {
		log.Fatalf("failed to set trusted proxies: %v", err)
	}

	// Register OTel Gin middleware (Auto-creates traces for every HTTP request)
	// Registered first so it encompasses the recovery middleware and records recovered panics as errors.
	r.Use(otelgin.Middleware("sustoj-backend"))

	r.Use(gin.CustomRecovery(func(c *gin.Context, err any) {
		slog.ErrorContext(c.Request.Context(), "panic recovered", "error", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error": gin.H{
				"message": "An unexpected error occurred. Please try again.",
			},
		})
	}))

	// CORS Middleware using FrontendURL from config
	r.Use(func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		frontendURL := GetConfig().FrontendURL

		if origin == frontendURL || frontendURL == "" {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
		} else {
			c.Writer.Header().Set("Access-Control-Allow-Origin", frontendURL)
		}
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	//	@Summary		Health Check
	//	@Description	Returns the health status of the API.
	//	@Tags			System
	//	@Produce		json
	//	@Success		200	{object}	map[string]string
	//	@Router			/health [get]
	r.GET("/health", func(c *gin.Context) {
		ctx := c.Request.Context()
		slog.InfoContext(ctx, "health check endpoint hit", "client_ip", c.ClientIP())

		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	v1.SetupV1Routes(r, GetConfig().JudgeServerSecret)

	// Swagger UI + Scalar API Reference (Dev Only)
	if GetConfig().Environment == "development" {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
		r.GET("/scalar", func(c *gin.Context) {
			html := `<!doctype html>
<html>
  <head>
    <title>SUST OJ API Reference</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
  </head>
  <body>
    <script id="api-reference" data-url="/swagger/doc.json"></script>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
  </body>
</html>`
			c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
		})
	}
	///////////////////////////////////////////
	// Gin setup end
	///////////////////////////////////////////

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", GetConfig().Port),
		Handler: r,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server listen error", "error", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("Server forced to shutdown", "error", err)
	}

	slog.Info("Server exiting")
}
