package events

import (
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

const (
	PaymentInitiated = "payment.initiated"
	PaymentSucceeded = "payment.succeeded"
	PaymentFailed    = "payment.failed"
	RefundInitiated  = "refund.initiated"
	RefundSucceeded  = "refund.succeeded"
	RefundFailed     = "refund.failed"
)

type Event struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Data      map[string]interface{} `json:"data"`
	Timestamp time.Time              `json:"timestamp"`
}

type EventHandler func(event Event)

type EventBus struct {
	handlers map[string][]EventHandler
	mutex    sync.RWMutex
	queue    chan Event
	workers  int
	running  bool
	wg       sync.WaitGroup
}

func NewEventBus() *EventBus {
	return &EventBus{
		handlers: make(map[string][]EventHandler),
		queue:    make(chan Event, 10000), // Buffer for high throughput
		workers:  10,                      // Number of worker goroutines
		running:  false,
	}
}

func (eb *EventBus) Subscribe(eventType string, handler EventHandler) {
	eb.mutex.Lock()
	defer eb.mutex.Unlock()
	
	eb.handlers[eventType] = append(eb.handlers[eventType], handler)
	logrus.Debugf("Subscribed handler for event type: %s", eventType)
}

func (eb *EventBus) Publish(eventType string, data map[string]interface{}) {
	event := Event{
		ID:        uuid.New().String(),
		Type:      eventType,
		Data:      data,
		Timestamp: time.Now(),
	}

	select {
	case eb.queue <- event:
		logrus.Debugf("Published event: %s", eventType)
	default:
		logrus.Warnf("Event queue full, dropping event: %s", eventType)
	}
}

func (eb *EventBus) Start() {
	if eb.running {
		return
	}

	eb.running = true
	logrus.Infof("Starting event bus with %d workers", eb.workers)

	// Start worker goroutines
	for i := 0; i < eb.workers; i++ {
		eb.wg.Add(1)
		go eb.worker(i)
	}
}

func (eb *EventBus) Stop() {
	if !eb.running {
		return
	}

	logrus.Info("Stopping event bus...")
	eb.running = false
	close(eb.queue)
	eb.wg.Wait()
	logrus.Info("Event bus stopped")
}

func (eb *EventBus) worker(id int) {
	defer eb.wg.Done()
	
	logrus.Debugf("Event worker %d started", id)
	
	for event := range eb.queue {
		eb.processEvent(event)
	}
	
	logrus.Debugf("Event worker %d stopped", id)
}

func (eb *EventBus) processEvent(event Event) {
	eb.mutex.RLock()
	handlers, exists := eb.handlers[event.Type]
	eb.mutex.RUnlock()

	if !exists {
		logrus.Debugf("No handlers for event type: %s", event.Type)
		return
	}

	for _, handler := range handlers {
		func() {
			defer func() {
				if r := recover(); r != nil {
					logrus.Errorf("Event handler panicked: %v", r)
				}
			}()
			
			handler(event)
		}()
	}
}

// Utility function to create event data
func CreateEventData(data map[string]interface{}) map[string]interface{} {
	if data == nil {
		return make(map[string]interface{})
	}
	return data
}