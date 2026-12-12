#!/usr/bin/env bash
set -euo pipefail

latest_version=$(git tag --list |
    sed -En 's/^v?((0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))$/\1/p' |
    sort -V | tail -n 1)

next_tag=0.0.0
previous_tag=
if [[ -n "$latest_version" ]]; then
    patch=${latest_version##*.}
    next_tag="${latest_version%.*}.$((patch + 1))"
    previous_tag=$(git tag --list "$latest_version" "v$latest_version" | head -n 1)
fi

printf 'tag=%s\nprevious_tag=%s\n' "$next_tag" "$previous_tag"
