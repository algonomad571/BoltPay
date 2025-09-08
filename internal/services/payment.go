package services

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"payment-gateway-simulator/internal/db"
	"payment-gateway-simulator/internal/events"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

var (
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrInvalidCard       = errors.New("invalid card details")
	ErrProcessingError   = errors.New("payment processing error")
	ErrDuplicatePayment  = errors.New("duplicate payment")
)

type PaymentService struct {
	db       *db.BoltDB
	eventBus *events.EventBus
	workers  int
	queue    chan *PaymentTask
	wg       sync.WaitGroup
	running  bool
	metrics  *PaymentMetrics
}

type PaymentTask struct {
	Payment  *db.Payment
	Response chan PaymentResult
}

type PaymentResult struct {
	Payment *db.Payment
	Error   error
}

type PaymentMetrics struct {
	mutex           sync.RWMutex
	TotalPayments   int64
	SuccessfulPayments int64
	FailedPayments  int64
	ProcessingTime  time.Duration
}

func NewPaymentService(database *db.BoltDB, eventBus *events.EventBus, workers int) *PaymentService {
	service := &PaymentService{
		db:       database,
		eventBus: eventBus,
		workers:  workers,
		queue:    make(chan *PaymentTask, workers*10),
		metrics:  &PaymentMetrics{},
	}

	service.startWorkers()
	return service
}

func (ps *PaymentService) startWorkers() {
	ps.running = true
	logrus.Infof("Starting %d payment workers", ps.workers)

	for i := 0; i < ps.workers; i++ {
		ps.wg.Add(1)
		go ps.worker(i)
	}
}

func (ps *PaymentService) Stop() {
	if !ps.running {
		return
	}

	logrus.Info("Stopping payment service...")
	ps.running = false
	close(ps.queue)
	ps.wg.Wait()
	logrus.Info("Payment service stopped")
}

func (ps *PaymentService) worker(id int) {
	defer ps.wg.Done()
	
	logrus.Debugf("Payment worker %d started", id)
	
	for task := range ps.queue {
		result := ps.processPayment(task.Payment)
		task.Response <- result
	}
	
	logrus.Debugf("Payment worker %d stopped", id)
}

func (ps *PaymentService) CreatePayment(amount int64, currency, cardNumber, cvv string, expiryMonth, expiryYear int, merchantID, idempotencyKey string) (*db.Payment, error) {
	// Check for duplicate payment using idempotency key
	if idempotencyKey != "" {
		existingPayment, err := ps.db.GetPaymentByIdempotencyKey(idempotencyKey)
		if err == nil {
			logrus.Infof("Duplicate payment detected for idempotency key: %s", idempotencyKey)
			return existingPayment, nil
		} else if err != db.ErrNotFound {
			return nil, err
		}
	}

	payment := &db.Payment{
		ID:              uuid.New().String(),
		Amount:          amount,
		Currency:        currency,
		CardNumber:      maskCardNumber(cardNumber),
		ExpiryMonth:     expiryMonth,
		ExpiryYear:      expiryYear,
		CVV:             cvv, // In real system, this would be tokenized
		Status:          "pending",
		IdempotencyKey:  idempotencyKey,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
		MerchantID:      merchantID,
	}

	// Save to database
	if err := ps.db.SavePayment(payment); err != nil {
		return nil, err
	}

	// Publish payment initiated event
	ps.eventBus.Publish(events.PaymentInitiated, map[string]interface{}{
		"payment_id": payment.ID,
		"amount":     payment.Amount,
		"currency":   payment.Currency,
		"merchant_id": payment.MerchantID,
	})

	logrus.Infof("Payment created: %s, Amount: %d %s", payment.ID, payment.Amount, payment.Currency)
	return payment, nil
}

func (ps *PaymentService) ProcessPaymentAsync(paymentID string) error {
	payment, err := ps.db.GetPayment(paymentID)
	if err != nil {
		return err
	}

	if payment.Status != "pending" {
		return fmt.Errorf("payment %s is not in pending status", paymentID)
	}

	task := &PaymentTask{
		Payment:  payment,
		Response: make(chan PaymentResult, 1),
	}

	select {
	case ps.queue <- task:
		go func() {
			result := <-task.Response
			if result.Error != nil {
				logrus.Errorf("Payment processing failed: %v", result.Error)
			}
		}()
		return nil
	default:
		return errors.New("payment queue full")
	}
}

func (ps *PaymentService) processPayment(payment *db.Payment) PaymentResult {
	start := time.Now()
	
	ps.metrics.mutex.Lock()
	ps.metrics.TotalPayments++
	ps.metrics.mutex.Unlock()

	// Simulate payment processing
	success, err := ps.simulatePaymentProcessing(payment)
	
	now := time.Now()
	payment.UpdatedAt = now
	payment.ProcessedAt = &now

	if err != nil {
		payment.Status = "failed"
		payment.FailureReason = err.Error()
		
		ps.metrics.mutex.Lock()
		ps.metrics.FailedPayments++
		ps.metrics.ProcessingTime += time.Since(start)
		ps.metrics.mutex.Unlock()

		ps.eventBus.Publish(events.PaymentFailed, map[string]interface{}{
			"payment_id": payment.ID,
			"reason":     err.Error(),
			"amount":     payment.Amount,
			"currency":   payment.Currency,
		})
	} else if success {
		payment.Status = "succeeded"
		
		ps.metrics.mutex.Lock()
		ps.metrics.SuccessfulPayments++
		ps.metrics.ProcessingTime += time.Since(start)
		ps.metrics.mutex.Unlock()

		ps.eventBus.Publish(events.PaymentSucceeded, map[string]interface{}{
			"payment_id": payment.ID,
			"amount":     payment.Amount,
			"currency":   payment.Currency,
			"merchant_id": payment.MerchantID,
		})
	}

	// Update payment in database
	if err := ps.db.SavePayment(payment); err != nil {
		return PaymentResult{Payment: payment, Error: err}
	}

	logrus.Infof("Payment processed: %s, Status: %s", payment.ID, payment.Status)
	return PaymentResult{Payment: payment, Error: nil}
}

func (ps *PaymentService) simulatePaymentProcessing(payment *db.Payment) (bool, error) {
	// Simulate processing time
	processingTime := time.Duration(50+rand.Intn(200)) * time.Millisecond
	time.Sleep(processingTime)

	// Basic validation
	if payment.Amount <= 0 {
		return false, errors.New("invalid amount")
	}

	// Simulate random failures (10% failure rate)
	if n, _ := rand.Int(rand.Reader, big.NewInt(100)); n.Int64() < 10 {
		failures := []error{
			ErrInsufficientFunds,
			ErrInvalidCard,
			ErrProcessingError,
		}
		failureIndex, _ := rand.Int(rand.Reader, big.NewInt(int64(len(failures))))
		return false, failures[failureIndex.Int64()]
	}

	return true, nil
}

func (ps *PaymentService) GetPayment(id string) (*db.Payment, error) {
	return ps.db.GetPayment(id)
}

func (ps *PaymentService) GetMetrics() *PaymentMetrics {
	ps.metrics.mutex.RLock()
	defer ps.metrics.mutex.RUnlock()
	
	return &PaymentMetrics{
		TotalPayments:      ps.metrics.TotalPayments,
		SuccessfulPayments: ps.metrics.SuccessfulPayments,
		FailedPayments:     ps.metrics.FailedPayments,
		ProcessingTime:     ps.metrics.ProcessingTime,
	}
}

func maskCardNumber(cardNumber string) string {
	if len(cardNumber) < 4 {
		return cardNumber
	}
	return "****" + cardNumber[len(cardNumber)-4:]
}