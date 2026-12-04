#!/bin/bash
set -e

echo "building web..."
cd web
bun install --frozen-lockfile
bun run build
cd ..
echo "build new-api..."
go build -o new-api
echo "done!!!"
md5sum new-api
