# Desearch for Mattermost

Run `/desearch <query>` in an allowed channel to get ranked web results with source links and matching passages. Mattermost shows the reply only to you.

## Requirements

- A self-hosted Mattermost 12.1.1 server on Linux amd64 and a system administrator who can upload server plugins. This is the tested host baseline.
- A [Desearch API key](https://console.desearch.ai/) with Search credits.
- Outbound HTTPS access from the Mattermost server to `api.desearch.ai`.

## Install and configure

1. On each Mattermost application node, provision the API key as the single line in `/run/secrets/desearch_api_key`. Prefer a secret manager or orchestrator to mount the containing directory read-only. For a local Docker deployment, mount the secret directory at `/run/secrets:ro` in the Mattermost container. Make the file readable only by the Mattermost service account (mode `0400` or `0600`), restrict the containing directory, and exclude it from backups and images. Keep the file out of Mattermost settings, environment variables, and command text.
2. In **System Console > Plugins > Plugin Management**, upload `ai.desearch.mattermost.search-0.1.0.tar.gz` and enable **Desearch**. On managed-by-you installations where upload is disabled, follow [Mattermost's plugin upload instructions](https://docs.mattermost.com/developers/integrate/plugins/developer-setup) and restore your upload policy after installation.
3. In **System Console > Plugins > Desearch**, set **Allowed channel IDs** to the IDs of the channels that should have access, separated by commas or spaces. Save the setting. Find a channel's ID under **View Info** in its channel menu. Anyone with permission to post in an allowed channel can consume the configured account's Search credits. Choose channels with membership you control. Clear the setting to suspend all searches.
4. In an allowed channel, send `/desearch Mattermost plugin developer workflow` and open a result's title to visit the source.

To rotate the key, publish the replacement file on every application node, preferably by atomically replacing it in the mounted directory. The plugin reads it at the start of each search. Verify a search, then revoke the retired key in Desearch Console.

## Usage, pricing and privacy

Use `/desearch <query>` with up to 500 characters. Each explicitly submitted search requests 10 ranked results and displays up to five usable sources. Each request can consume API credits. At the published Search rate of $0.30 per 1,000 results with a 10-result billing minimum, a standard query costs $0.003 USD. Check [Desearch pricing](https://www.desearch.ai/pricing) and [Console](https://console.desearch.ai/) for current rates and account usage.

Each search sends the entered query and search options to Desearch via HTTPS. The request includes the server's API key for authorization. It excludes channel history, user profiles and Mattermost tokens. Avoid confidential text in search queries. See the [Desearch privacy policy](https://www.desearch.ai/privacy).

For help, contact [Desearch Support](https://www.desearch.ai/contact). Share the plugin version, Mattermost version and the displayed error, with credentials and private query text removed.

## Disable or uninstall

In **System Console > Plugins > Plugin Management**, disable **Desearch** to stop the command, or select **Remove** to uninstall it. Remove the mounted secret from every Mattermost application node and revoke the key in Desearch Console if it is dedicated to this installation.

## Build and verify from source

The project uses [Mattermost's official starter](https://github.com/mattermost/mattermost-plugin-starter-template/tree/2935a6c201a354c9a2ae1adaffb0ac4ca3310263) at commit `2935a6c201a354c9a2ae1adaffb0ac4ca3310263`, Go `1.26.10`, and the dependency versions in `go.mod` and `go.sum`. From a clean checkout with Go 1.26.10, Git and Make installed, run:

```sh
export GOTOOLCHAIN=local
go version
go mod verify
make check-style
make test
make dist
tar -tzf dist/ai.desearch.mattermost.search-0.1.0.tar.gz
shasum -a 256 dist/ai.desearch.mattermost.search-0.1.0.tar.gz
```

On an ARM64 Docker host with Linux amd64 emulation, plus OpenSSL, curl, Node 24 and Bash on the host, run the installed-plugin checks with a fresh isolated test stack. Choose your Docker context first. This stack contains the pinned Mattermost 12.1.1 Linux amd64 image, PostgreSQL 16.11, and a Python 3.13.11 TLS fixture. It binds only to loopback. On Apple Silicon, Docker with Rosetta acceleration can run the pinned Linux amd64 image.

```sh
bash qa/host.sh up
node qa/verify.mjs dist/ai.desearch.mattermost.search-0.1.0.tar.gz
bash qa/remove.sh
bash qa/host.sh down
```

The fixture resolves the fixed API hostname on the private Docker network, verifies the request contract and simulates successful and failed searches. A fixture-only run measures Mattermost behavior and does not consume Desearch credits. For the browser check, open `http://127.0.0.1:18334` before running the removal command. Join the **Search QA** team with a local test account, open **Town Square**, and run the example query. The scripts use the default prefix `desearch-mm-qa` and port `18334`. Set `QA_PREFIX` and `QA_PORT` consistently to use your own names and port.
