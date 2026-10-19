#!/usr/bin/env bash
# Create (or update) the app's Postgres role and database. Safe to re-run.
#
#   DB_NAME   database name               (default: whatsapp)
#   DB_USER   login role for the app      (default: whatsapp)
#   DB_PASS   role password               (default: random, printed at the end)
#   DB_HOST / DB_PORT  used only to build DATABASE_URL (default: localhost / 5432)
#   ADMIN_URL superuser connection, e.g. postgres://postgres:pw@localhost:5432/postgres
#             (default: run psql as the local `postgres` OS user via sudo)
#   ENV_FILE  if set, DATABASE_URL in this file is replaced (or appended)
#
# The role owns the database, the public schema and every existing object in it,
# because the API applies its migrations on startup and must be able to ALTER tables.
set -euo pipefail

DB_NAME=${DB_NAME:-whatsapp}
DB_USER=${DB_USER:-whatsapp}
DB_HOST=${DB_HOST:-localhost}
DB_PORT=${DB_PORT:-5432}
if [ -z "${DB_PASS:-}" ]; then
  DB_PASS=$(openssl rand -hex 16)
  generated=1
fi

admin_psql() {
  if [ -n "${ADMIN_URL:-}" ]; then
    psql "$ADMIN_URL" "$@"
  elif [ "$(id -un)" = postgres ]; then
    psql "$@"
  else
    sudo -u postgres psql "$@"
  fi
}

# Connect to a specific database with the same admin credentials.
admin_psql_db() {
  local db=$1; shift
  if [ -n "${ADMIN_URL:-}" ]; then
    psql "$(sed -E "s#^(postgres(ql)?://[^/]*)/?[^?]*#\1/$db#" <<<"$ADMIN_URL")" "$@"
  elif [ "$(id -un)" = postgres ]; then
    psql -d "$db" "$@"
  else
    sudo -u postgres psql -d "$db" "$@"
  fi
}

echo "==> Role $DB_USER and database $DB_NAME"
admin_psql -v ON_ERROR_STOP=1 -q -v db="$DB_NAME" -v user="$DB_USER" -v pass="$DB_PASS" <<'SQL'
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'user', :'pass')
  WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'user') \gexec
SELECT format('ALTER ROLE %I LOGIN PASSWORD %L', :'user', :'pass')
  WHERE EXISTS (SELECT FROM pg_roles WHERE rolname = :'user') \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'db', :'user')
  WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'db') \gexec
SELECT format('ALTER DATABASE %I OWNER TO %I', :'db', :'user') \gexec
SELECT format('GRANT ALL PRIVILEGES ON DATABASE %I TO %I', :'db', :'user') \gexec
SQL

echo "==> Public schema access"
admin_psql_db "$DB_NAME" -v ON_ERROR_STOP=1 -q -v user="$DB_USER" <<'SQL'
-- Postgres 15+ no longer lets every role create objects in public.
SELECT format('ALTER SCHEMA public OWNER TO %I', :'user') \gexec
SELECT format('GRANT ALL ON SCHEMA public TO %I', :'user') \gexec

-- Hand over objects created earlier by another role (e.g. migrations run as postgres).
-- ALTER TABLE also moves the sequences owned by the table's serial/identity columns.
SELECT format('ALTER TABLE public.%I OWNER TO %I', c.relname, :'user')
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'f')
   AND pg_get_userbyid(c.relowner) <> :'user' \gexec
SELECT format('ALTER %s public.%I OWNER TO %I',
              CASE c.relkind WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' ELSE 'SEQUENCE' END,
              c.relname, :'user')
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = 'public' AND c.relkind IN ('v', 'm', 'S')
   AND pg_get_userbyid(c.relowner) <> :'user'
   AND NOT EXISTS (SELECT FROM pg_depend d
                    WHERE d.objid = c.oid AND d.classid = 'pg_class'::regclass
                      AND d.deptype IN ('a', 'i')) \gexec

SELECT format('GRANT ALL ON ALL TABLES IN SCHEMA public TO %I', :'user') \gexec
SELECT format('GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO %I', :'user') \gexec
SELECT format('GRANT ALL ON ALL FUNCTIONS IN SCHEMA public TO %I', :'user') \gexec
SQL

# Percent-encode the password for use inside a URL.
urlencode() {
  local s=$1 out= c i
  for ((i = 0; i < ${#s}; i++)); do
    c=${s:i:1}
    case $c in [a-zA-Z0-9.~_-]) out+=$c ;; *) out+=$(printf '%%%02X' "'$c") ;; esac
  done
  printf '%s' "$out"
}

url="postgres://$DB_USER:$(urlencode "$DB_PASS")@$DB_HOST:$DB_PORT/$DB_NAME?sslmode=disable"

if [ -n "${ENV_FILE:-}" ]; then
  touch "$ENV_FILE"
  if grep -q '^DATABASE_URL=' "$ENV_FILE"; then
    tmp=$(mktemp)
    awk -v u="$url" '/^DATABASE_URL=/ && !done { print "DATABASE_URL=" u; done = 1; next } { print }' \
      "$ENV_FILE" >"$tmp"
    cat "$tmp" >"$ENV_FILE" && rm -f "$tmp"
  else
    printf 'DATABASE_URL=%s\n' "$url" >>"$ENV_FILE"
  fi
  echo "==> Updated DATABASE_URL in $ENV_FILE"
fi

echo "==> Done"
if [ -n "${generated:-}" ] && [ -z "${ENV_FILE:-}" ]; then
  echo "    generated password — save it now:"
  echo "    DATABASE_URL=$url"
else
  echo "    DATABASE_URL=postgres://$DB_USER:<DB_PASS>@$DB_HOST:$DB_PORT/$DB_NAME?sslmode=disable"
fi
