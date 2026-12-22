#!/bin/bash
# Installs the packages in dist/ on several distributions and checks that gco
# works on each. Needs Docker. Build the packages first with:
#   goreleaser release --snapshot --clean
set -euo pipefail
cd "$(dirname "$0")/.."

version=$(jq -r .version dist/metadata.json)
case $(docker info --format '{{.Architecture}}') in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "no packages for this architecture" >&2; exit 1 ;;
esac

logs=$(mktemp -d)
names=() pids=()
check() { # <image> <install command>
  local name=${1%%:*}
  docker run --rm -v "$PWD/dist:/dist:ro" -v "$PWD/packaging:/packaging:ro" "$1" \
    sh -euc "$2; sh /packaging/smoke-test.sh $version" > "$logs/$name" 2>&1 &
  names+=("$name") pids+=($!)
}

apt="apt-get update -q; apt-get install -qy --no-install-recommends ca-certificates /dist/gco_linux_$arch.deb"
check debian:stable-slim "$apt"
check ubuntu:latest "$apt"
check fedora:latest "dnf install -qy /dist/gco_linux_$arch.rpm"
check alpine:latest "apk add -q git bash; tar -xzf /dist/gco_linux_$arch.tar.gz -C /usr/local/bin gco"

failed=0
for i in "${!pids[@]}"; do
  if wait "${pids[$i]}"; then
    echo "ok      ${names[$i]}: $(tail -1 "$logs/${names[$i]}")"
  else
    echo "FAILED  ${names[$i]}"
    tail -30 "$logs/${names[$i]}"
    failed=1
  fi
done
exit $failed
