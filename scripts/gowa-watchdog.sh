#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p data
exec 9>data/gowa-watchdog.lock
if ! flock -n 9; then
  echo "watchdog already running" >&2
  exit 0
fi
while true; do
  if [[ -f data/gowa.stop ]]; then
    sleep 10
    continue
  fi
  if ! pgrep -x gowa >/dev/null; then
    echo "[$(date -Is)] gowa not running, starting" >> gowa-watchdog.log
    nohup ./gowa >> gowa.log 2>&1 &
    echo $! > gowa.pid
  fi
  sleep 10
done
