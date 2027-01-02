#!/usr/bin/env bash
set -euo pipefail
if [[ $# -gt 1 || ( $# -eq 1 && $1 != --tmpfs ) ]]; then
    printf 'usage: bash recovery.sh [--tmpfs]\n' >&2
    exit 2
fi
project=drill-$(python3 -I -c 'import uuid; print(uuid.uuid4().hex)')
stack(){ docker compose -p "$project" "$@"; }
stack build tests
mounts=()
if [[ ${1:-} == --tmpfs ]]; then
    mounts=(--tmpfs "/var/fdb/data:size=4g,mode=0755")
    stack -f compose.yaml -f - up -d fdb <<'YAML'
services:
  fdb:
    tmpfs:
      - /var/fdb/data:size=4g,mode=0755
YAML
else
    stack up -d fdb
fi
source_id=$(stack ps -q fdb)
trap 'docker stop "$source_id" ${target_id:+"$target_id"}' EXIT
image=$(docker inspect --format '{{.Image}}' "$source_id")
target_id=$(docker run -d "${mounts[@]}" --network "${project}_default" --network-alias target "$image")
for id in "$source_id" "$target_id"; do
 if (( ${#mounts[@]} )); then
    docker exec "$id" df -T /var/fdb/data | awk 'NR == 2 && $2 == "tmpfs" {ok=1} END {exit !ok}'
 fi
 docker exec "$id" fdbcli --timeout 30 --exec 'configure new single ssd'
 docker exec -d "$id" backup_agent -C /var/fdb/fdb.cluster
 done
phase(){ stack run --no-deps -e RECOVERY_PHASE="$1" --entrypoint /bin/check tests -test.v -test.run '^TestRecovery$'; }
getversion(){ docker exec "$1" fdbcli --timeout 10 --exec getversion | tr -dc 0-9; }
# Positions in the event stream are database versions, which only move forward.
advance(){ docker exec "$1" fdbcli --timeout 60 --exec "advanceversion $2" >/dev/null; for _ in {1..60}; do v=$(getversion "$1") || v=; [[ -n "$v" && "$v" -ge "$2" ]] && return; sleep 1; done; printf 'version did not advance\n' >&2; return 1; }
# A source that has lived 90 days, as in a real loss: two fresh databases would hide the gap.
advance "$source_id" 7776000000000
phase empty
seed=$(phase seed) || { printf '%s\n' "$seed"; exit 1; }
printf '%s\n' "$seed"
docker exec "$source_id" timeout 180 fdbbackup start -C /var/fdb/fdb.cluster -d file:///tmp/drill -w
docker exec "$source_id" tar -C /tmp -cf - drill | docker exec -i "$target_id" tar -C /tmp -xf -
docker exec "$target_id" sh -ec 'set -- /tmp/drill/backup-*; test "$#" = 1 && test -d "$1" || exit 1; timeout 180 fdbrestore start --dest-cluster-file /var/fdb/fdb.cluster -r "file://$1" -w'
printf 'versions: source %s, restored target %s\n' "$(getversion "$source_id")" "$(getversion "$target_id")"
verified=$(phase verify) || { printf '%s\n' "$verified"; exit 1; }
printf '%s\n' "$verified"
[[ "$seed" == *snapshot=* && "${seed#*snapshot=}" != '' ]]
identity=${seed#*snapshot=}; identity=${identity%%$'\n'*}
[[ "$verified" == *"snapshot=$identity"* ]]
printf 'PASS: native restore, snapshot, history, replay and delta\n'
