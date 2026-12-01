#!/bin/sh
# Cria os buckets usados pelo StreamHub no MiniStack (espera ele subir).
set -e
for i in $(seq 1 30); do
  aws --endpoint-url http://ministack:4566 s3 ls >/dev/null 2>&1 && break
  echo "waiting for ministack ($i)..."; sleep 2
done
for b in staging videos; do
  aws --endpoint-url http://ministack:4566 s3 mb "s3://$b" 2>/dev/null || echo "bucket $b already exists"
done
echo "buckets ready"
