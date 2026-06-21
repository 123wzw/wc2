package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"wabiaozhu/analytics-service/config"
	"wabiaozhu/analytics-service/handlers"
	"wabiaozhu/analytics-service/storage"
)

func main() {
	cfg := config.Load()

	store, err := initStorage(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize storage: %v", err)
	}
	defer store.Close()

	h := handlers.NewHandler(store)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", h.HealthCheck)
	mux.HandleFunc("POST /api/v1/outliers/detect", h.DetectOutliers)
	mux.HandleFunc("POST /api/v1/dca/compute", h.ComputeDCA)
	mux.HandleFunc("GET /api/v1/tasks", h.ListTasks)
	mux.HandleFunc("GET /api/v1/tasks/{id}", h.GetTask)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	server := &http.Server{
		Addr:         addr,
		Handler:      withLogging(mux),
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Printf("Server starting on %s", addr)
		log.Printf("  Storage: %s", storageType(cfg))
		log.Printf("  Redis cache: %v", cfg.Redis.Enabled)
		log.Printf("  POST  /api/v1/outliers/detect  - 异常值检测 (method=iqr|zscore)")
		log.Printf("  POST  /api/v1/dca/compute      - 定投策略计算(夏普比率/最大回撤)")
		log.Printf("  GET   /api/v1/tasks            - 任务列表")
		log.Printf("  GET   /api/v1/tasks/{id}       - 单个任务详情")
		log.Printf("  GET   /api/v1/health           - 健康检查")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited gracefully")
}

func initStorage(cfg *config.Config) (storage.Storage, error) {
	var baseStore storage.Storage

	if cfg.Storage.UseMemory || cfg.InfluxDB.Token == "" {
		log.Println("Using in-memory storage (no InfluxDB token provided or STORAGE_USE_MEMORY=true)")
		baseStore = storage.NewMemoryStorage()
	} else {
		log.Println("Connecting to InfluxDB at", cfg.InfluxDB.URL)
		influxCfg := storage.InfluxDBConfig{
			URL:    cfg.InfluxDB.URL,
			Token:  cfg.InfluxDB.Token,
			Org:    cfg.InfluxDB.Org,
			Bucket: cfg.InfluxDB.Bucket,
		}
		var err error
		baseStore, err = storage.NewInfluxDBStorage(influxCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create InfluxDB storage: %w", err)
		}
	}

	if cfg.Redis.Enabled {
		log.Printf("Enabling Redis cache at %s", cfg.Redis.Addr)
		redisCfg := storage.RedisConfig{
			Addr:     cfg.Redis.Addr,
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		}
		cacheStore, err := storage.NewCacheStorage(baseStore, redisCfg)
		if err != nil {
			log.Printf("WARNING: Redis connection failed (%v), falling back to direct storage", err)
			return baseStore, nil
		}
		return cacheStore, nil
	}

	return baseStore, nil
}

func storageType(cfg *config.Config) string {
	if cfg.Storage.UseMemory || cfg.InfluxDB.Token == "" {
		return "memory"
	}
	return "influxdb"
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Printf("[%s] %s %s %d %s", r.Method, r.URL.Path, r.RemoteAddr, rw.statusCode, time.Since(start))
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}
