#!/bin/bash
# Real, disposable PostgreSQL cluster with the suite's fake panel and systemd.
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
setup 3.12.0-netron.1
cleanup_pg() {
    pg_ctl -D "${T}/pg" -m fast -w stop >/dev/null || true
    teardown
}
pgport="$(free_port)"
password="$(openssl rand -hex 16)"
printf '%s\n' "${password}" > "${T}/password"
initdb -D "${T}/pg" -U panel --pwfile="${T}/password" --auth-host=scram-sha-256 --auth-local=trust --no-locale -E UTF8 >/dev/null
pg_ctl -D "${T}/pg" -o "-h 127.0.0.1 -p ${pgport} -k ${T}" -l "${T}/pg.log" -w start
trap cleanup_pg EXIT
trap 'echo "PostgreSQL check failed on line ${LINENO}" >&2' ERR
export PGHOST="${T}" PGPORT="${pgport}" PGUSER=panel PGDATABASE=postgres
cat >> "${R}/etc/default/x-ui" <<EOF_ENV
XUI_DB_TYPE=postgres
XUI_DB_DSN=postgres://panel:${password}@127.0.0.1:${pgport}/postgres?sslmode=disable
EOF_ENV
psql -X -v ON_ERROR_STOP=1 -q <<SQL
CREATE TABLE users(id bigserial PRIMARY KEY, role_id int, status text, two_factor_enable boolean, two_factor_token text, login_epoch bigint);
INSERT INTO users(role_id,status,two_factor_enable,two_factor_token) VALUES(1,'active',true,'fixture');
ALTER TABLE users ADD COLUMN username text DEFAULT 'owner';
INSERT INTO users(username,role_id,status,two_factor_enable) VALUES('operator',2,'active',false);
CREATE TABLE admin_roles(id int,owner_role boolean);
INSERT INTO admin_roles VALUES(1,true);
CREATE TABLE settings(id bigserial PRIMARY KEY,key text,value text);
INSERT INTO settings(key,value) VALUES('webPort','${PORT}'),('usageMultiplierEnable','true');
CREATE TABLE clients(id int,owner_admin_id int,disabled_by_owner_admin_id int);
INSERT INTO clients VALUES(1,2,0);
CREATE TABLE inbounds(up bigint,user_id int);
INSERT INTO inbounds VALUES(456,2);
CREATE TABLE history_of_seeders(seeder_name text);
CREATE TABLE unrelated(id int);
SQL
start_stock_panel
before="$(sha "${DBDIR}/x-ui.db")"
make_release v3.12.0 crash
rc=0
out="$(bash "${SCRIPT}" to-stock <<< y 2>&1)" || rc=$?
[[ "${out}" != *"${password}"* ]]
[[ "${rc}" == 40 ]] || { echo "exit ${rc}: ${out}"; exit 1; }
[[ "$(psql -XAtc "SELECT value FROM settings WHERE key='usageMultiplierEnable'")" == true ]]
[[ "$(psql -XAtc 'SELECT two_factor_enable FROM users WHERE id=1')" == t ]]
[[ "$(psql -XAtc 'SELECT count(*) FROM users')" == 2 ]]
make_release v3.12.0 ok
out="$(bash "${SCRIPT}" to-stock <<< y 2>&1)" || { echo "exit ${rc}: ${out}"; exit 1; }
[[ "${out}" != *"${password}"* ]]
[[ "$(psql -XAtc "SELECT value FROM settings WHERE key='twoFactorToken'")" == fixture ]]
[[ "$(psql -XAtc 'SELECT id FROM users')" == 1 ]]
[[ "$(psql -XAtc 'SELECT owner_admin_id FROM clients')" == 1 ]]
[[ "$(psql -XAtc 'SELECT user_id FROM inbounds')" == 1 ]]
[[ "$(psql -XAtc 'SELECT up FROM inbounds')" == 456 ]]
[[ "$(sha "${DBDIR}/x-ui.db")" == "${before}" ]]
psql -Xqc 'INSERT INTO unrelated VALUES(42)'
bash "$(backup_dir)/rollback.sh" --yes
[[ "$(psql -XAtc 'SELECT id FROM unrelated')" == 42 ]]
[[ "$(psql -XAtc "SELECT value FROM settings WHERE key='usageMultiplierEnable'")" == true ]]
echo "PostgreSQL conversion and rollback passed"
