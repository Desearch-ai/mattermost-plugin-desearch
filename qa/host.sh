#!/usr/bin/env bash
# Disposable Mattermost host and offline HTTPS fixture on the Docker context selected by the caller.
set -euo pipefail

prefix="${QA_PREFIX:-desearch-mm-qa}"
port="${QA_PORT:-18334}"
directory="$(cd "$(dirname "$0")" && pwd)"
state="${QA_STATE:-$directory/.state}"
db_image=postgres@sha256:8c9a0a2a8d37c21daffac4f1c40dff2d34fe227630fc503fca842022032661db
fixture_image=python@sha256:a31d63bfd9c92ab9dc519d3dfbe05339786de70d4afa20736a5c0b5690195a5e
host_image=mattermost/mattermost-team-edition@sha256:5e6cef3541a382e5ceec8d5644cc6e9212811d4a5ab715ebcb9e3290d9601f48

case "${1:-}" in
    up)
        # Network creation fails if this QA prefix is already in use.
        docker network create --opt com.docker.network.bridge.enable_ip_masquerade=false "$prefix" >/dev/null
        docker volume create --driver local --opt type=tmpfs --opt device=tmpfs \
            --opt o=uid=2000,gid=2000,mode=0700 "$prefix-secrets" >/dev/null
        mkdir -p "$state"
        chmod 700 "$state"
        state="$(cd "$state" && pwd)"
        openssl req -new -newkey rsa:2048 -nodes -x509 -days 3 \
            -subj /CN=api.desearch.ai -addext subjectAltName=DNS:api.desearch.ai \
            -keyout "$state/fixture.key" -out "$state/fixture.pem" >/dev/null 2>&1
        chmod 600 "$state/fixture.key"
        chmod 644 "$state/fixture.pem"

        # This disposable database has no published ports.
        docker run -d --name "$prefix-db" --network "$prefix" --network-alias db \
            --platform linux/arm64 -e POSTGRES_USER=mattermost -e POSTGRES_DB=mattermost \
            -e POSTGRES_HOST_AUTH_METHOD=trust "$db_image" >/dev/null
        docker run -d --name "$prefix-fixture" --network "$prefix" --network-alias api.desearch.ai \
            --platform linux/arm64 \
            --mount "type=volume,src=$prefix-secrets,dst=/secrets,volume-nocopy" \
            --mount "type=bind,src=$state,dst=/qa,readonly" \
            --mount "type=bind,src=$directory/fixture.py,dst=/fixture.py,readonly" \
            "$fixture_image" python /fixture.py >/dev/null

        for _ in $(seq 1 60); do
            if docker exec "$prefix-db" pg_isready -U mattermost -d mattermost >/dev/null; then
                break
            fi
            sleep 1
        done
        docker run -d --name "$prefix-app" --network "$prefix" --platform linux/amd64 \
            --publish "127.0.0.1:$port:8065" \
            --mount "type=bind,src=$state/fixture.pem,dst=/qa-fixture.pem,readonly" \
            --mount "type=volume,src=$prefix-secrets,dst=/run/secrets,readonly,volume-nocopy" \
            -e SSL_CERT_FILE=/qa-fixture.pem \
            -e MM_SQLSETTINGS_DRIVERNAME=postgres \
            -e 'MM_SQLSETTINGS_DATASOURCE=postgres://mattermost@db:5432/mattermost?sslmode=disable&connect_timeout=10' \
            -e "MM_SERVICESETTINGS_SITEURL=http://127.0.0.1:$port" \
            -e MM_SERVICESETTINGS_ENABLELOCALMODE=true \
            -e MM_SERVICESETTINGS_ENABLESECURITYFIXALERT=false \
            -e MM_ANNOUNCEMENTSETTINGS_ADMINNOTICESENABLED=false \
            -e MM_ANNOUNCEMENTSETTINGS_USERNOTICESENABLED=false \
            -e MM_LOGSETTINGS_ENABLEDIAGNOSTICS=false \
            -e MM_PLUGINSETTINGS_ENABLE=true \
            -e MM_PLUGINSETTINGS_ENABLEUPLOADS=true \
            -e MM_PLUGINSETTINGS_ENABLEMARKETPLACE=false \
            -e MM_PLUGINSETTINGS_AUTOMATICPREPACKAGEDPLUGINS=false \
            -e MM_TEAMSETTINGS_ENABLEOPENSERVER=true \
            -e MM_EMAILSETTINGS_REQUIREEMAILVERIFICATION=false \
            -e MM_LOGSETTINGS_ENABLEFILE=false \
            "$host_image" >/dev/null
        for _ in $(seq 1 120); do
            if curl -fsS "http://127.0.0.1:$port/api/v4/system/ping" 2>/dev/null; then
                echo
                exit 0
            fi
            sleep 1
        done
        echo "Mattermost did not start. Inspect the dedicated app container logs." >&2
        exit 1
        ;;
    down)
        for service in app fixture db; do
            if docker container inspect "$prefix-$service" >/dev/null 2>&1; then
                docker rm -fv "$prefix-$service" >/dev/null
            fi
        done
        if docker network inspect "$prefix" >/dev/null 2>&1; then
            docker network rm "$prefix" >/dev/null
        fi
        if docker volume inspect "$prefix-secrets" >/dev/null 2>&1; then
            docker volume rm "$prefix-secrets" >/dev/null
        fi
        rm -f "$state/fixture.pem" "$state/fixture.key"
        ;;
    *)
        echo "Usage: bash qa/host.sh up|down" >&2
        exit 2
        ;;
esac
