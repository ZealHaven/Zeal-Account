#!/usr/bin/env bash
set -euo pipefail
# Publish the frontend as an immutable release, then restart account-web.
#
# Why (incident 2026-11-13): account-web used to run `node build` — the very
# directory `npm run build` rewrites. Rebuilding while the service ran mixed
# new page chunks with ESM modules already cached from the old build, so
# freshly-loaded routes 500'd ("does not provide an export named 'f'").
#
# Layout after this script runs (all under frontend/account/):
#   build/              scratch output of `vite build` — safe to rewrite at
#                       any time; the running service never reads it
#   releases/<stamp>/   immutable copy of one build (module-relative assets,
#                       so the directory is fully self-contained)
#   current -> releases/<stamp>   what account-web executes (`node current`);
#                       Node resolves the entry to its realpath, so a running
#                       process stays pinned to its release even if the
#                       symlink later flips
#
# Usage: ops/publish-frontend.sh [--no-build] [--no-restart]
#   --no-build    publish the existing build/ as-is (skip `npm run build`)
#   --no-restart  flip the symlink only; the caller restarts the service
#                 (staging deploy does this later in its own flow)
cd "$(dirname "${BASH_SOURCE[0]}")/.."

DO_BUILD=1
DO_RESTART=1
for arg in "$@"; do
    case "$arg" in
        --no-build) DO_BUILD=0 ;;
        --no-restart) DO_RESTART=0 ;;
        *) echo "unknown flag: $arg" >&2; exit 2 ;;
    esac
done

FRONTEND="frontend/account"
KEEP=5

cd "$FRONTEND"

if [ "$DO_BUILD" = 1 ]; then
    echo "==> [1/4] build (scratch: build/)"
    npm run build
else
    echo "==> [1/4] build skipped (--no-build)"
fi

if [ ! -f build/index.js ]; then
    echo "error: build/index.js missing — run without --no-build" >&2
    exit 1
fi

STAMP="$(date +%Y%m%d-%H%M%S)-$(git -C ../.. rev-parse --short HEAD 2>/dev/null || echo nogit)"
REL="releases/$STAMP"

echo "==> [2/4] copy build/ -> $REL"
mkdir -p releases
rsync -a --delete build/ "$REL/"

PREV="$(readlink current 2>/dev/null || true)"

echo "==> [3/4] flip current -> $REL"
# ln + rename: the flip is a single atomic rename, never a window where
# `current` is missing (systemd Restart=always could race a bare ln -sfn).
ln -sfn "$REL" current.tmp.$$
mv -Tf current.tmp.$$ current

# Prune old releases (newest KEEP first; never touch what current points at —
# it is always the newest right after the flip).
echo "==> [3b/4] prune releases (keep $KEEP)"
ls -1t releases | tail -n +$((KEEP + 1)) | sed 's|^|releases/|' | xargs -r rm -rf

if [ "$DO_RESTART" = 1 ]; then
    echo "==> [4/4] restart account-web"
    systemctl --user restart account-web

    # Health: /login is always 200 (no auth). Roll back the symlink if the
    # new release doesn't come up.
    ok=0
    for _ in $(seq 1 20); do
        if curl -fsS -o /dev/null --max-time 2 http://127.0.0.1:8083/login; then
            ok=1
            break
        fi
        sleep 0.5
    done
    if [ "$ok" != 1 ]; then
        echo "error: new release failed health check" >&2
        if [ -n "$PREV" ]; then
            echo "rolling back to $PREV" >&2
            ln -sfn "$PREV" current.tmp.$$
            mv -Tf current.tmp.$$ current
            systemctl --user restart account-web
        fi
        exit 1
    fi
else
    echo "==> [4/4] restart skipped (--no-restart) — caller must restart account-web"
fi

echo "published: $REL"
