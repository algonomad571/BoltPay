package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"payment-gateway-simulator/internal/api"
	"payment-gateway-simulator/internal/config"
	"payment-gateway-simulator/internal/db"
	"payment-gateway-simulator/internal/events"
	"payment-gateway-simulator/internal/services"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

var (
	port       = flag.String("port", "8080", "Server port")
	dbPath     = flag.String("db", "payment-gateway.db", "BoltDB database file path")
	logLevel   = flag.String("log", "info", "Log level (debug, info, warn, error)")
	workers    = flag.Int("workers", 100, "Number of worker goroutines")
	simulate   = flag.Bool("simulate", false, "Run simulation mode")
	requests   = flag.Int("requests", 1000, "Number of requests to simulate")
	concurrent = flag.Int("concurrent", 10, "Concurrent clients for simulation")
)

func main() {
	flag.Parse()

	// Configure logging
	level, err := logrus.ParseLevel(*logLevel)
	if err != nil {
		log.Fatalf("Invalid log level: %v", err)
	}
	logrus.SetLevel(level)
	logrus.SetFormatter(&logrus.JSONFormatter{})

	// Load configuration
	cfg := config.Load()
	cfg.Port = *port
	cfg.DBPath = *dbPath
	cfg.Workers = *workers

	// Initialize database
	database, err := db.NewBoltDB(cfg.DBPath)
	if err != nil {
		logrus.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.Close()

	// Initialize event bus
	eventBus := events.NewEventBus()

	// Initialize services
	paymentService := services.NewPaymentService(database, eventBus, cfg.Workers)
	refundService := services.NewRefundService(database, eventBus, cfg.Workers)
	validationService := services.NewValidationService()
	notificationService := services.NewNotificationService(eventBus)

	// Start notification service
	notificationService.Start()
	defer notificationService.Stop()

	if *simulate {
		// Run simulation mode
		simulator := services.NewSimulator(paymentService, refundService)
		simulator.Run(*requests, *concurrent)
		return
	}

	// Initialize API handlers
	handlers := api.NewHandlers(paymentService, refundService, validationService)

	// Setup routes
	router := mux.NewRouter()
	api.SetupRoutes(router, handlers)

	// Start server
	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	go func() {
		logrus.Infof("Payment Gateway Simulator starting on port %s", cfg.Port)
		logrus.Infof("Workers: %d, Database: %s", cfg.Workers, cfg.DBPath)
		
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logrus.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logrus.Info("Shutting down server...")
	fmt.Println("Server shut down gracefully")
}