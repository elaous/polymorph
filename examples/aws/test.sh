#!/bin/sh
# Runs the generated SDK code against a local stand-in for S3.
set -eu
cd "$(dirname "$0")"
# The caller's AWS settings stay out of the clients.
unset AWS_PROFILE AWS_DEFAULT_PROFILE
export AWS_CONFIG_FILE=/dev/null AWS_SHARED_CREDENTIALS_FILE=/dev/null

go run ../../cmd/polymorph compile --lang go,python,typescript,rust,csharp --out . blob.poly

port_file=$(mktemp)
python3 -I fake_s3.py >"$port_file" &
server=$!
trap 'kill "$server"; rm -f "$port_file"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
while [ ! -s "$port_file" ]; do
  kill -0 "$server"
  sleep 0.1
done
S3_ENDPOINT="http://127.0.0.1:$(cat "$port_file")"
export S3_ENDPOINT NO_PROXY=127.0.0.1 no_proxy=127.0.0.1

(cd go && go vet ./... && go run .)
(cd typescript && npm ci --no-audit --no-fund && npm test)
python3 -m venv python/venv
python/venv/bin/pip install --quiet --requirement python/requirements.txt
(cd python && venv/bin/python main.py)
(cd rust && cargo run --quiet --locked)
(cd csharp && dotnet run -warnaserror)
