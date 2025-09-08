#!/bin/bash

BASE_URL="http://localhost:8080"

echo "=== Testing Payment Gateway Simulator ==="

# Test health endpoint
echo "1. Testing health endpoint..."
curl -s "$BASE_URL/health" | jq '.'

# Test supported currencies
echo -e "\n2. Testing supported currencies..."
curl -s "$BASE_URL/api/v1/currencies" | jq '.'

# Create a payment
echo -e "\n3. Creating a payment..."
PAYMENT_RESPONSE=$(curl -s -X POST "$BASE_URL/api/v1/payments" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: test-$(date +%s)" \
  -d '{
    "amount": 10000,
    "currency": "USD",
    "card_number": "4000000000000002",
    "expiry_month": 12,
    "expiry_year": 2025,
    "cvv": "123",
    "merchant_id": "test_merchant"
  }')

echo "$PAYMENT_RESPONSE" | jq '.'
PAYMENT_ID=$(echo "$PAYMENT_RESPONSE" | jq -r '.id')

# Wait for processing
echo -e "\n4. Waiting for payment processing..."
sleep 2

# Get payment status
echo -e "\n5. Checking payment status..."
curl -s "$BASE_URL/api/v1/payments/$PAYMENT_ID" | jq '.'

# Create a refund
echo -e "\n6. Creating a refund..."
REFUND_RESPONSE=$(curl -s -X POST "$BASE_URL/api/v1/refunds" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: refund-$(date +%s)" \
  -d "{
    \"payment_id\": \"$PAYMENT_ID\",
    \"amount\": 5000,
    \"reason\": \"customer_request\"
  }")

echo "$REFUND_RESPONSE" | jq '.'
REFUND_ID=$(echo "$REFUND_RESPONSE" | jq -r '.id')

# Wait for processing
echo -e "\n7. Waiting for refund processing..."
sleep 2

# Get refund status
echo -e "\n8. Checking refund status..."
curl -s "$BASE_URL/api/v1/refunds/$REFUND_ID" | jq '.'

# Get metrics
echo -e "\n9. Checking system metrics..."
curl -s "$BASE_URL/metrics" | jq '.'

echo -e "\n=== Test completed ==="