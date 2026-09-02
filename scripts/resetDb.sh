#!/bin/bash

set -e

echo "🔄 Resetting database (clearing everything)..."

sudo docker compose exec -T db psql -U postgres -d myapp <<EOF
-- Drop entire public schema (this removes ALL tables, sequences, views, functions, etc.)
DROP SCHEMA public CASCADE;

-- Recreate empty public schema
CREATE SCHEMA public;

-- Restore default permissions
GRANT ALL ON SCHEMA public TO postgres;
GRANT ALL ON SCHEMA public TO public;
EOF

echo "✅ Database has been completely cleared!"