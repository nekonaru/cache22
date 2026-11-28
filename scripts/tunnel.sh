#!/bin/sh
# Expose a local Cache22 server through a Cloudflare Quick Tunnel.
# Requires the cloudflared binary: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/
# The public URL changes every time the tunnel restarts.
set -eu

URL="${CACHE22_LOCAL_URL:-http://localhost:8080}"

if ! command -v cloudflared >/dev/null 2>&1; then
  echo "cloudflared not found. Install it from the URL above and retry." >&2
  exit 1
fi

echo "Starting quick tunnel to $URL" >&2
echo "The public URL printed below changes on every restart." >&2
exec cloudflared tunnel --no-autoupdate --url "$URL"
