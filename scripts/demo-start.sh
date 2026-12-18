#!/bin/sh
# Container start for the hosted demo (see render.yaml).
#
# 1. Brings the schema up to date (safe on every start).
# 2. Only when DEMO_BOOTSTRAP=true and the database has no referrals yet:
#    loads hospitals and staff, the ICD-10 codes and the sample referrals, using a
#    temporary writable server on an internal port. An existing database is never reset.
# 3. Starts the API (read-only when DEMO_READ_ONLY=true).
set -eu

PORT="${PORT:-8080}"
SEED_PORT=9099

# The demo stand-in for the AI service lives inside this server.
if [ "${DEMO_SAMPLE_SCORES:-false}" = "true" ]; then
  export ML_ENABLED=true
fi

./migrate

if [ "${DEMO_BOOTSTRAP:-false}" = "true" ]; then
  referrals=$(psql "$DATABASE_URL" -Atc "SELECT count(*) FROM referrals" 2>/dev/null || echo 0)
  if [ "$referrals" = "0" ]; then
    echo "Empty database: loading the demo data..."
    PORT=$SEED_PORT SEED_DB=true DEMO_READ_ONLY=false LOGIN_RATE_LIMIT=100 \
      ML_SERVICE_BASE_URL="http://localhost:$SEED_PORT/demo-ml" ./main &
    seed_pid=$!
    # Never leave the writable seed server running if a step fails.
    trap 'kill "$seed_pid" 2>/dev/null || true' EXIT
    i=0
    until wget -q -O /dev/null "http://localhost:$SEED_PORT/health"; do
      i=$((i + 1))
      if [ "$i" -gt 60 ]; then echo "Seed server did not start"; kill "$seed_pid"; exit 1; fi
      sleep 1
    done
    # The seeder empties icd_codes, so the codes load after it.
    ./icd10_loader -csv docs/ICDCODE10.csv
    BASE_URL="http://localhost:$SEED_PORT" ./demoseed
    # Spread the sample referrals over the past two weeks so dates and charts look real.
    psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -f scripts/demo-timeline.sql
    # Remember the day the dates were set (see demo-refresh.sql).
    psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -f scripts/demo-refresh.sql || echo "Date anchor skipped."
    kill "$seed_pid"
    wait "$seed_pid" 2>/dev/null || true
    trap - EXIT
    echo "Demo data loaded."
  else
    echo "Database already has $referrals referrals; leaving the data as it is."
    # Move the sample dates forward so "today" and "tomorrow" stay true.
    psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -f scripts/demo-refresh.sql || echo "Date refresh skipped."
  fi
fi

if [ "${DEMO_SAMPLE_SCORES:-false}" = "true" ]; then
  export ML_SERVICE_BASE_URL="http://localhost:$PORT/demo-ml"
fi
exec ./main
