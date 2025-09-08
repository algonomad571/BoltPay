package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"payment-gateway-simulator/internal/services"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

type Handlers struct {
	paymentService    *services.PaymentService
	refundService     *services.RefundService
	validationService *services.ValidationService
}

type CreatePaymentRequest struct {
	Amount          int64  `json:"amount"`
	Currency        string `json:"currency"`
	CardNumber      string `json:"card_number"`
	ExpiryMonth     int    `json:"expiry_month"`
	ExpiryYear      int    `json:"expiry_year"`
	CVV             string `json:"cvv"`
	MerchantID      string `json:"merchant_id"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

type CreateRefundRequest struct {
	PaymentID       string `json:"payment_id"`
	Amount          int64  `json:"amount"`
	Reason          string `json:"reason"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

func NewHandlers(paymentService *services.PaymentService, refundService *services.RefundService, validationService *services.ValidationService) *Handlers {
	return &Handlers{
		paymentService:    paymentService,
		refundService:     refundService,
		validationService: validationService,
	}
}

func (h *Handlers) CreatePayment(w http.ResponseWriter, r *http.Request) {
	var req CreatePaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload", err.Error())
		return
	}

	// Get idempotency key from header if not in body
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}

	// Validate request
	if err := h.validationService.ValidatePaymentRequest(
		req.Amount, req.Currency, req.CardNumber, req.CVV, req.ExpiryMonth, req.ExpiryYear,
	); err != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "validation_error", "Payment validation failed", err.Error())
		return
	}

	// Perform fraud check
	fraudResult := h.validationService.PerformFraudCheck(req.Amount, req.CardNumber, req.MerchantID)
	if fraudResult.Decision == "deny" {
		h.writeErrorResponse(w, http.StatusForbidden, "fraud_detected", "Transaction denied due to fraud risk", fraudResult.Reason)
		return
	}

	// Create payment
	payment, err := h.paymentService.CreatePayment(
		req.Amount, req.Currency, req.CardNumber, req.CVV,
		req.ExpiryMonth, req.ExpiryYear, req.MerchantID, req.IdempotencyKey,
	)
	if err != nil {
		if err == services.ErrDuplicatePayment {
			h.writeErrorResponse(w, http.StatusConflict, "duplicate_payment", "Payment already exists", err.Error())
		} else {
			h.writeErrorResponse(w, http.StatusInternalServerError, "payment_error", "Failed to create payment", err.Error())
		}
		return
	}

	// Start async processing
	if err := h.paymentService.ProcessPaymentAsync(payment.ID); err != nil {
		logrus.Warnf("Failed to start payment processing: %v", err)
	}

	// Return payment response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(payment)
}

func (h *Handlers) GetPayment(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	paymentID := vars["id"]

	payment, err := h.paymentService.GetPayment(paymentID)
	if err != nil {
		if err.Error() == "record not found" {
			h.writeErrorResponse(w, http.StatusNotFound, "payment_not_found", "Payment not found", paymentID)
		} else {
			h.writeErrorResponse(w, http.StatusInternalServerError, "database_error", "Failed to retrieve payment", err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payment)
}

func (h *Handlers) CreateRefund(w http.ResponseWriter, r *http.Request) {
	var req CreateRefundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Invalid JSON payload", err.Error())
		return
	}

	// Get idempotency key from header if not in body
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}

	// Basic validation
	if req.PaymentID == "" {
		h.writeErrorResponse(w, http.StatusBadRequest, "validation_error", "payment_id is required", "")
		return
	}

	if req.Amount <= 0 {
		h.writeErrorResponse(w, http.StatusBadRequest, "validation_error", "amount must be positive", "")
		return
	}

	// Create refund
	refund, err := h.refundService.CreateRefund(req.PaymentID, req.Amount, req.Reason, req.IdempotencyKey)
	if err != nil {
		switch err {
		case services.ErrPaymentNotFound:
			h.writeErrorResponse(w, http.StatusNotFound, "payment_not_found", "Payment not found", req.PaymentID)
		case services.ErrPaymentNotSucceeded:
			h.writeErrorResponse(w, http.StatusBadRequest, "payment_not_succeeded", "Payment must be succeeded to refund", "")
		case services.ErrRefundAmountExceeds:
			h.writeErrorResponse(w, http.StatusBadRequest, "refund_amount_exceeds", "Refund amount exceeds payment amount", "")
		case services.ErrDuplicateRefund:
			h.writeErrorResponse(w, http.StatusConflict, "duplicate_refund", "Refund already exists", err.Error())
		default:
			h.writeErrorResponse(w, http.StatusInternalServerError, "refund_error", "Failed to create refund", err.Error())
		}
		return
	}

	// Start async processing
	if err := h.refundService.ProcessRefundAsync(refund.ID); err != nil {
		logrus.Warnf("Failed to start refund processing: %v", err)
	}

	// Return refund response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(refund)
}

func (h *Handlers) GetRefund(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	refundID := vars["id"]

	refund, err := h.refundService.GetRefund(refundID)
	if err != nil {
		if err.Error() == "record not found" {
			h.writeErrorResponse(w, http.StatusNotFound, "refund_not_found", "Refund not found", refundID)
		} else {
			h.writeErrorResponse(w, http.StatusInternalServerError, "database_error", "Failed to retrieve refund", err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(refund)
}

func (h *Handlers) GetHealth(w http.ResponseWriter, r *http.Request) {
	health := map[string]interface{}{
		"status":    "healthy",
		"timestamp": "2025-01-11T20:38:13.000Z",
		"version":   "1.0.0",
		"services": map[string]string{
			"database":    "connected",
			"event_bus":   "running",
			"payments":    "operational",
			"refunds":     "operational",
			"validation":  "operational",
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

func (h *Handlers) GetMetrics(w http.ResponseWriter, r *http.Request) {
	paymentMetrics := h.paymentService.GetMetrics()
	refundMetrics := h.refundService.GetMetrics()

	metrics := map[string]interface{}{
		"payments": map[string]interface{}{
			"total":      paymentMetrics.TotalPayments,
			"successful": paymentMetrics.SuccessfulPayments,
			"failed":     paymentMetrics.FailedPayments,
			"avg_processing_time_ms": func() int64 {
				if paymentMetrics.TotalPayments > 0 {
					return int64(paymentMetrics.ProcessingTime) / paymentMetrics.TotalPayments / int64(1000000)
				}
				return 0
			}(),
		},
		"refunds": map[string]interface{}{
			"total":      refundMetrics.TotalRefunds,
			"successful": refundMetrics.SuccessfulRefunds,
			"failed":     refundMetrics.FailedRefunds,
			"avg_processing_time_ms": func() int64 {
				if refundMetrics.TotalRefunds > 0 {
					return int64(refundMetrics.ProcessingTime) / refundMetrics.TotalRefunds / int64(1000000)
				}
				return 0
			}(),
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metrics)
}

func (h *Handlers) GetSupportedCurrencies(w http.ResponseWriter, r *http.Request) {
	currencies := h.validationService.GetSupportedCurrencies()
	
	response := map[string]interface{}{
		"currencies": currencies,
		"count":      len(currencies),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *Handlers) writeErrorResponse(w http.ResponseWriter, statusCode int, code, message, details string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	
	errorResp := ErrorResponse{
		Error:   message,
		Code:    code,
		Details: details,
	}
	
	json.NewEncoder(w).Encode(errorResp)
}

// Middleware
func (h *Handlers) LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Create a response writer wrapper to capture status code
		wrapper := &responseWrapper{ResponseWriter: w, statusCode: http.StatusOK}
		
		next.ServeHTTP(wrapper, r)
		
		logrus.WithFields(logrus.Fields{
			"method":      r.Method,
			"path":        r.URL.Path,
			"status":      wrapper.statusCode,
			"duration":    time.Since(start),
			"user_agent":  r.UserAgent(),
			"remote_addr": r.RemoteAddr,
		}).Info("HTTP request")
	})
}

func (h *Handlers) CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key")
		
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) RateLimitMiddleware(next http.Handler) http.Handler {
	// Simple rate limiting - in production, use Redis or similar
	clients := make(map[string][]time.Time)
	var mutex sync.RWMutex
	
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientIP := getClientIP(r)
		now := time.Now()
		
		mutex.Lock()
		timestamps := clients[clientIP]
		
		// Remove old timestamps (older than 1 minute)
		filtered := make([]time.Time, 0, len(timestamps))
		for _, ts := range timestamps {
			if now.Sub(ts) < time.Minute {
				filtered = append(filtered, ts)
			}
		}
		
		// Check rate limit (100 requests per minute)
		if len(filtered) >= 100 {
			mutex.Unlock()
			h.writeErrorResponse(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Too many requests", "Limit: 100 requests per minute")
			return
		}
		
		// Add current request
		clients[clientIP] = append(filtered, now)
		mutex.Unlock()
		
		next.ServeHTTP(w, r)
	})
}

type responseWrapper struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWrapper) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header
	xff := r.Header.Get("X-Forwarded-For")
	if xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}
	
	// Check X-Real-IP header
	xri := r.Header.Get("X-Real-IP")
	if xri != "" {
		return xri
	}
	
	// Fallback to RemoteAddr
	return r.RemoteAddr
}