#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p archives
for project in go-pass readme-only; do
    (cd "$project" && zip -q -r "../archives/$project.zip" .)
done
printf '%s\n' 'Созданы examples/archives/go-pass.zip, readme-only.zip'
