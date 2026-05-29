#!/bin/bash

# Color codes for premium aesthetics
ORANGE='\033[0;33m'
GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m' # No Color

echo -e "${ORANGE}========================================================================${NC}"
echo -e "${ORANGE}              SUST-OJ RATE LIMITER INTERACTIVE TESTER                   ${NC}"
echo -e "${ORANGE}========================================================================${NC}"
echo -e "Target Endpoint: ${NC}http://localhost:3437/v1/auth/signin"
echo -e "Allowed Rate   : ${NC}0.5 requests/second (1 request every 2 seconds)"
echo -e "Burst Capacity : ${NC}3 requests max"
echo -e "------------------------------------------------------------------------"
echo -e "Sending 5 rapid requests (burst test)..."
echo -e "------------------------------------------------------------------------"

for i in {1..5}
do
  # Fire request and capture raw response + status code
  RESPONSE=$(curl -s -w "\nHTTP_STATUS:%{http_code}" \
    -X POST http://localhost:3437/v1/auth/signin \
    -H "Content-Type: application/json" \
    -d '{"email": "tester@gmail.com", "password": "wrongpassword"}')

  # Extract components
  STATUS=$(echo "$RESPONSE" | tr -d '\r' | grep "HTTP_STATUS:" | cut -d':' -f2)
  BODY=$(echo "$RESPONSE" | grep -v "HTTP_STATUS:")

  if [ "$STATUS" = "429" ]; then
    echo -e "Request #$i: ${RED}BLOCKED${NC} (Status: ${RED}$STATUS${NC}) | Body: $BODY"
  else
    echo -e "Request #$i: ${GREEN}ALLOWED${NC} (Status: ${GREEN}$STATUS${NC}) | Body: $BODY"
  fi
  sleep 0.1
done

echo -e "------------------------------------------------------------------------"
echo -e "Waiting 3 seconds for the sliding window to slide..."
sleep 3
echo -e "------------------------------------------------------------------------"

RESPONSE=$(curl -s -w "\nHTTP_STATUS:%{http_code}" \
  -X POST http://localhost:3437/v1/auth/signin \
  -H "Content-Type: application/json" \
  -d '{"email": "tester@gmail.com", "password": "wrongpassword"}')

STATUS=$(echo "$RESPONSE" | tr -d '\r' | grep "HTTP_STATUS:" | cut -d':' -f2)
BODY=$(echo "$RESPONSE" | grep -v "HTTP_STATUS:")

if [ "$STATUS" = "429" ]; then
  echo -e "Request #6 (after sleep): ${RED}BLOCKED${NC} (Status: ${RED}$STATUS${NC}) | Body: $BODY"
else
  echo -e "Request #6 (after sleep): ${GREEN}ALLOWED${NC} (Status: ${GREEN}$STATUS${NC}) | Body: $BODY"
fi
echo -e "${ORANGE}========================================================================${NC}"
