package api

import (
	"net/http"

	"github.com/gorilla/mux"
)

func SetupRoutes(router *mux.Router, handlers *Handlers) {
	// Apply middleware
	router.Use(handlers.LoggingMiddleware)
	router.Use(handlers.CORSMiddleware)
	router.Use(handlers.RateLimitMiddleware)

	// Health and monitoring endpoints
	router.HandleFunc("/health", handlers.GetHealth).Methods("GET")
	router.HandleFunc("/metrics", handlers.GetMetrics).Methods("GET")

	// API v1 routes
	api := router.PathPrefix("/api/v1").Subrouter()

	// Payment endpoints
	api.HandleFunc("/payments", handlers.CreatePayment).Methods("POST")
	api.HandleFunc("/payments/{id}", handlers.GetPayment).Methods("GET")

	// Refund endpoints
	api.HandleFunc("/refunds", handlers.CreateRefund).Methods("POST")
	api.HandleFunc("/refunds/{id}", handlers.GetRefund).Methods("GET")

	// Utility endpoints
	api.HandleFunc("/currencies", handlers.GetSupportedCurrencies).Methods("GET")

	// Static file serving (for documentation, etc.)
	router.PathPrefix("/docs/").Handler(http.StripPrefix("/docs/", http.FileServer(http.Dir("./docs/"))))
}