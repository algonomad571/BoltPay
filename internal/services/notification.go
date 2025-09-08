package services

import (
	"sync"
	"time"

	"payment-gateway-simulator/internal/events"

	"github.com/sirupsen/logrus"
)

type NotificationService struct {
	eventBus   *events.EventBus
	running    bool
	wg         sync.WaitGroup
	metrics    *NotificationMetrics
}

type NotificationMetrics struct {
	mutex              sync.RWMutex
	EventsProcessed    int64
	PaymentEvents      int64
	RefundEvents       int64
	ProcessingTime     time.Duration
}

func NewNotificationService(eventBus *events.EventBus) *NotificationService {
	return &NotificationService{
		eventBus: eventBus,
		metrics:  &NotificationMetrics{},
	}
}

func (ns *NotificationService) Start() {
	ns.running = true
	
	// Subscribe to all event types
	ns.eventBus.Subscribe(events.PaymentInitiated, ns.handlePaymentEvent)
	ns.eventBus.Subscribe(events.PaymentSucceeded, ns.handlePaymentEvent)
	ns.eventBus.Subscribe(events.PaymentFailed, ns.handlePaymentEvent)
	ns.eventBus.Subscribe(events.RefundInitiated, ns.handleRefundEvent)
	ns.eventBus.Subscribe(events.RefundSucceeded, ns.handleRefundEvent)
	ns.eventBus.Subscribe(events.RefundFailed, ns.handleRefundEvent)
	
	// Start the event bus
	ns.eventBus.Start()
	
	logrus.Info("Notification service started")
}

func (ns *NotificationService) Stop() {
	if !ns.running {
		return
	}
	
	ns.running = false
	ns.eventBus.Stop()
	ns.wg.Wait()
	
	logrus.Info("Notification service stopped")
}

func (ns *NotificationService) handlePaymentEvent(event events.Event) {
	start := time.Now()
	
	ns.metrics.mutex.Lock()
	ns.metrics.EventsProcessed++
	ns.metrics.PaymentEvents++
	ns.metrics.mutex.Unlock()
	
	// Log the event
	logrus.WithFields(logrus.Fields{
		"event_id":   event.ID,
		"event_type": event.Type,
		"timestamp":  event.Timestamp,
		"data":       event.Data,
	}).Info("Payment event processed")
	
	// Simulate notification sending (webhook, email, SMS, etc.)
	ns.simulateNotificationSending(event)
	
	ns.metrics.mutex.Lock()
	ns.metrics.ProcessingTime += time.Since(start)
	ns.metrics.mutex.Unlock()
}

func (ns *NotificationService) handleRefundEvent(event events.Event) {
	start := time.Now()
	
	ns.metrics.mutex.Lock()
	ns.metrics.EventsProcessed++
	ns.metrics.RefundEvents++
	ns.metrics.mutex.Unlock()
	
	// Log the event
	logrus.WithFields(logrus.Fields{
		"event_id":   event.ID,
		"event_type": event.Type,
		"timestamp":  event.Timestamp,
		"data":       event.Data,
	}).Info("Refund event processed")
	
	// Simulate notification sending
	ns.simulateNotificationSending(event)
	
	ns.metrics.mutex.Lock()
	ns.metrics.ProcessingTime += time.Since(start)
	ns.metrics.mutex.Unlock()
}

func (ns *NotificationService) simulateNotificationSending(event events.Event) {
	// Simulate different notification types based on event
	switch event.Type {
	case events.PaymentSucceeded:
		ns.simulateWebhook(event, "payment.success")
		ns.simulateEmail(event, "payment_confirmation")
		
	case events.PaymentFailed:
		ns.simulateWebhook(event, "payment.failed")
		ns.simulateEmail(event, "payment_failed")
		
	case events.RefundSucceeded:
		ns.simulateWebhook(event, "refund.success")
		ns.simulateEmail(event, "refund_confirmation")
		
	case events.RefundFailed:
		ns.simulateWebhook(event, "refund.failed")
		
	default:
		ns.simulateWebhook(event, "general.event")
	}
}

func (ns *NotificationService) simulateWebhook(event events.Event, webhookType string) {
	// Simulate webhook sending with delay
	time.Sleep(10 * time.Millisecond)
	
	logrus.WithFields(logrus.Fields{
		"event_id":     event.ID,
		"webhook_type": webhookType,
		"endpoint":     "https://merchant.example.com/webhooks",
	}).Debug("Webhook sent")
}

func (ns *NotificationService) simulateEmail(event events.Event, template string) {
	// Simulate email sending with delay
	time.Sleep(20 * time.Millisecond)
	
	logrus.WithFields(logrus.Fields{
		"event_id": event.ID,
		"template": template,
		"to":       "customer@example.com",
	}).Debug("Email sent")
}

func (ns *NotificationService) simulateSMS(event events.Event, message string) {
	// Simulate SMS sending with delay
	time.Sleep(15 * time.Millisecond)
	
	logrus.WithFields(logrus.Fields{
		"event_id": event.ID,
		"message":  message,
		"to":       "+1234567890",
	}).Debug("SMS sent")
}

func (ns *NotificationService) GetMetrics() *NotificationMetrics {
	ns.metrics.mutex.RLock()
	defer ns.metrics.mutex.RUnlock()
	
	return &NotificationMetrics{
		EventsProcessed: ns.metrics.EventsProcessed,
		PaymentEvents:   ns.metrics.PaymentEvents,
		RefundEvents:    ns.metrics.RefundEvents,
		ProcessingTime:  ns.metrics.ProcessingTime,
	}
}