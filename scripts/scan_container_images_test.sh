#!/usr/bin/env bash
set -Eeuo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$repo_root/artifacts"
test_dir="$(mktemp -d "$repo_root/artifacts/scan-test.XXXXXX")"
test_dir="$(cd "$test_dir" && pwd -P)"
cleanup() {
    case "$test_dir" in
        "$repo_root"/artifacts/scan-test.*) rm -rf -- "$test_dir" ;;
        *) echo "Refusing to remove unexpected test directory: $test_dir" >&2 ;;
    esac
}
trap cleanup EXIT
mkdir -p "$test_dir/bin"
: > "$test_dir/scan.env"

cat > "$test_dir/bin/docker" <<'EOF'
#!/usr/bin/env bash
set -Eeuo pipefail

if [[ "$1" == compose ]]; then
    if [[ "$2" == version ]]; then
        exit 0
    fi
    if [[ " $* " == *" config --images "* ]]; then
        printf '%s\n' \
            habitreserve-public:test habitreserve-admin:test \
            habitreserve-proxy:test habitreserve-db:test \
            habitreserve-tls-init:test habitreserve-certgen:test \
            example.test/monitoring:v1
        exit 0
    fi
fi

if [[ "$1" == image && "$2" == save ]]; then
    : > "$4"
    exit 0
fi

if [[ "$1" == run ]]; then
    exit_code=0
    input=""
    for ((i = 1; i <= $#; i++)); do
        arg="${!i}"
        case "$arg" in
            --exit-code)
                next=$((i + 1))
                exit_code="${!next}"
                ;;
            --input)
                next=$((i + 1))
                input="${!next}"
                ;;
        esac
    done
    if [[ "$input" == *example.test_monitoring* && "$exit_code" == 1 ]]; then
        exit 1
    fi
    if [[ "$input" == *habitreserve-public* && "$exit_code" == 1 && "${MOCK_REPOSITORY_FINDING:-0}" == 1 ]]; then
        exit 1
    fi
    if [[ "$input" == *example.test_monitoring* && "${MOCK_SCAN_FAILURE:-0}" == 1 ]]; then
        exit 2
    fi
    exit 0
fi

echo "Unexpected Docker invocation: $*" >&2
exit 2
EOF
chmod +x "$test_dir/bin/docker"

scan=(bash "$repo_root/scripts/scan_container_images.sh" --env-file "$test_dir/scan.env" --skip-prepare)
if PATH="$test_dir/bin:$PATH" "${scan[@]}" --output-dir "$test_dir/strict" > "$test_dir/strict.log" 2>&1; then
    echo "The default scan must fail on external image findings." >&2
    exit 1
fi

PATH="$test_dir/bin:$PATH" "${scan[@]}" --gate-repository-images-only --output-dir "$test_dir/scoped" > "$test_dir/scoped.log" 2>&1
grep -q 'All repository-built images passed' "$test_dir/scoped.log"
grep -q '::warning::Third-party image' "$test_dir/scoped.log"

if MOCK_REPOSITORY_FINDING=1 PATH="$test_dir/bin:$PATH" "${scan[@]}" --gate-repository-images-only --output-dir "$test_dir/repository-finding" > "$test_dir/repository-finding.log" 2>&1; then
    echo "Repository image findings must fail the scoped scan." >&2
    exit 1
fi

if MOCK_SCAN_FAILURE=1 PATH="$test_dir/bin:$PATH" "${scan[@]}" --gate-repository-images-only --output-dir "$test_dir/failure" > "$test_dir/failure.log" 2>&1; then
    echo "Scanner execution errors must fail the scoped scan." >&2
    exit 1
fi

echo "Container scan gate tests passed."
