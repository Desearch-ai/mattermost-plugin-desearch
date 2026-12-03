#!/usr/bin/env bash
set -euo pipefail
prefix="${QA_PREFIX:-desearch-mm-qa}"
container="$prefix-app"
plugin=ai.desearch.mattermost.search
mmctl() {
    docker exec "$container" /mattermost/bin/mmctl --local plugin "$@"
}

mmctl disable "$plugin"
disabled="$(mmctl list)"
printf '%s\n' "$disabled" | awk -v id="$plugin" '
    /Listing disabled plugins/ { inactive=1; next }
    inactive && index($0, id) { found=1 }
    END { exit !found }
'
mmctl delete "$plugin"
remaining="$(mmctl list)"
if printf '%s\n' "$remaining" | grep -Fq "$plugin"; then
    echo "Plugin is still installed" >&2
    exit 1
fi
echo "PASS disabled plugin moved to inactive and was removed from the host"
