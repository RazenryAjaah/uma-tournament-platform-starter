#!/usr/bin/env bash
set -euo pipefail

# Safe PostgreSQL custom-format backup helper for Docker Compose / Dokploy.
# Usage:
#   ./scripts/backup-postgres.sh [compose-file] [output-dir]
# Example:
#   ./scripts/backup-postgres.sh compose.dokploy.yml ./backups

COMPOSE_FILE="${1:-compose.dokploy.yml}"
OUT_DIR="${2:-./backups}"
DB_USER="${POSTGRES_USER:-uma_app}"
DB_NAME="${POSTGRES_DB:-uma_tournament}"

mkdir -p "$OUT_DIR"
STAMP="$(date -u +%Y%m%d_%H%M%S)"
OUT_FILE="${OUT_DIR}/backup_owi_${STAMP}.dump"

echo "Creating PostgreSQL backup -> $OUT_FILE"
docker compose -f "$COMPOSE_FILE" exec -T postgres \
  pg_dump -U "$DB_USER" -d "$DB_NAME" --format=custom --no-owner --no-privileges \
  > "$OUT_FILE"

if [[ ! -s "$OUT_FILE" ]]; then
  rm -f "$OUT_FILE"
  echo "Backup failed: output file is empty" >&2
  exit 1
fi

echo "Backup completed successfully ($(du -h "$OUT_FILE" | cut -f1)): $OUT_FILE"
