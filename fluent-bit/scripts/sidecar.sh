#!/usr/bin/env bash
set -euo pipefail

self_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
cmd=${1:-run}

image=${IMAGE:-fluent/fluent-bit:5.2.1}
network=${NETWORK:-obs-net}
opensearch_host=${OPENSEARCH_HOST:-opensearch}
opensearch_port=${OPENSEARCH_PORT:-9200}
index=${INDEX:-app-logs}
app_name=${APP_NAME:-target-app}
host_name=${HOST_NAME:-$(hostname)}
read_from_head=${READ_FROM_HEAD:-false}
print_records=${PRINT_RECORDS:-true}
fresh_tail=${FRESH_TAIL:-false}
detach=${DETACH:-false}

usage() {
    cat >&2 <<'EOF'
usage:
  make run   CONTAINER_ID=<id-or-name> PREFIX='[warning] test failed'
             [PRINT_RECORDS=false] [FRESH_TAIL=true] [DETACH=true]
  make logs  CONTAINER_ID=<id-or-name>
  make stop  CONTAINER_ID=<id-or-name>
  make clean CONTAINER_ID=<id-or-name>

DETACH=true starts the sidecar with docker run -d and returns; follow its
output with make logs, stop it with make stop.
EOF
    exit 2
}

die() {
    echo "fluent-bit: $*" >&2
    exit 1
}

inspect_target() {
    [ -n "${CONTAINER_ID:-}" ] || usage

    local info
    info=$(docker inspect --type container \
        -f '{{.Id}}|{{.State.Running}}|{{.HostConfig.LogConfig.Type}}|{{.LogPath}}' \
        "$CONTAINER_ID" 2>/dev/null) || die "container not found: $CONTAINER_ID"

    IFS='|' read -r id running driver logpath <<<"$info"
    [ -n "$id" ] || die "could not resolve container ID: $CONTAINER_ID"
    [ -n "$logpath" ] || die "container has no Docker log path: $CONTAINER_ID"

    short=${id:0:12}
    name="fluent-bit-${short}"
    data_dir="$self_dir/data/${short}"
    logdir=$(dirname -- "$logpath")
}

require_running_target() {
    [ "$running" = "true" ] || die "container is not running: $CONTAINER_ID"
    [ "$driver" = "json-file" ] || die "container uses logging driver '$driver', expected json-file"
    # Do not test the host path here: the Docker daemon (possibly root) resolves
    # the bind mount, and the invoking user may not have permission to read
    # /var/lib/docker directly.
}

run_sidecar() {
    [ -n "${PREFIX:-}" ] || die "PREFIX is required"
    case "$PREFIX" in
        *$'\n'*|*$'\r'*) die "PREFIX must be a single line" ;;
    esac
    case "$print_records" in
        true|false) ;;
        *) die "PRINT_RECORDS must be true or false" ;;
    esac
    case "$fresh_tail" in
        true|false) ;;
        *) die "FRESH_TAIL must be true or false" ;;
    esac
    case "$detach" in
        true|false) ;;
        *) die "DETACH must be true or false" ;;
    esac

    inspect_target
    require_running_target
    docker network inspect "$network" >/dev/null 2>&1 \
        || die "docker network not found: $network (create it or set NETWORK=...)"

    if docker container inspect "$name" >/dev/null 2>&1; then
        die "sidecar already exists: $name (run: make stop CONTAINER_ID=$CONTAINER_ID)"
    fi

    if [ "$fresh_tail" = true ]; then
        rm -rf -- "$data_dir"
    fi
    mkdir -p -- "$data_dir"

    echo "Fluent Bit sidecar: $name"
    echo "Target container:   $CONTAINER_ID ($short)"
    echo "Input:              tail $logdir/*-json.log (Docker json-file, stdout+stderr)"
    echo "Output:             opensearch $opensearch_host:$opensearch_port index $index-*"
    echo "Prefix:             $PREFIX (literal, case-insensitive)"
    echo "Print records:      $print_records"
    echo "Fresh tail:         $fresh_tail"
    echo "Tail data:          $data_dir"
    echo

    # Probe the endpoint Fluent Bit actually writes to. The compose service name
    # `opensearch` only resolves inside obs-net, so the host-side probe falls
    # back to the published loopback port for that name.
    probe_host=$opensearch_host
    case "$probe_host" in
        opensearch|localhost|127.0.0.1) probe_host=127.0.0.1 ;;
    esac
    probe_url="http://${probe_host}:${opensearch_port}/"

    if command -v curl >/dev/null 2>&1; then
        if [ "$probe_host" != "$opensearch_host" ]; then
            echo "OpenSearch probe:   $probe_url (host-side; container uses http://${opensearch_host}:${opensearch_port})"
        else
            echo "OpenSearch probe:   $probe_url (host-side)"
        fi
        resolved=$(getent hosts "$opensearch_host" 2>/dev/null | awk 'NR==1 {print $1}') || true
        if [ -n "$resolved" ]; then
            echo "OpenSearch DNS:     $opensearch_host -> $resolved"
        fi
        code=$(curl -sS -o /dev/null --max-time 3 -w '%{http_code}' "$probe_url" 2>/dev/null) || true
        if [ -n "$code" ] && [ "$code" != "000" ]; then
            echo "OpenSearch:         reachable from host at $probe_url (HTTP $code)"
        else
            echo "OpenSearch:         NOT reachable from host at $probe_url (continuing; check DNS, port, firewall, TLS)" >&2
        fi
    else
        echo "OpenSearch:         curl not found; skipped probe of $probe_url" >&2
    fi
    echo

    local -a run_args=(
        --name "$name"
        --network "$network"
        --log-driver json-file
        --log-opt max-size=10m
        --log-opt max-file=3
        -e TARGET_CONTAINER_ID="$short"
        -e LOG_PREFIX="$PREFIX"
        -e OPENSEARCH_HOST="$opensearch_host"
        -e OPENSEARCH_PORT="$opensearch_port"
        -e INDEX="$index"
        -e APP_NAME="$app_name"
        -e HOST_NAME="$host_name"
        -e READ_FROM_HEAD="$read_from_head"
        -e PRINT_RECORDS="$print_records"
        -v "$self_dir/conf:/fluent-bit/etc:ro,z"
        -v "$logdir:/var/log/docker:ro,z"
        -v "$data_dir:/fluent-bit/data:rw,z"
        "$image" -c /fluent-bit/etc/fluent-bit.conf
    )

    if [ "$detach" = true ]; then
        # No --rm here: a sidecar that exits on its own keeps its container log
        # readable through `make logs` until make stop/clean removes it.
        docker run -d "${run_args[@]}" >/dev/null
        sleep 1
        state=$(docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null) || true
        [ "$state" = "true" ] \
            || die "sidecar exited right after start (see: make logs CONTAINER_ID=$CONTAINER_ID)"
        echo
        echo "Sidecar running in background: $name"
        echo "Logs:  make logs CONTAINER_ID=$CONTAINER_ID"
        echo "Stop:  make stop CONTAINER_ID=$CONTAINER_ID"
    else
        echo "Press Ctrl-C to stop."
        echo
        exec docker run --rm "${run_args[@]}"
    fi
}

logs_sidecar() {
    inspect_target
    docker container inspect "$name" >/dev/null 2>&1 \
        || die "no sidecar container: $name (start it with: make run CONTAINER_ID=$CONTAINER_ID DETACH=true)"
    exec docker logs -f --tail 200 "$name"
}

stop_sidecar() {
    inspect_target
    if docker container inspect "$name" >/dev/null 2>&1; then
        docker stop "$name" >/dev/null 2>&1 || true
        docker rm "$name" >/dev/null 2>&1 || true
        echo "stopped $name"
    else
        echo "no sidecar container: $name" >&2
        exit 1
    fi
}

clean_sidecar() {
    inspect_target
    if docker container inspect "$name" >/dev/null 2>&1; then
        docker stop "$name" >/dev/null 2>&1 || true
        docker rm "$name" >/dev/null 2>&1 || true
        echo "stopped $name"
    fi
    if [ -d "$data_dir" ]; then
        rm -rf -- "$data_dir"
        echo "removed $data_dir"
    fi
}

case "$cmd" in
    run)   run_sidecar ;;
    logs)  logs_sidecar ;;
    stop)  stop_sidecar ;;
    clean) clean_sidecar ;;
    *)     usage ;;
esac
