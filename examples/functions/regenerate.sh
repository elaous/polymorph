#!/bin/sh
set -eu
cd "$(dirname "$0")"
for name in checksum movingaverage orders similarity; do
  go run ../../cmd/polymorph compile --lang go,python,typescript,rust,cpp,csharp \
    --out "$name" "$name/$name.proto"
done
