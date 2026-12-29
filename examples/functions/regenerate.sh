#!/bin/sh
set -eu
cd "$(dirname "$0")"
for name in billing checksum inventory itinerary movingaverage orders payments permissions shipping similarity; do
  go run ../../cmd/polymorph compile --lang go,python,typescript,rust,cpp,csharp \
    --out "$name" "$name/$name.poly"
done
