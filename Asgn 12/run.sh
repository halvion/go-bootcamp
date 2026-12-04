#!/usr/bin/env bash
set -e
cd "$(dirname "$0")"
mkdir -p bin data/logs

services="user-service post-service notification-service gateway"
for s in $services; do
  go build -o bin/$s ./$s
done

trap 'kill $(jobs -p) 2>/dev/null' EXIT
for s in $services; do
  ./bin/$s >> data/logs/$s.log 2>&1 &
done

echo "running: gateway http://localhost:8080 (logs in data/logs, ctrl+c to stop)"
wait
