#!/bin/sh
set -e

DATA_DB="${DB_PATH:-/data/music.db}"

if [ ! -s "$DATA_DB" ]; then
  echo "No database at $DATA_DB — running seed..."
  ./seed
else
  echo "Database already exists at $DATA_DB — skipping seed."
fi

echo "Starting music server..."
exec ./server