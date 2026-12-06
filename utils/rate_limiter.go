package utils

import (
	"fmt"
	"net/http"
	"os"
	"strconv"

	"golang.org/x/time/rate"
)

func NewRateLimiter() (func(http.Handler) http.Handler, error) {
	requestsPerSecond, err := positiveEnv("RATE_LIMIT", 1000)
	if err != nil {
		return nil, err
	}
	burst, err := positiveEnv("RATE_BURST", 100)
	if err != nil {
		return nil, err
	}
	limiter := rate.NewLimiter(rate.Limit(requestsPerSecond), burst)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow() {
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

func positiveEnv(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return value, nil
}
