#!/usr/bin/env bash
set -euo pipefail
# Deploy Zeal Account to staging (your own host — set STAGING_ISSUER).
#
# Requires STAGING_HOST (ssh alias of the staging box) and accepts
# optional STAGING_DIR / STAGING_URL / STAGING_ISSUER / STAGING_SMTP_FROM /
# STAGING_ISSUER_HOSTS. Set them in .env (git-ignored; `just` exports it) or
# in the environment — none are stored in the repo.
#
# One-time prerequisites (wired manually, kept by the server):
#   - cloudflared ingress in ~/.cloudflared/config.yml on the server:
#       - hostname: account.example.com
#         service: http://localhost:8082
#     plus `cloudflared tunnel route dns <tunnel> account.example.com`
#   - a user systemd lingering session (loginctl enable-linger)
#
# Everything below is idempotent: re-run to ship changes.
#
# Usage: ops/deploy-staging.sh       (or: just deploy-staging)
cd "$(dirname "${BASH_SOURCE[0]}")/.."

HOST="${STAGING_HOST:?set STAGING_HOST (ssh alias of the staging box)}"
REMOTE="${STAGING_DIR:-$HOME/Zeal/Account}"
URL="${STAGING_URL:-https://account.example.com}"
STAGING_ISSUER="${STAGING_ISSUER:-$URL}"
STAGING_SMTP_FROM="${STAGING_SMTP_FROM:-noreply@example.com}"
STAGING_ISSUER_HOSTS="${STAGING_ISSUER_HOSTS:-}"

echo "==> [1/5] build backend (static; local Go is newer than the server's)"
mkdir -p bin
(cd backend/account && CGO_ENABLED=0 go build -trimpath -o ../../bin/accountd ./cmd/accountd)

echo "==> [2/5] prepare remote dir"
ssh "$HOST" "mkdir -p '$REMOTE'"

echo "==> [3/5] sync source -> $HOST:$REMOTE"
rsync -a --delete \
    --exclude '.git/' \
    --exclude '.env' \
    --exclude 'database/seeds/*.local.sql' \
    --exclude 'node_modules/' \
    --exclude 'bin/' \
    --exclude 'frontend/account/build/' \
    --exclude 'frontend/account/releases/' \
    --exclude 'frontend/account/current' \
    --exclude 'frontend/account/current.tmp.*' \
    --exclude 'frontend/account/.svelte-kit/' \
    --exclude 'test-results/' \
    --exclude 'playwright-report/' \
    --exclude 'tmp/' \
    ./ "$HOST:$REMOTE/"

echo "==> [4/5] sync binary"
ssh "$HOST" "mkdir -p '$REMOTE/bin'"
rsync -a bin/accountd "$HOST:$REMOTE/bin/accountd"

echo "==> [5/5] remote: infra, secrets, build, migrations, seeds, services"
ssh "$HOST" "REMOTE='$REMOTE' STAGING_ISSUER='$STAGING_ISSUER' STAGING_SMTP_FROM='$STAGING_SMTP_FROM' STAGING_ISSUER_HOSTS='$STAGING_ISSUER_HOSTS' bash -s" <<'REMOTE'
set -euo pipefail
cd "$REMOTE"

# First run: mint the runtime secrets on the server (never in the repo).
if [ ! -f .env ]; then
    cat > .env <<EOF
# Staging runtime config — created by ops/deploy-staging.sh on first deploy.
ACCOUNT_ADDR=127.0.0.1:8082
FRONTEND_URL=http://127.0.0.1:8083
OIDC_ISSUER=$STAGING_ISSUER
ISSUER_HOSTS=$STAGING_ISSUER_HOSTS
COOKIE_SECURE=true
KEY_ENC_HEX=$(openssl rand -hex 32)
GLOBAL_SECRET=$(openssl rand -hex 32)
DATABASE_URL=postgres://account:account@127.0.0.1:5440/account?sslmode=disable
REDIS_URL=redis://127.0.0.1:6390/0
# Soft-deleted accounts are hard-purged after this grace period (Go duration).
ACCOUNT_DELETE_GRACE=720h
# Background purge interval (Go duration); 0 disables the worker.
ACCOUNT_PURGE_INTERVAL=1h
# Identity-verification OTP only; empty SMTP logs codes server-side.
SMTP_HOST=
SMTP_PORT=587
SMTP_USER=
SMTP_PASS=
SMTP_FROM=$STAGING_SMTP_FROM
EOF
    chmod 600 .env
    echo "    created .env (secrets generated server-side)"
fi

just up          # docker compose: postgres + redis on loopback ports
just migrate-up  # schema (forward-only)
just seed-required # master data (idempotent; migrations never INSERT)

# Frontend deps + production build; npm ci only when the lockfile changed.
if [ ! -d frontend/account/node_modules ] \
 || [ frontend/account/package-lock.json -nt frontend/account/node_modules/.package-lock.json ]; then
    echo "==> npm ci (frontend)"
    (cd frontend/account && npm ci)
fi
echo "==> build + publish frontend (immutable release)"
# --no-restart: units are (re)installed below; the single restart at the end
# picks up the flipped `current` symlink.
ops/publish-frontend.sh --no-restart

install -d -m 755 ~/.config/systemd/user
install -m 644 ops/systemd/*.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable accountd account-web
systemctl --user restart accountd account-web
sleep 2
systemctl --user is-active accountd account-web

echo "==> local smoke (front door serves API + frontend)"
curl -fsS http://127.0.0.1:8082/healthz
echo
curl -fsS -o /dev/null http://127.0.0.1:8082/login
echo "    GET /login through the front door: OK"
REMOTE

echo "==> public smoke: $URL"
curl -fsS "$URL/healthz"
echo
echo "deployed: $URL"
