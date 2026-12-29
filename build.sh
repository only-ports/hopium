#!/bin/sh
# Builds the program for this machine into build/hopium. The pages of the panel and the gates for nodes go inside of it.
set -eu
cd "$(dirname "$0")"
version=${VERSION:-dev}
flags="-s -w -X github.com/only-ports/hopium/internal/programs.Version=$version"
if [ -z "${PAGES_ARE_BUILT:-}" ]; then
    (cd web && npm ci --no-audit --no-fund && npm run build)
fi
for pair in x86_64:amd64 aarch64:arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH=${pair#*:} go build -trimpath -ldflags "$flags" \
        -o "internal/programs/dist/${pair%:*}" ./cmd/hopium-gate
done
CGO_ENABLED=0 go build -trimpath -ldflags "$flags" -o build/hopium ./cmd/hopium
echo build/hopium
