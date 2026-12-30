#!/bin/bash
set +x
set -euo pipefail
project=mnemosyne-pilot-641a
stack(){ docker compose -p "$project" "$@"; }
stack exec -T fdb fdbcli --timeout 15 --exec 'status minimal'

# Unique names let the client address each replica directly, even on a reused fixture.
space=smoke-$(od -An -N16 -tx1 /dev/urandom | tr -d '[:space:]')
apps=()
trap 'if (( ${#apps[@]} )); then docker stop -t 30 "${apps[@]}"; fi' EXIT
admin(){ docker exec "${apps[0]}" /usr/local/bin/mnemosyne "$@" >/dev/null; }
for replica in a b; do
    app=$(stack run -d --no-deps --name "$space-$replica" --entrypoint sh \
        -e FDB_CLUSTER_FILE=/tmp/fdb.cluster app -ec \
        'until test -f /tmp/start; do sleep .1; done; exec /usr/local/bin/mnemosyne')
    apps+=("$app")
    stack exec -T fdb cat /var/fdb/fdb.cluster |
        docker exec -i "$app" sh -ec 'umask 077; cat >"$FDB_CLUSTER_FILE"'
    if [[ $replica == a ]]; then admin init; fi
    docker exec "$app" touch /tmp/start
done
started=$(docker inspect -f '{{.State.StartedAt}}' "${apps[@]}")

# Tokens stay inside the client. Only the two test digests cross the private pipe.
coproc CLIENT {
    docker run -i --log-driver none --network "${project}_default" --user 65534:65534 \
        -v "$PWD/smoke.py:/smoke.py:ro" \
        python@sha256:df5f432ededef71dda688441d1e57f631b2427541ac6cce5cf65da41745d3f76 \
        python -I /smoke.py "$space"
}
client=$CLIENT_PID
for role in writer reader; do
    read -r digest <&"${CLIENT[0]}"
    printf '%s\n' "$digest" | docker exec -i "${apps[0]}" /usr/local/bin/mnemosyne \
        agent add "$space-$role" --digest-file - >/dev/null
done
unset digest
check(){
    local result
    printf '%s\n' "$1" >&"${CLIENT[1]}"
    read -r result <&"${CLIENT[0]}"
    [[ $result == ok ]]
}

admin grant "$space-reader" "$space" read
admin grant "$space-writer" "$space" write
check write
admin grant "$space-writer" "$space" read
check read
admin revoke "$space-writer" "$space"
check revoked
admin grant "$space-writer" "$space" read
check restored
admin agent disable "$space-writer"
printf 'disabled\n' >&"${CLIENT[1]}"
wait "$client"
admin agent disable "$space-reader"

[[ $(docker inspect -f '{{.State.StartedAt}}' "${apps[@]}") == "$started" ]]
docker stop -t 30 "${apps[@]}"
trap - EXIT
for app in "${apps[@]}"; do
    code=$(docker inspect -f '{{.State.ExitCode}}' "$app")
    [[ $code == 0 ]] || { printf 'unclean shutdown (exit %s)\n' "$code" >&2; exit 1; }
done
printf 'PASS: two replicas, MCP, HTTP, index, replay, metrics, live grants, revocation, disable, unchanged history\n'
