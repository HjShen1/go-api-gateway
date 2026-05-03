#!/bin/bash

GATEWAY="http://localhost:8080"
DURATION="30s"
THREADS=4
CONNECTIONS=100

echo "========================================"
echo " API Gateway Benchmark"
echo " Target: $GATEWAY"
echo " Duration: $DURATION | Threads: $THREADS | Connections: $CONNECTIONS"
echo "========================================"

if ! curl -s -o /dev/null "$GATEWAY"; then
  echo "Error: Gateway is not responding. Please start the system first:"
  echo "  docker compose up --build"
  exit 1
fi

echo ""
echo "Starting benchmark..."
echo ""

wrk -t$THREADS -c$CONNECTIONS -d$DURATION \
  --latency \
  "$GATEWAY/"

echo ""
echo "========================================"
echo " Benchmark completed"
echo " Grafana dashboard: http://localhost:3000"
echo " Default login: admin / admin"
echo "========================================"
