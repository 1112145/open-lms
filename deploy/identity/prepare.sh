#!/usr/bin/env bash
# Configure a fresh, disposable realm for the browser tests.
set -euo pipefail
cd "$(dirname "$0")"

for attempt in {1..60}; do
  if curl -fs --max-time 3 http://127.0.0.1:58082/realms/training-test >/dev/null; then
    docker compose -f compose.yml exec -T lms-check-ldap \
      ldapadd -x -D cn=admin,dc=example,dc=org -w test-directory < staff.ldif
    exec node federation.mjs
  fi
  sleep 3
done

echo 'Keycloak did not finish importing the test realm.' >&2
docker compose -f compose.yml logs --tail=30 broker >&2
exit 1
