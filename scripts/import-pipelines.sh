#!/usr/bin/env bash

set -euo pipefail

# Configuration
PIPELINE_DIR="/home/matt/ai/bin/induction/pipelines"
DB_HOST="192.168.0.70"
DB_PORT="5432"
DB_NAME="appdb"
DB_USER="induction_writer"

export PGCONNECT_TIMEOUT=5

# Counters
TOTAL=0
SUCCESS=0
FAILED=0

# PostgreSQL client arguments
PSQL_ARGS=(
    -X
    -h "$DB_HOST"
    -p "$DB_PORT"
    -U "$DB_USER"
    -d "$DB_NAME"
    -v ON_ERROR_STOP=1
    -q
    -w
)

# Validate dependencies
for cmd in psql python3; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "ERROR: Required command not found: $cmd"
        exit 1
    fi
done

# Validate pipeline directory
if [[ ! -d "$PIPELINE_DIR" ]]; then
    echo "ERROR: Directory not found: $PIPELINE_DIR"
    exit 1
fi

# Validate database connection
if ! psql "${PSQL_ARGS[@]}" -c "SELECT 1;" >/dev/null; then
    echo "ERROR: Unable to connect to PostgreSQL."
    exit 1
fi

echo "Importing Induction pipelines"
echo "Source: $PIPELINE_DIR"
echo "Target: $DB_HOST/$DB_NAME/induction.pipeline_configs"
echo "--------------------------------------------------"

shopt -s nullglob

for FILE in "$PIPELINE_DIR"/*.yaml "$PIPELINE_DIR"/*.yml; do
    [[ -f "$FILE" ]] || continue

    FILENAME=$(basename "$FILE")
    NAME="${FILENAME%.*}"

    TOTAL=$((TOTAL + 1))

    if python3 -c '
import csv
import sys

with open(sys.argv[1], "r", encoding="utf-8", newline="") as f:
    content = f.read()

csv.writer(sys.stdout).writerow([sys.argv[2], content])
' "$FILE" "$NAME" | psql "${PSQL_ARGS[@]}" \
        -c "CREATE TEMP TABLE pipeline_import (
                name TEXT,
                content TEXT
            );" \
        -c "\copy pipeline_import FROM STDIN WITH (FORMAT csv)" \
        -c "INSERT INTO induction.pipeline_configs (name, content)
            SELECT name, content
            FROM pipeline_import
            ON CONFLICT (name)
            DO UPDATE SET content = EXCLUDED.content
            WHERE induction.pipeline_configs.content
                  IS DISTINCT FROM EXCLUDED.content;" \
        >/dev/null; then

        printf '[OK]     %s\n' "$NAME"
        SUCCESS=$((SUCCESS + 1))
    else
        printf '[FAILED] %s\n' "$NAME"
        FAILED=$((FAILED + 1))
    fi
done

echo "--------------------------------------------------"
echo "Total files:          $TOTAL"
echo "Successful/unchanged: $SUCCESS"
echo "Failed:               $FAILED"
echo "--------------------------------------------------"

if [[ "$FAILED" -gt 0 ]]; then
    exit 1
fi