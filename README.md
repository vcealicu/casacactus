# casacactus

The site in `public/` is static. The homepage in every language, the where-to-stay
page and `sitemap.xml` are generated, so edit the sources in `deploy/site/`:

- `site.json` for prices, times, email, address and ratings
- `i18n/<lang>.json` for the copy
- `*.tmpl` for the markup

`deploy/deploy.sh` rebuilds the pages and the gallery list before it syncs.

To build by hand:

    cd deploy
    ./bin/build-pages -site ./site -out ../public

After changing the Go code:

    cd deploy
    go build -o bin/build-gallery ./cmd/build-gallery
    go build -trimpath -ldflags "-s -w" -o bin/build-pages ./cmd/build-pages
