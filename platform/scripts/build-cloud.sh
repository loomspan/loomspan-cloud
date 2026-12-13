#!/usr/bin/env bash
# Shared source build for the local K3s node and release image candidates.
set -euo pipefail
cd "$(dirname "$0")/../.."
version=$(go -C platform run ./internal/buildtool cloud-version)
python3 execution-engine/build-pinned.py "$@"
go -C platform run ./internal/buildtool build-cloud --expected-version "$version" --linux-images
go -C platform build -o build/loomspan-installer ./cmd/loomspan-installer
