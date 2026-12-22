#!/bin/sh
# Checks that the gco on the PATH works: smoke-test.sh <expected version>
set -eu
test "$(gco --version)" = "gco $1"
GCO_ROOT=$(mktemp -d)
export GCO_ROOT
gco get https://github.com/zerovox/gco
dir=$(bash -c 'eval "$(gco init bash)" && cd / && gco cd gc && pwd')
test "$dir" = "$GCO_ROOT/github.com/zerovox/gco"
echo "gco $1 works"
