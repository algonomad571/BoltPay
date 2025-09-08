package services

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"payment-gateway-simulator/internal/db"
	"payment-gateway-simulator/internal/events"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

var (
	ErrPaymentNotFound    = errors.New("payment not found")
	ErrPaymentNotSucceeded = errors.New("payment not succeeded")
	ErrRefundAmountExceeds = errors.New("refund amount exceeds payment amount")
	ErrDuplicateRefund    = errors.New("duplicate refund")
)

type RefundService struct {
	db       *db.BoltDB
	eventBus *events.EventBus
	workers  int
	queue    chan *RefundTask
	wg       sync.WaitGroup
	running  bool
	metrics  *RefundMetrics
}

type RefundTask struct {
	Refund   *db.Refund
	Response chan RefundResult
}

type RefundResult struct {
	Refund *db.Refund
	Error  error
}

type RefundMetrics struct {
	mutex            sync.RWMutex
	TotalRefunds     int64
	SuccessfulRefunds int64
	FailedRefunds    int64
	ProcessingTime   time.Duration
}

func NewRefundService(database *db.BoltDB, eventBus *events.EventBus, workers int) *RefundService {
	service := &RefundService{
		db:       database,
		eventBus: eventBus,
		workers:  workers,
		queue:    make(chan *RefundTask, workers*10),
		metrics:  &RefundMetrics{},
	}

	service.startWorkers()
	return service
}

func (rs *RefundService) startWorkers() {
	rs.running = true
	logrus.Infof("Starting %d refund workers", rs.workers)

	for i := 0; i < rs.workers; i++ {
		rs.wg.Add(1)
		go rs.worker(i)
	}
}

func (rs *RefundService) Stop() {
	if !rs.running {
		return
	}

	logrus.Info("Stopping refund service...")
	rs.running = false
	close(rs.queue)
	rs.wg.Wait()
	logrus.Info("Refund service stopped")
}

func (rs *RefundService) worker(id int) {
	defer rs.wg.Done()
	
	logrus.Debugf("Refund worker %d started", id)
	
	for task := range rs.queue {
		result := rs.processRefund(task.Refund)
		task.Response <- result
	}
	
	logrus.Debugf("Refund worker %d stopped", id)
}

func (rs *RefundService) CreateRefund(paymentID string, amount int64, reason, idempotencyKey string) (*db.Refund, error) {
	// Check for duplicate refund using idempotency key
	if idempotencyKey != "" {
		existingRefund, err := rs.db.GetRefundByIdempotencyKey(idempotencyKey)
		if err == nil {
			logrus.Infof("Duplicate refund detected for idempotency key: %s", idempotencyKey)
			return existingRefund, nil
		} else if err != db.ErrNotFound {
			return nil, err
		}
	}

	// Validate payment exists and is successful
	payment, err := rs.db.GetPayment(paymentID)
	if err != nil {
		if err == db.ErrNotFound {
			return nil, ErrPaymentNotFound
		}
		return nil, err
	}

	if payment.Status != "succeeded" {
		return nil, ErrPaymentNotSucceeded
	}

	if amount > payment.Amount {
		return nil, ErrRefundAmountExceeds
	}

	refund := &db.Refund{
		ID:             uuid.New().String(),
		PaymentID:      paymentID,
		Amount:         amount,
		Status:         "pending",
		IdempotencyKey: idempotencyKey,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Reason:         reason,
	}

	// Save to database
	if err := rs.db.SaveRefund(refund); err != nil {
		return nil, err
	}

	// Publish refund initiated event
	rs.eventBus.Publish(events.RefundInitiated, map[string]interface{}{
		"refund_id":  refund.ID,
		"payment_id": refund.PaymentID,
		"amount":     refund.Amount,
		"reason":     refund.Reason,
	})

	logrus.Infof("Refund created: %s, Payment: %s, Amount: %d", refund.ID, paymentID, amount)
	return refund, nil
}

func (rs *RefundService) ProcessRefundAsync(refundID string) error {
	refund, err := rs.db.GetRefund(refundID)
	if err != nil {
		return err
	}

	if refund.Status != "pending" {
		return fmt.Errorf("refund %s is not in pending status", refundID)
	}

	task := &RefundTask{
		Refund:   refund,
		Response: make(chan RefundResult, 1),
	}

	select {
	case rs.queue <- task:
		go func() {
			result := <-task.Response
			if result.Error != nil {
				logrus.Errorf("Refund processing failed: %v", result.Error)
			}
		}()
		return nil
	default:
		return errors.New("refund queue full")
	}
}

func (rs *RefundService) processRefund(refund *db.Refund) RefundResult {
	start := time.Now()
	
	rs.metrics.mutex.Lock()
	rs.metrics.TotalRefunds++
	rs.metrics.mutex.Unlock()

	// Simulate refund processing
	success, err := rs.simulateRefundProcessing(refund)
	
	now := time.Now()
	refund.UpdatedAt = now
	refund.ProcessedAt = &now

	if err != nil {
		refund.Status = "failed"
		refund.FailureReason = err.Error()
		
		rs.metrics.mutex.Lock()
		rs.metrics.FailedRefunds++
		rs.metrics.ProcessingTime += time.Since(start)
		rs.metrics.mutex.Unlock()

		rs.eventBus.Publish(events.RefundFailed, map[string]interface{}{
			"refund_id":  refund.ID,
			"payment_id": refund.PaymentID,
			"reason":     err.Error(),
			"amount":     refund.Amount,
		})
	} else if success {
		refund.Status = "succeeded"
		
		rs.metrics.mutex.Lock()
		rs.metrics.SuccessfulRefunds++
		rs.metrics.ProcessingTime += time.Since(start)
		rs.metrics.mutex.Unlock()

		rs.eventBus.Publish(events.RefundSucceeded, map[string]interface{}{
			"refund_id":  refund.ID,
			"payment_id": refund.PaymentID,
			"amount":     refund.Amount,
			"reason":     refund.Reason,
		})
	}

	// Update refund in database
	if err := rs.db.SaveRefund(refund); err != nil {
		return RefundResult{Refund: refund, Error: err}
	}

	logrus.Infof("Refund processed: %s, Status: %s", refund.ID, refund.Status)
	return RefundResult{Refund: refund, Error: nil}
}

func (rs *RefundService) simulateRefundProcessing(refund *db.Refund) (bool, error) {
	// Simulate processing time
	processingTime := time.Duration(30+rand.Intn(100)) * time.Millisecond
	time.Sleep(processingTime)

	// Simulate random failures (5% failure rate)
	if n, _ := rand.Int(rand.Reader, big.NewInt(100)); n.Int64() < 5 {
		return false, errors.New("refund processing failed")
	}

	return true, nil
}

func (rs *RefundService) GetRefund(id string) (*db.Refund, error) {
	return rs.db.GetRefund(id)
}

func (rs *RefundService) GetMetrics() *RefundMetrics {
	rs.metrics.mutex.RLock()
	defer rs.metrics.mutex.RUnlock()
	
	return &RefundMetrics{
		TotalRefunds:      rs.metrics.TotalRefunds,
		SuccessfulRefunds: rs.metrics.SuccessfulRefunds,
		FailedRefunds:     rs.metrics.FailedRefunds,
		ProcessingTime:    rs.metrics.ProcessingTime,
	}
}