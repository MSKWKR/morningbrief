#!/bin/sh
# Scan an existing Docker tarball, or build and export a local image.
# Write the full HTML report and fail on MEDIUM or higher findings.
set -e
IMAGE_TAR="${1:-}"
if [ -n "$IMAGE_TAR" ]; then
  IMAGE_TAR="$(realpath -e "$IMAGE_TAR")"
fi
cd "$(dirname "$0")/.."

TRIVY_IMAGE="${TRIVY_IMAGE:-aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

if [ -z "$IMAGE_TAR" ]; then
  IMAGE_TAR="$TMP_DIR/moku.tar"
  docker build -t moku:scan .
  docker save moku:scan -o "$IMAGE_TAR"
fi

scan() {
  docker run --rm --user "$(id -u):$(id -g)" \
    -v "$IMAGE_TAR:/work/moku.tar:ro" \
    -v "$PWD/deploy/trivy-html.tpl:/templates/html.tpl:ro" \
    -v "$TMP_DIR:/out" \
    "$TRIVY_IMAGE" image --no-progress --cache-dir /out/cache --input /work/moku.tar "$@"
}

scan --format template --template "@/templates/html.tpl" -o /out/trivy-report.html
cp "$TMP_DIR/trivy-report.html" trivy-report.html
echo "Report written to trivy-report.html"

scan --skip-db-update --skip-java-db-update --severity MEDIUM,HIGH,CRITICAL --exit-code 1
