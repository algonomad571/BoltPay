package db

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/boltdb/bolt"
	"github.com/sirupsen/logrus"
)

var (
	PaymentsBucket = []byte("payments")
	RefundsBucket  = []byte("refunds")
	EventsBucket   = []byte("events")
)

var (
	ErrNotFound      = errors.New("record not found")
	ErrInvalidData   = errors.New("invalid data format")
	ErrBucketMissing = errors.New("bucket not found")
)

type BoltDB struct {
	db *bolt.DB
}

type Payment struct {
	ID              string    `json:"id"`
	Amount          int64     `json:"amount"`          // Amount in cents
	Currency        string    `json:"currency"`
	CardNumber      string    `json:"card_number"`
	ExpiryMonth     int       `json:"expiry_month"`
	ExpiryYear      int       `json:"expiry_year"`
	CVV             string    `json:"cvv"`
	Status          string    `json:"status"`
	IdempotencyKey  string    `json:"idempotency_key"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	ProcessedAt     *time.Time `json:"processed_at,omitempty"`
	FailureReason   string    `json:"failure_reason,omitempty"`
	MerchantID      string    `json:"merchant_id"`
}

type Refund struct {
	ID             string    `json:"id"`
	PaymentID      string    `json:"payment_id"`
	Amount         int64     `json:"amount"`
	Status         string    `json:"status"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	ProcessedAt    *time.Time `json:"processed_at,omitempty"`
	FailureReason  string    `json:"failure_reason,omitempty"`
	Reason         string    `json:"reason"`
}

type Event struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Data      map[string]interface{} `json:"data"`
	CreatedAt time.Time             `json:"created_at"`
	ProcessedAt *time.Time          `json:"processed_at,omitempty"`
}

func NewBoltDB(dbPath string) (*BoltDB, error) {
	db, err := bolt.Open(dbPath, 0600, &bolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, err
	}

	boltDB := &BoltDB{db: db}

	// Create buckets
	if err := boltDB.createBuckets(); err != nil {
		db.Close()
		return nil, err
	}

	return boltDB, nil
}

func (b *BoltDB) createBuckets() error {
	return b.db.Update(func(tx *bolt.Tx) error {
		buckets := [][]byte{PaymentsBucket, RefundsBucket, EventsBucket}
		for _, bucket := range buckets {
			if _, err := tx.CreateBucketIfNotExists(bucket); err != nil {
				return err
			}
		}
		return nil
	})
}

func (b *BoltDB) Close() error {
	return b.db.Close()
}

// Payment operations
func (b *BoltDB) SavePayment(payment *Payment) error {
	return b.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(PaymentsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		data, err := json.Marshal(payment)
		if err != nil {
			return err
		}

		return bucket.Put([]byte(payment.ID), data)
	})
}

func (b *BoltDB) GetPayment(id string) (*Payment, error) {
	var payment Payment
	err := b.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(PaymentsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		data := bucket.Get([]byte(id))
		if data == nil {
			return ErrNotFound
		}

		return json.Unmarshal(data, &payment)
	})

	if err != nil {
		return nil, err
	}
	return &payment, nil
}

func (b *BoltDB) GetPaymentByIdempotencyKey(key string) (*Payment, error) {
	var payment *Payment
	
	err := b.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(PaymentsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		cursor := bucket.Cursor()
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			var p Payment
			if err := json.Unmarshal(v, &p); err != nil {
				continue
			}
			if p.IdempotencyKey == key {
				payment = &p
				return nil
			}
		}
		return ErrNotFound
	})

	return payment, err
}

// Refund operations
func (b *BoltDB) SaveRefund(refund *Refund) error {
	return b.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(RefundsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		data, err := json.Marshal(refund)
		if err != nil {
			return err
		}

		return bucket.Put([]byte(refund.ID), data)
	})
}

func (b *BoltDB) GetRefund(id string) (*Refund, error) {
	var refund Refund
	err := b.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(RefundsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		data := bucket.Get([]byte(id))
		if data == nil {
			return ErrNotFound
		}

		return json.Unmarshal(data, &refund)
	})

	if err != nil {
		return nil, err
	}
	return &refund, nil
}

func (b *BoltDB) GetRefundByIdempotencyKey(key string) (*Refund, error) {
	var refund *Refund
	
	err := b.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(RefundsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		cursor := bucket.Cursor()
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			var r Refund
			if err := json.Unmarshal(v, &r); err != nil {
				continue
			}
			if r.IdempotencyKey == key {
				refund = &r
				return nil
			}
		}
		return ErrNotFound
	})

	return refund, err
}

// Event operations
func (b *BoltDB) SaveEvent(event *Event) error {
	return b.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(EventsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		data, err := json.Marshal(event)
		if err != nil {
			return err
		}

		return bucket.Put([]byte(event.ID), data)
	})
}

func (b *BoltDB) GetEvent(id string) (*Event, error) {
	var event Event
	err := b.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(EventsBucket)
		if bucket == nil {
			return ErrBucketMissing
		}

		data := bucket.Get([]byte(id))
		if data == nil {
			return ErrNotFound
		}

		return json.Unmarshal(data, &event)
	})

	if err != nil {
		return nil, err
	}
	return &event, nil
}

// Batch operations for better performance
func (b *BoltDB) BatchUpdate(fn func(tx *bolt.Tx) error) error {
	return b.db.Update(fn)
}

func (b *BoltDB) GetPaymentStats() (map[string]int, error) {
	stats := map[string]int{
		"total":     0,
		"succeeded": 0,
		"failed":    0,
		"pending":   0,
	}

	err := b.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(PaymentsBucket)
		if bucket == nil {
			return nil
		}

		cursor := bucket.Cursor()
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			var payment Payment
			if err := json.Unmarshal(v, &payment); err != nil {
				logrus.Warnf("Failed to unmarshal payment: %v", err)
				continue
			}
			
			stats["total"]++
			stats[payment.Status]++
		}
		return nil
	})

	return stats, err
}