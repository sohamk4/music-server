#!/bin/sh
set -e

echo "Initializing database..."
./seed

echo "Starting music server..."
exec ./server