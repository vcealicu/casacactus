#!/bin/bash
# ─────────────────────────────────────────────────────────
# Deploy script — casacactusbuenavista.com
# Run as: coder
# ─────────────────────────────────────────────────────────
set -euo pipefail

DEPLOY_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$DEPLOY_DIR")"
SRC_DIR="$PROJECT_DIR/public"
DEST_DIR="/var/www/casacactusbuenavista.com/public"
NGINX_SRC="$DEPLOY_DIR/nginx.conf"
NGINX_DEST="/etc/nginx/sites-available/www.casacactusbuenavista.com"
GALLERY_BIN="$DEPLOY_DIR/bin/build-gallery"
PAGES_BIN="$DEPLOY_DIR/bin/build-pages"

echo ""
echo "  ╔═══════════════════════════════════════╗"
echo "  ║  🚀 DEPLOY — casacactusbuenavista.com"
echo "  ╚═══════════════════════════════════════╝"
echo ""

# Build the gallery from whatever is currently in public/images/
echo "> BUILDING GALLERY..."
if [ -x "$GALLERY_BIN" ]; then
    "$GALLERY_BIN" -dir "$SRC_DIR/images" -html "$SRC_DIR/gallery.html" \
        | sed 's/^/  [🖼] /'
else
    echo "  [✗] $GALLERY_BIN not found or not executable" >&2
    exit 1
fi

# Render every language of every page, and sitemap.xml, from deploy/site/
echo ""
echo "> BUILDING PAGES..."
if [ -x "$PAGES_BIN" ]; then
    "$PAGES_BIN" -site "$DEPLOY_DIR/site" -out "$SRC_DIR" \
        | sed 's/^/  [📄] /'
else
    echo "  [✗] $PAGES_BIN not found or not executable" >&2
    exit 1
fi

# Sync public/ → /var/www/
echo ""
echo "> SYNCING FILES..."
rsync -av --checksum --delete \
    --out-format="  [↑] %n" \
    "$SRC_DIR"/ "$DEST_DIR"/

# Nginx config (if changed). coder owns the site config and may reload nginx.
# A reload checks the config first, so a broken one is refused and nginx keeps
# serving the old one. The old file is then put back.
if [ -f "$NGINX_SRC" ]; then
    echo ""
    if cmp -s "$NGINX_SRC" "$NGINX_DEST"; then
        echo "  [—] nginx unchanged"
    else
        echo "> NGINX CONFIG..."
        NGINX_OLD="$(mktemp)"
        trap 'rm -f "$NGINX_OLD"' EXIT
        cp "$NGINX_DEST" "$NGINX_OLD"
        cp "$NGINX_SRC" "$NGINX_DEST"
        if systemctl --no-ask-password reload nginx; then
            echo "  [⚡] nginx deployed & reloaded"
        else
            cp "$NGINX_OLD" "$NGINX_DEST"
            echo "  [✗] nginx reload failed, previous config restored" >&2
            exit 1
        fi
    fi
fi

echo ""
echo "  ✅ DEPLOYED"
echo ""