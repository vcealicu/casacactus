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

# Nginx config (if changed)
if [ -f "$NGINX_SRC" ]; then
    if ! cmp -s "$NGINX_SRC" "$NGINX_DEST" 2>/dev/null; then
        echo ""
        echo "> NGINX CONFIG..."
        sudo cp "$NGINX_SRC" "$NGINX_DEST"
        if sudo nginx -t 2>&1 | grep -q "successful"; then
            sudo systemctl reload nginx
            echo "  [⚡] nginx deployed & reloaded"
        else
            echo "  [✗] nginx config invalid — not reloaded"
        fi
    else
        echo ""
        echo "  [—] nginx unchanged"
    fi
fi

echo ""
echo "  ✅ DEPLOYED"
echo ""