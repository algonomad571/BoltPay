package services

import (
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/sirupsen/logrus"
)

var (
	ErrInvalidCardNumber   = errors.New("invalid card number")
	ErrInvalidExpiryDate   = errors.New("invalid expiry date")
	ErrInvalidCVV          = errors.New("invalid CVV")
	ErrInvalidAmount       = errors.New("invalid amount")
	ErrInvalidCurrency     = errors.New("invalid currency")
	ErrCardExpired         = errors.New("card expired")
	ErrFraudDetected       = errors.New("potential fraud detected")
)

type ValidationService struct {
	supportedCurrencies map[string]bool
}

type CardValidationResult struct {
	Valid  bool
	Errors []error
}

type FraudCheckResult struct {
	Score    float64 // 0.0 to 1.0, higher is more risky
	Decision string  // "allow", "deny", "review"
	Reason   string
}

func NewValidationService() *ValidationService {
	return &ValidationService{
		supportedCurrencies: map[string]bool{
			"USD": true,
			"EUR": true,
			"GBP": true,
			"JPY": true,
			"CAD": true,
			"AUD": true,
		},
	}
}

func (vs *ValidationService) ValidatePaymentRequest(amount int64, currency, cardNumber, cvv string, expiryMonth, expiryYear int) error {
	// Validate amount
	if amount <= 0 {
		return ErrInvalidAmount
	}

	if amount > 1000000 { // $10,000 limit
		return ErrInvalidAmount
	}

	// Validate currency
	if !vs.supportedCurrencies[currency] {
		return ErrInvalidCurrency
	}

	// Validate card details
	result := vs.ValidateCard(cardNumber, cvv, expiryMonth, expiryYear)
	if !result.Valid && len(result.Errors) > 0 {
		return result.Errors[0] // Return first error
	}

	return nil
}

func (vs *ValidationService) ValidateCard(cardNumber, cvv string, expiryMonth, expiryYear int) CardValidationResult {
	var errors []error

	// Validate card number using Luhn algorithm
	if !vs.isValidCardNumber(cardNumber) {
		errors = append(errors, ErrInvalidCardNumber)
	}

	// Validate CVV
	if !vs.isValidCVV(cvv) {
		errors = append(errors, ErrInvalidCVV)
	}

	// Validate expiry date
	if !vs.isValidExpiryDate(expiryMonth, expiryYear) {
		errors = append(errors, ErrInvalidExpiryDate)
	}

	// Check if card is expired
	if vs.isCardExpired(expiryMonth, expiryYear) {
		errors = append(errors, ErrCardExpired)
	}

	return CardValidationResult{
		Valid:  len(errors) == 0,
		Errors: errors,
	}
}

func (vs *ValidationService) PerformFraudCheck(amount int64, cardNumber, merchantID string) FraudCheckResult {
	score := 0.0
	var reasons []string

	// Check for high-risk amount
	if amount > 500000 { // $5,000
		score += 0.3
		reasons = append(reasons, "high amount")
	}

	// Simulate velocity checks (in real system, this would query transaction history)
	if vs.simulateHighVelocity(cardNumber) {
		score += 0.4
		reasons = append(reasons, "high velocity")
	}

	// Simulate geo-location checks
	if vs.simulateGeoLocationRisk() {
		score += 0.2
		reasons = append(reasons, "geo risk")
	}

	// Determine decision
	var decision string
	if score >= 0.7 {
		decision = "deny"
	} else if score >= 0.4 {
		decision = "review"
	} else {
		decision = "allow"
	}

	var reason string
	if len(reasons) > 0 {
		reason = reasons[0] // Return primary reason
	}

	result := FraudCheckResult{
		Score:    score,
		Decision: decision,
		Reason:   reason,
	}

	logrus.Debugf("Fraud check result: score=%.2f, decision=%s, reason=%s", score, decision, reason)
	return result
}

// Luhn algorithm implementation
func (vs *ValidationService) isValidCardNumber(cardNumber string) bool {
	// Remove spaces and non-digits
	cleaned := regexp.MustCompile(`[^0-9]`).ReplaceAllString(cardNumber, "")
	
	if len(cleaned) < 13 || len(cleaned) > 19 {
		return false
	}

	sum := 0
	alternate := false

	// Process digits from right to left
	for i := len(cleaned) - 1; i >= 0; i-- {
		digit, err := strconv.Atoi(string(cleaned[i]))
		if err != nil {
			return false
		}

		if alternate {
			digit *= 2
			if digit > 9 {
				digit = digit%10 + digit/10
			}
		}

		sum += digit
		alternate = !alternate
	}

	return sum%10 == 0
}

func (vs *ValidationService) isValidCVV(cvv string) bool {
	if len(cvv) < 3 || len(cvv) > 4 {
		return false
	}

	// Check if all digits
	for _, c := range cvv {
		if c < '0' || c > '9' {
			return false
		}
	}

	return true
}

func (vs *ValidationService) isValidExpiryDate(month, year int) bool {
	if month < 1 || month > 12 {
		return false
	}

	if year < 2000 || year > 2100 {
		return false
	}

	return true
}

func (vs *ValidationService) isCardExpired(month, year int) bool {
	now := time.Now()
	currentYear := now.Year()
	currentMonth := int(now.Month())

	if year < currentYear {
		return true
	}

	if year == currentYear && month < currentMonth {
		return true
	}

	return false
}

// Simulation methods (in real system, these would be more sophisticated)
func (vs *ValidationService) simulateHighVelocity(cardNumber string) bool {
	// Simulate 10% chance of high velocity
	hash := 0
	for _, c := range cardNumber {
		hash += int(c)
	}
	return hash%10 == 0
}

func (vs *ValidationService) simulateGeoLocationRisk() bool {
	// Simulate 5% chance of geo risk
	now := time.Now()
	return now.Second()%20 == 0
}

// Get supported currencies
func (vs *ValidationService) GetSupportedCurrencies() []string {
	currencies := make([]string, 0, len(vs.supportedCurrencies))
	for currency := range vs.supportedCurrencies {
		currencies = append(currencies, currency)
	}
	return currencies
}