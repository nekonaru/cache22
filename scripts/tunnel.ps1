# Expose a local Cache22 server through a Cloudflare Quick Tunnel.
# Requires cloudflared: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/
# The public URL changes every time the tunnel restarts.

$ErrorActionPreference = "Stop"
$url = $env:CACHE22_LOCAL_URL
if (-not $url) { $url = "http://localhost:8080" }

if (-not (Get-Command cloudflared -ErrorAction SilentlyContinue)) {
  Write-Error "cloudflared not found. Install it from the URL above and retry."
  exit 1
}

Write-Host "Starting quick tunnel to $url"
Write-Host "The public URL printed below changes on every restart."
& cloudflared tunnel --no-autoupdate --url $url
