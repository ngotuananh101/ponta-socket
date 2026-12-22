#!/bin/sh
# Idempotent first-boot setup: migrations run on every start (no-op when
# up to date) and the seeder only creates the admin/demo app when missing,
# so restarts never reset passwords or duplicate data.
set -e
./server migrate --force
./server db:seed --force
exec ./server
