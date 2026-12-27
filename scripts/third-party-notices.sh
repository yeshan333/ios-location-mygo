#!/usr/bin/env bash
# Package licenses from the application graph, excluding Go tools and tests.
set -euo pipefail
export CGO_ENABLED=0 GOOS=darwin LC_ALL=C

notice() {
  local name="$1" file="$2"
  if [[ ! -s "$file" ]]; then
    echo "Missing license for $name: $file" >&2
    exit 1
  fi
  printf '\n----- %s -----\n\n' "$name"
  cat "$file"
  printf '\n'
}

printf 'iOS Location — Third-party software notices\n'
notice 'Go runtime and standard library' "$(go env GOROOT)/LICENSE"

# Both slices are distributed. When a new dependency lacks a root LICENSE,
# stop the build so the correct attribution can be added explicitly.
for arch in arm64 amd64; do
  GOARCH="$arch" go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}} {{.Dir}}{{end}}{{end}}' . || exit 1
done | sort -u | while read -r module dir; do
  [[ -n "$module" ]] || continue
  notice "$module" "$dir/LICENSE"
  if [[ "$module" == github.com/egoist/mygo@* ]]; then
    notice 'MyGo shader and shaderir — Copyright 2020, 2022 The Ebiten Authors, 2023 The Ebitengine Authors' "$dir/internal/shader/LICENSE"
  fi
done
