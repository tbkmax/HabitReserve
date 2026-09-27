#!/bin/sh
set -eu

source_dir=/source
target_dir=/target

for file in tls.crt tls.key; do
    if [ ! -f "$source_dir/$file" ]; then
        echo "missing required TLS file: $source_dir/$file" >&2
        exit 1
    fi
done

mkdir -p "$target_dir"
chown 101:101 "$target_dir"
chmod 0700 "$target_dir"

cp "$source_dir/tls.crt" "$target_dir/tls.crt.new"
cp "$source_dir/tls.key" "$target_dir/tls.key.new"
chown 101:101 "$target_dir/tls.crt.new" "$target_dir/tls.key.new"
chmod 0444 "$target_dir/tls.crt.new"
chmod 0400 "$target_dir/tls.key.new"
mv -f "$target_dir/tls.crt.new" "$target_dir/tls.crt"
mv -f "$target_dir/tls.key.new" "$target_dir/tls.key"

echo "Prepared TLS certificate material for the unprivileged proxy."
