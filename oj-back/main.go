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
	v1 "sust-oj/back/routers/v1"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

func main() {
	if err := LoadConfig(); err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	log.Println("Will listen to port ", GetConfig().Port)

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

	// Register OTel Gin middleware (Auto-creates traces for every HTTP request)
	r.Use(otelgin.Middleware("sustoj-backend"))

	r.GET("/health", func(c *gin.Context) {
		ctx := c.Request.Context()
		slog.InfoContext(ctx, "health check endpoint hit", "client_ip", c.ClientIP())

		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	v1.SetupV1Routes(r)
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
