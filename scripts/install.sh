#!/usr/bin/env bash
set -euo pipefail
umask 077

usage() {
  printf 'Usage: %s [install-directory]\n' "$0"
}

if [[ ${1:-} == --help ]]; then
  usage
  exit 0
fi
if [[ $# -gt 1 || ${1:-} == -* ]]; then
  usage >&2
  exit 2
fi

source_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
install_dir="${1:-${XDG_DATA_HOME:-$HOME/.local/share}/job-search-demo}"
mkdir -p -- "$install_dir"
install_dir="$(cd "$install_dir" && pwd -P)"
if [[ "$install_dir/" == "$source_dir/"* ]]; then
  printf '%s\n' 'Choose an install directory outside the source checkout.' >&2
  exit 1
fi
if [[ -e "$install_dir/config.json" || -e "$install_dir/job_search_master.sqlite" || -e "$install_dir/bin/job-search" ]]; then
  printf '%s\n' 'Choose a separate directory for the demo. This path contains a full job search installation.' >&2
  exit 1
fi

binary="$install_dir/bin/job-search-demo"
launcher="$install_dir/start"
if [[ -L "$install_dir/bin" || -L "$install_dir/.demo" || -L "$binary" || -L "$launcher" || -d "$binary" || -d "$launcher" ]]; then
  printf '%s\n' 'Choose an install directory with ordinary executable and data paths.' >&2
  exit 1
fi

staging="$(mktemp -d "$install_dir/.install-XXXXXXXX")"
trap 'rm -rf -- "$staging"' EXIT
(
  cd "$source_dir"
  CGO_ENABLED=0 "${GO_BIN:-go}" build -mod=readonly -trimpath -o "$staging/job-search-demo" .
)
cat > "$staging/start" <<'LAUNCHER'
#!/usr/bin/env bash
set -euo pipefail
app_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$app_dir"
exec "$app_dir/bin/job-search-demo" "$@"
LAUNCHER

mkdir -p "$install_dir/bin"
chmod 700 "$staging/job-search-demo" "$staging/start"
mv -f -- "$staging/job-search-demo" "$binary"
mv -f -- "$staging/start" "$launcher"
printf 'Installed at %s\n' "$install_dir"
printf 'Start the dashboard with\n  %q\n' "$launcher"
