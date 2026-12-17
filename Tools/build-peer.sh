#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../Peer"
bin="$(go env GOPATH)/bin"; export PATH="$bin:$PATH"
v=$(go list -m -f '{{.Version}}' golang.org/x/mobile)
for tool in gomobile gobind; do
  if ! go version -m "$bin/$tool" 2>/dev/null | awk -v v="$v" '$1=="mod" && $2=="golang.org/x/mobile" && $3==v {found=1} END{exit !found}'; then
    go install "golang.org/x/mobile/cmd/$tool@$v"
  fi
done
mkdir -p ../ThirdParty
gomobile bind -target=ios,iossimulator,macos -iosversion=17.0 -macosversion=14.0 -o ../ThirdParty/SharkPeer.xcframework .
