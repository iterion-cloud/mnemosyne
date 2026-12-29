#!/bin/bash
set -euo pipefail
project=mnemosyne-pilot-641a
stack(){ docker compose -p "$project" "$@"; }
stack exec -T fdb fdbcli --timeout 15 --exec 'status minimal'
coproc CLIENT { docker run -i --network "${project}_default" --user 65534:65534 -v "$PWD/smoke.py:/smoke.py:ro" python@sha256:df5f432ededef71dda688441d1e57f631b2427541ac6cce5cf65da41745d3f76 python -I /smoke.py; }
client=$CLIENT_PID
read -r initial <&"${CLIENT[0]}"
app=$(stack run -d --no-deps --use-aliases --entrypoint sh -e AGENTS_FILE=/tmp/agents -e FDB_CLUSTER_FILE=/tmp/fdb.cluster app -ec 'until test -s /tmp/agents; do sleep .1; done; exec /usr/local/bin/mnemosyne')
trap 'docker stop -t 30 "$app"' EXIT
stack exec -T fdb cat /var/fdb/fdb.cluster | docker exec -i "$app" sh -c 'cat >/tmp/fdb.cluster'
printf '%s' "$initial" | docker exec -i "$app" sh -c 'cat >/tmp/agents'
for i in {1..100}; do if docker exec "$app" grep -q ':1F90 ' /proc/net/tcp6; then break; fi; sleep .1; done
printf 'start\n' >&"${CLIENT[1]}"
read -r updated <&"${CLIENT[0]}"
printf '%s' "$updated" | docker exec -i "$app" sh -c 'cat >/tmp/agents'
docker kill -s HUP "$app"
printf 'reload\n' >&"${CLIENT[1]}"
read -r result <&"${CLIENT[0]}"
wait "$client"
docker stop -t 30 "$app"
code=$(docker inspect -f '{{.State.ExitCode}}' "$app")
test "$code" = 0 || { printf 'unclean shutdown: exit code %s\n' "$code" >&2; exit 1; }
printf '%s\n' "$result"
