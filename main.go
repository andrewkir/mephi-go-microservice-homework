package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"

	"go-microservice/handlers"
	"go-microservice/metrics"
	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/utils"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	rateLimit, err := utils.NewRateLimiter()
	if err != nil {
		return err
	}
	var writeAudit func(context.Context, models.AuditEvent) error
	if endpoint := os.Getenv("S3_ENDPOINT"); endpoint != "" {
		bucket := os.Getenv("S3_BUCKET")
		if bucket == "" {
			bucket = "user-audit"
		}
		startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		store, err := services.NewAuditStore(startupCtx, endpoint, bucket, os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"))
		cancel()
		if err != nil {
			return err
		}
		writeAudit = store.Write
	}

	router := mux.NewRouter()
	events := utils.NewAsyncEvents(writeAudit)
	handlers.RegisterUserRoutes(router, services.NewUserService(), events)
	httpMetrics := metrics.NewHTTPMetrics()
	router.Use(httpMetrics.Middleware, rateLimit)
	router.NotFoundHandler = httpMetrics.Middleware(rateLimit(http.NotFoundHandler()))
	router.MethodNotAllowedHandler = httpMetrics.Middleware(rateLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})))

	root := http.NewServeMux()
	root.Handle("GET /metrics", httpMetrics.Handler())
	root.Handle("/", router)

	server := &http.Server{
		Addr:              addr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("Listening on %s", addr)
		serverErrors <- server.ListenAndServe()
	}()

	var serverErr error
	select {
	case <-ctx.Done():
	case serverErr = <-serverErrors:
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := events.Close(shutdownCtx); err != nil {
		return err
	}
	if errors.Is(serverErr, http.ErrServerClosed) {
		return nil
	}
	return serverErr
}
