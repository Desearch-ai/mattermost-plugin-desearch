import assert from 'node:assert/strict';
import {execFileSync, spawnSync} from 'node:child_process';
import {createHash, randomUUID, randomBytes} from 'node:crypto';
import {readFile} from 'node:fs/promises';
import {setTimeout as delay} from 'node:timers/promises';

const bundle = process.argv[2];
assert(bundle, 'Pass the installable tarball as the first argument.');
const base = `http://127.0.0.1:${process.env.QA_PORT || 18334}`;
const prefix = process.env.QA_PREFIX || 'desearch-mm-qa';
const pluginID = 'ai.desearch.mattermost.search';
const requesterQuery = 'Mattermost plugin developer workflow';
const canary = randomBytes(32).toString('base64url');

function docker(args, input) {
    return execFileSync('docker', args, {input, maxBuffer: 16 * 1024 * 1024});
}

async function api(path, {method = 'GET', token, body, expect = 200} = {}) {
    const headers = token ? {Authorization: `Bearer ${token}`} : {};
    if (body && !(body instanceof FormData)) {
        headers['Content-Type'] = 'application/json';
        body = JSON.stringify(body);
    }
    const response = await fetch(`${base}/api/v4${path}`, {method, headers, body, signal: AbortSignal.timeout(30_000)});
    const payload = await response.json();
    // Include only the route and Mattermost error ID in diagnostics.
    assert.equal(response.status, expect, `${method} ${path.split('/').slice(0, 2).join('/')} ${payload.id || ''}`);
    return {payload, token: response.headers.get('token')};
}

async function account(label) {
    const email = `${label}@example.invalid`;
    const password = `Qa1!${randomUUID()}`;
    const {payload} = await api('/users', {method: 'POST', expect: 201, body: {email, username: label, password}});
    const {token} = await api('/users/login', {method: 'POST', body: {login_id: email, password}});
    assert.ok(token);
    return {id: payload.id, token};
}

async function socketFor(token) {
    const socket = new WebSocket(base.replace(/^http/, 'ws') + '/api/v4/websocket');
    const messages = [];
    socket.addEventListener('message', ({data}) => messages.push(JSON.parse(data)));
    socket.addEventListener('open', () => socket.send(JSON.stringify({
        seq: 1, action: 'authentication_challenge', data: {token},
    })), {once: true});
    try {
        for (let attempt = 0; attempt < 100; attempt++) {
            if (messages.some((message) => message.event === 'hello')) {
                return {socket, messages};
            }
            await delay(50);
        }
        throw new Error('Mattermost WebSocket did not authenticate.');
    } catch (error) {
        socket.close();
        throw error;
    }
}

function postMessages(events, event) {
    return events.filter((message) => message.event === event).map((message) => JSON.parse(message.data.post).message);
}

function logs(service) {
    const {stdout, stderr, status} = spawnSync('docker', ['logs', `${prefix}-${service}`], {maxBuffer: 16 * 1024 * 1024});
    assert.equal(status, 0, 'Could not capture isolated container logs.');
    return Buffer.concat([stdout, stderr]).toString();
}

function fixtureCount() {
    return logs('fixture').split('\n').filter((line) => line.startsWith('PASS fixture POST')).length;
}

const admin = await account('qa-admin');
const requester = await account('qa-requester');
const observer = await account('qa-observer');
const {payload: team} = await api('/teams', {
    method: 'POST', token: admin.token, expect: 201,
    body: {name: 'search-qa', display_name: 'Search QA', type: 'O', allow_open_invite: true},
});
for (const user of [requester, observer]) {
    await api(`/teams/${team.id}/members`, {method: 'POST', token: admin.token, expect: 201, body: {
        team_id: team.id, user_id: user.id,
    }});
}
const {payload: channel} = await api(`/teams/${team.id}/channels/name/town-square`, {token: requester.token});
const {payload: other} = await api(`/teams/${team.id}/channels/name/off-topic`, {token: requester.token});
const install = new FormData();
install.set('plugin', new Blob([await readFile(bundle)], {type: 'application/gzip'}), bundle.split('/').at(-1));
const {payload: manifest} = await api('/plugins', {method: 'POST', token: admin.token, expect: 201, body: install});
assert.equal(manifest.id, pluginID);
assert.equal(manifest.version, '0.1.0');
await api(`/plugins/${pluginID}/enable`, {method: 'POST', token: admin.token});
const {payload: installed} = await api('/plugins', {token: admin.token});
assert.ok(installed.active.some((item) => item.id === pluginID && item.version === manifest.version));
console.log('PASS exact tarball uploaded, installed and active on the clean Mattermost host');

async function command(query, expectedText, {channelID = channel.id, status = 200} = {}) {
    const {payload} = await api('/commands/execute', {
        method: 'POST', token: requester.token, expect: status,
        body: {channel_id: channelID, team_id: team.id, command: `/desearch ${query}`},
    });
    if (status === 200) {
        assert.equal(payload.response_type, 'ephemeral');
        assert.equal(payload.text.includes(canary), false, 'The visible response contains the canary.');
        assert.ok(payload.text.includes(expectedText), `Expected message containing ${expectedText}`);
        return payload.text;
    }
    assert.equal(payload.id, expectedText);
}

await command(requesterQuery, 'disabled in this channel');
await api('/config/patch', {method: 'PUT', token: admin.token, body: {
    PluginSettings: {Plugins: {[pluginID]: {AllowedChannelIDs: channel.id}}},
}});
await command(requesterQuery, 'needs an API key');
await command('', 'Enter a web search query');
await command('x'.repeat(501), '500 characters or fewer');
await command(requesterQuery, 'disabled in this channel', {channelID: other.id});
assert.equal(fixtureCount(), 0);
console.log('PASS missing configuration, missing credential, denied channel, empty and oversized queries make no request');

// Provision the synthetic key through the writable side of the QA-only tmpfs volume.
docker(['exec', '-i', '-u', '2000:2000', `${prefix}-fixture`, 'sh', '-c',
    'umask 377; cat > /secrets/.new && mv /secrets/.new /secrets/desearch_api_key'], canary);
docker(['exec', '-i', `${prefix}-fixture`, 'sh', '-c', 'cat > /tmp/fixture-authorization.sha256'],
    createHash('sha256').update(canary).digest('hex'));

const caller = await socketFor(requester.token);
const peer = await socketFor(observer.token);
try {
    const result = await command(requesterQuery, 'Desearch web results');
    assert.ok(result.includes('https://docs.mattermost.com/developers/integrate/plugins/developer-workflow'));
    assert.ok(result.includes('self&#45;hosted'));
    assert.ok(result.indexOf('developer workflow') < result.indexOf('manifest reference'));
    const marker = 'Privacy check control post';
    await api('/posts', {
        method: 'POST', token: requester.token, expect: 201, body: {channel_id: channel.id, message: marker},
    });
    for (let attempt = 0; attempt < 100; attempt++) {
        if (postMessages(caller.messages, 'ephemeral_message').includes(result) &&
            postMessages(peer.messages, 'posted').includes(marker)) {
            break;
        }
        await delay(50);
    }
    assert.ok(postMessages(caller.messages, 'ephemeral_message').includes(result));
    assert.ok(postMessages(peer.messages, 'posted').includes(marker));
    assert.ok(!peer.messages.some((message) => JSON.stringify(message).includes('Desearch web results')));
    const {payload: history} = await api(`/channels/${channel.id}/posts`, {token: observer.token});
    assert.ok(Object.values(history.posts).some((post) => post.message === marker));
    assert.ok(!Object.values(history.posts).some((post) => post.message.includes('Desearch web results')));
    console.log('PASS ranked links and highlight sent to requester, peer saw control post only, channel history had no search results');

    await command('fixture empty', 'no web results');
    await command('fixture invalid', 'rejected the API key');
    await command('fixture throttled', 'rate limited');
    await command('fixture malformed', 'unreadable response');
    await command('fixture oversized', 'unreadable response');
    await command('fixture redirect', 'temporarily unavailable');
    await command('fixture timeout', 'timed out');
    const unsafe = await command('fixture unsafe', 'Literal &#91;label&#93; &#60;img&#62; &#64;channel');
    assert.ok(unsafe.includes('https://example.org/a_(b)?x=1&amp;y=2'));
    assert.ok(unsafe.includes('&#33;&#91;image&#93;'));
    for (const rejected of ['javascript:', 'fake@', 'Wrong scheme', 'Leaked key', '<img>', '@channel']) {
        assert.equal(unsafe.includes(rejected), false);
    }
    const recovered = await command(requesterQuery, 'Desearch web results');
    assert.equal(recovered, result);
    assert.equal(fixtureCount(), 10);
    assert.ok(!logs('fixture').includes('UNEXPECTED'));
    console.log('PASS empty, invalid key, throttling, malformed, oversized, refused redirect, timeout, unsafe content and recovery');
    console.log('PASS 10 fixture requests independently matched HTTPS route, exact headers and JSON contract');

    const archiveMembers = execFileSync('tar', ['-xOzf', bundle], {maxBuffer: 64 * 1024 * 1024});
    assert.equal(archiveMembers.includes(canary), false);
    assert.equal(logs('app').includes(canary), false);
    assert.equal(logs('fixture').includes(canary), false);
    console.log('PASS synthetic canary absent from decompressed bundle members, command responses, and app and fixture logs');
} finally {
    caller.socket.close();
    peer.socket.close();
}
