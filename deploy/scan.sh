#!/bin/sh
# Build the image, export a tarball (avoiding docker.sock mount), write an HTML
# vulnerability report, and fail if Trivy found HIGH/CRITICAL findings.
set -e
cd "$(dirname "$0")/.."

TRIVY_IMAGE="${TRIVY_IMAGE:-aquasec/trivy:0.60.0}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

docker build -t moku:scan .
docker save moku:scan -o "$TMP_DIR/moku.tar"

docker run --rm \
  -v "$TMP_DIR:/work:ro" \
  -v "$(pwd)/deploy/trivy-html.tpl:/templates/html.tpl:ro" \
  -v "$(pwd):/out" \
  "$TRIVY_IMAGE" image --input /work/moku.tar \
  --format template --template "@/templates/html.tpl" \
  -o /out/trivy-report.html
echo "Report written to trivy-report.html"

docker run --rm \
  -v "$TMP_DIR:/work:ro" \
  "$TRIVY_IMAGE" image --input /work/moku.tar \
  --severity HIGH,CRITICAL --exit-code 1
