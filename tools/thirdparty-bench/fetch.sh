#!/bin/sh
# Clone the third-party benchmark sources at the commits the published results used.
# Usage: tools/thirdparty-bench/fetch.sh <dir>
set -eu
dir=${1:?usage: fetch.sh <dir>}
mkdir -p "$dir"
fetch() { # repo commit name
  [ -d "$dir/$3/.git" ] || git clone -q "https://github.com/$1" "$dir/$3"
  git -C "$dir/$3" fetch -q --depth 1 origin "$2" 2>/dev/null || true
  git -C "$dir/$3" checkout -q "$2"
}
fetch amazon-science/pylang 84d9bad207705f55f1474d78841e4e840a57f76d pylang
fetch Lossfunk/EsolangBench f09f50d0ad5fbb10aa54a770017ed78885eb8970 EsolangBench
echo "sources in $dir"
