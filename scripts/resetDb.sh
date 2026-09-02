#!/bin/bash

echo "Resetting database..."

sudo docker compose exec -T db psql -U postgres -d myapp <<EOF
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
GRANT ALL ON SCHEMA public TO postgres;
GRANT ALL ON SCHEMA public TO public;
EOF

# Run your init SQL
sudo docker compose exec -T db psql -U postgres -d myapp < initdb/01-init.sql

echo "Database reset done!"