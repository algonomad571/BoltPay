package services

import (
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

type Simulator struct {
	paymentService *PaymentService
	refundService  *RefundService
}

type SimulationResult struct {
	TotalRequests     int
	SuccessfulPayments int
	FailedPayments     int
	TotalRefunds       int
	SuccessfulRefunds  int
	FailedRefunds      int
	Duration           time.Duration
	RequestsPerSecond  float64
}

func NewSimulator(paymentService *PaymentService, refundService *RefundService) *Simulator {
	return &Simulator{
		paymentService: paymentService,
		refundService:  refundService,
	}
}

func (s *Simulator) Run(totalRequests, concurrentClients int) {
	logrus.Infof("Starting simulation: %d requests with %d concurrent clients", totalRequests, concurrentClients)
	
	start := time.Now()
	
	// Channel to distribute work
	work := make(chan int, totalRequests)
	results := make(chan bool, totalRequests)
	
	// Fill work channel
	for i := 0; i < totalRequests; i++ {
		work <- i
	}
	close(work)
	
	// Start workers
	var wg sync.WaitGroup
	for i := 0; i < concurrentClients; i++ {
		wg.Add(1)
		go s.worker(i, work, results, &wg)
	}
	
	// Wait for all workers to finish
	wg.Wait()
	close(results)
	
	// Collect results
	successCount := 0
	for success := range results {
		if success {
			successCount++
		}
	}
	
	duration := time.Since(start)
	rps := float64(totalRequests) / duration.Seconds()
	
	// Get final metrics
	paymentMetrics := s.paymentService.GetMetrics()
	refundMetrics := s.refundService.GetMetrics()
	
	// Print results
	fmt.Printf("\n=== SIMULATION RESULTS ===\n")
	fmt.Printf("Total Requests: %d\n", totalRequests)
	fmt.Printf("Duration: %v\n", duration)
	fmt.Printf("Requests/Second: %.2f\n", rps)
	fmt.Printf("\nPAYMENT METRICS:\n")
	fmt.Printf("  Total: %d\n", paymentMetrics.TotalPayments)
	fmt.Printf("  Successful: %d\n", paymentMetrics.SuccessfulPayments)
	fmt.Printf("  Failed: %d\n", paymentMetrics.FailedPayments)
	fmt.Printf("  Avg Processing Time: %v\n", time.Duration(int64(paymentMetrics.ProcessingTime)/paymentMetrics.TotalPayments))
	fmt.Printf("\nREFUND METRICS:\n")
	fmt.Printf("  Total: %d\n", refundMetrics.TotalRefunds)
	fmt.Printf("  Successful: %d\n", refundMetrics.SuccessfulRefunds)
	fmt.Printf("  Failed: %d\n", refundMetrics.FailedRefunds)
	if refundMetrics.TotalRefunds > 0 {
		fmt.Printf("  Avg Processing Time: %v\n", time.Duration(int64(refundMetrics.ProcessingTime)/refundMetrics.TotalRefunds))
	}
	fmt.Printf("========================\n")
}

func (s *Simulator) worker(id int, work <-chan int, results chan<- bool, wg *sync.WaitGroup) {
	defer wg.Done()
	
	for requestID := range work {
		success := s.simulatePaymentFlow(id, requestID)
		results <- success
	}
}

func (s *Simulator) simulatePaymentFlow(workerID, requestID int) bool {
	// Generate random payment data
	amount := int64(1000 + rand.Intn(49000)) // $10 to $500
	currency := "USD"
	cardNumber := s.generateRandomCardNumber()
	cvv := fmt.Sprintf("%03d", rand.Intn(1000))
	expiryMonth := 1 + rand.Intn(12)
	expiryYear := 2025 + rand.Intn(5)
	merchantID := fmt.Sprintf("merchant_%d", rand.Intn(100))
	idempotencyKey := fmt.Sprintf("sim_%d_%d_%d", workerID, requestID, time.Now().UnixNano())
	
	// Create payment
	payment, err := s.paymentService.CreatePayment(
		amount, currency, cardNumber, cvv, 
		expiryMonth, expiryYear, merchantID, idempotencyKey,
	)
	if err != nil {
		logrus.Debugf("Worker %d: Failed to create payment: %v", workerID, err)
		return false
	}
	
	// Process payment asynchronously
	if err := s.paymentService.ProcessPaymentAsync(payment.ID); err != nil {
		logrus.Debugf("Worker %d: Failed to process payment: %v", workerID, err)
		return false
	}
	
	// Wait a bit for processing
	time.Sleep(50 * time.Millisecond)
	
	// Check payment status
	updatedPayment, err := s.paymentService.GetPayment(payment.ID)
	if err != nil {
		return false
	}
	
	// If payment succeeded, randomly create a refund (20% chance)
	if updatedPayment.Status == "succeeded" && rand.Intn(100) < 20 {
		refundAmount := amount / 2 // Partial refund
		refundIdempotencyKey := fmt.Sprintf("refund_sim_%d_%d_%d", workerID, requestID, time.Now().UnixNano())
		
		refund, err := s.refundService.CreateRefund(
			payment.ID, refundAmount, "customer_request", refundIdempotencyKey,
		)
		if err == nil {
			s.refundService.ProcessRefundAsync(refund.ID)
		}
	}
	
	return updatedPayment.Status == "succeeded"
}

func (s *Simulator) generateRandomCardNumber() string {
	// Generate a valid test card number (starts with 4000 for Visa test)
	prefix := "4000"
	suffix := ""
	for i := 0; i < 12; i++ {
		suffix += fmt.Sprintf("%d", rand.Intn(10))
	}
	return prefix + suffix
}