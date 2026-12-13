// Execute the actual github-script bodies against a fake GitHub API and real files.
// actionlint validates the surrounding YAML; these tests exercise publication behavior.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');

const workflow = fs.readFileSync(path.join(__dirname, '../.github/workflows/TagReleaseBuildPush.yaml'), 'utf8');
function scriptFor(stepID) {
  const lines = workflow.split('\n');
  const step = lines.findIndex(line => line.trim() === `id: ${stepID}`);
  assert.ok(step >= 0, `Missing step ${stepID}`);
  const start = lines.findIndex((line, i) => i > step && line.trim() === 'script: |');
  assert.ok(start >= 0, `Missing script for ${stepID}`);
  const indent = lines[start].search(/\S/) + 2;
  let end = start + 1;
  while (end < lines.length && (!lines[end].trim() || lines[end].search(/\S/) >= indent)) end++;
  const source = lines.slice(start + 1, end).map(line => line.slice(indent)).join('\n');
  return new (Object.getPrototypeOf(async function () {}).constructor)(
    'github', 'context', 'core', 'require', 'process', 'Date', source);
}
const tagScript = scriptFor('version');
const publishScript = scriptFor('publish');
const sha = '1234567890abcdef1234567890abcdef12345678';
const createdAt = '2026-11-22T00:00:00Z';
const tag = 'v_123456.6b023080';
const releaseName = 'v_123456.20261122';
const binaries = ['gosync-darwin-amd64', 'gosync-darwin-arm64', 'gosync-linux-amd64',
  'gosync-linux-arm64', 'gosync-windows-amd64.exe', 'gosync-windows-arm64.exe'];
const desktop = ['gosync-desktop-linux-amd64.deb', 'gosync-desktop-linux-arm64.deb',
  'gosync-desktop-darwin-amd64.zip', 'gosync-desktop-darwin-arm64.zip'];
const names = [...binaries, ...desktop, ...desktop.map(name => `${name}.sha256`), 'SHA256SUMS'].sort();
const missing = () => Object.assign(new Error('Not found'), {status: 404});

test('release triggers cover only pushes to main and manual recovery', () => {
  assert.match(workflow, /\non:\n  push:\n    branches: \[main\]\n  workflow_dispatch:\n\n/);
  assert.doesNotMatch(workflow, /pull_request|merged_at|merge_commit_sha/);
  assert.match(workflow, /if: github.ref == 'refs\/heads\/main' .* !github.event.deleted/);
  assert.match(workflow, /group: main-release-\$\{\{ github.sha \}\}/);
  assert.match(workflow, /needs: \[tag, build, desktop\]/);
  assert.equal((workflow.match(/contents: write/g) || []).length, 2);
  assert.equal((workflow.match(/persist-credentials: false/g) || []).length, 2);
});

test('CLI and native builds receive the exact tagged main commit', () => {
  for (const name of ['Build all six platform binaries', 'Native desktop tests and build']) {
    const step = workflow.split(`- name: ${name}\n`)[1]?.split('\n      - ')[0];
    assert.ok(step, `missing ${name}`);
    assert.match(step, /GOSYNC_RELEASE_TAG: \$\{\{ needs\.tag\.outputs\.tag \}\}/);
    assert.match(step, /GOSYNC_RELEASE_COMMIT: \$\{\{ needs\.tag\.outputs\.sha \}\}/);
  }
  assert.equal((workflow.match(/ref: \$\{\{ needs\.tag\.outputs\.sha \}\}\n\s+fetch-depth: 0/g) || []).length, 2,
    'both exact-commit build checkouts must fetch tag targets and complete revision counts');
});

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'gosync-release-test-'));
  t.after(() => fs.rmSync(root, {recursive: true, force: true}));
  fs.mkdirSync(path.join(root, 'dist'));
  const file = name => path.join(root, 'dist', name);
  const checksums = binaries.map(name => {
    const data = Buffer.from(`fixture executable ${name}\n`);
    fs.writeFileSync(file(name), data);
    return `${crypto.createHash('sha256').update(data).digest('hex')}  ${name}\n`;
  }).join('');
  fs.writeFileSync(file('SHA256SUMS'), checksums);
  for (const name of desktop) {
    const data = Buffer.from(`native package ${name}\n`);
    fs.writeFileSync(file(name), data);
    fs.writeFileSync(file(`${name}.sha256`), `${crypto.createHash('sha256').update(data).digest('hex')}  ${name}\n`);
  }
  const context = {repo: {owner: 'example', repo: 'gosync'}, eventName: 'push', sha, runId: 123,
    ref: 'refs/heads/main', payload: {ref: 'refs/heads/main', deleted: false, after: sha}};
  const outputs = {};
  const changes = [];
  const state = {refs: [], release: undefined, assets: [], otherReleases: [], uploadFailure: undefined,
    run: {head_sha: sha, head_branch: 'main', created_at: createdAt},
    now: Date.parse('2026-11-22T00:10:00Z')};
  class Clock extends Date {
    constructor(...args) { super(...(args.length ? args : [state.now])); }
    static now() { return state.now; }
  }
  const github = {rest: {actions: {
    async getWorkflowRun(args) {
      assert.equal(args.run_id, context.runId);
      return {data: state.run};
    },
  }, git: {
    async listMatchingRefs(args) {
      assert.equal(args.ref, 'tags/v_' + sha.slice(0, 6) + '.');
      return {data: state.refs.filter(r => r.ref.startsWith('refs/' + args.ref))};
    },
    async getRef(args) {
      const ref = state.refs.find(r => r.ref === 'refs/' + args.ref);
      if (!ref) throw missing();
      return {data: ref};
    },
    async createRef(args) {
      assert.ok(!state.refs.some(r => r.ref === args.ref));
      changes.push(['tag', args]);
      const ref = {ref: args.ref, object: {type: 'commit', sha: args.sha}};
      state.refs.push(ref);
      return {data: ref};
    },
  }, repos: {
    async getReleaseByTag() {
      // Exercise the documented published-release lookup: drafts require listing.
      if (!state.release || state.release.draft) throw missing();
      return {data: state.release};
    },
    async listReleases() { return {data: [...(state.release ? [state.release] : []), ...state.otherReleases]}; },
    async createRelease(args) {
      changes.push(['create', args]);
      state.release = {...args, id: 7, html_url: `https://example.test/releases/${tag}`};
      return {data: state.release};
    },
    async listReleaseAssets() { return {data: [...state.assets]}; },
    async deleteReleaseAsset(args) {
      changes.push(['delete', args]);
      state.assets = state.assets.filter(asset => asset.id !== args.asset_id);
    },
    async uploadReleaseAsset(args) {
      if (args.name === state.uploadFailure) throw new Error('Simulated interrupted upload');
      changes.push(['upload', args]);
      state.assets.push({name: args.name, id: changes.length, state: 'uploaded', size: args.data.length});
      return {data: state.assets.at(-1)};
    },
    async updateRelease(args) {
      assert.deepEqual(state.assets.map(asset => asset.name).sort(), names);
      changes.push(['publish', args]);
      Object.assign(state.release, args);
      return {data: state.release};
    },
  }}, async paginate(method, args) { return (await method(args)).data; }};
  const core = {setOutput(name, value) { outputs[name] = value; }, notice() {}};
  const localRequire = name => name === 'node:fs' ? {
    readdirSync: directory => fs.readdirSync(path.join(root, directory)),
    lstatSync: filename => fs.lstatSync(path.join(root, filename)),
    readFileSync: filename => fs.readFileSync(path.join(root, filename)),
  } : require(name);
  const environment = {env: {RELEASE_TAG: tag, RELEASE_SHA: sha}};
  return {context, outputs, changes, state, file, checksums, environment, github,
    tag: () => tagScript(github, context, core, localRequire, environment, Clock),
    publish: () => publishScript(github, context, core, localRequire, environment, Clock)};
}

test('a push tags the exact head once, independent of the checkout or runner clock', async t => {
  const f = fixture(t);
  f.context.payload.before = 'a'.repeat(40);
  f.context.payload.head_commit = {id: sha, timestamp: '2021-01-01T01:01:01Z'};
  await f.tag();
  assert.deepEqual(f.outputs, {tag, sha});
  assert.equal(f.changes[0][1].sha, sha);
  assert.equal(f.changes[0][1].ref, 'refs/tags/' + tag);
  f.state.now = Date.parse('2026-12-15T12:34:56Z');
  await f.tag();
  assert.equal(f.changes.length, 1, 'rerun must reuse the same tag');
});

test('manual main recovery works without a push payload and reuses the tagged SHA', async t => {
  const f = fixture(t);
  f.context.eventName = 'workflow_dispatch';
  f.context.payload = {ref: 'main'};
  await f.tag();
  await f.publish();
  assert.deepEqual(f.outputs, {tag, sha});
  const mutations = f.changes.length;
  f.context.runId++;
  f.state.run.created_at = '2026-12-16T10:00:00Z';
  await f.tag();
  assert.deepEqual(f.outputs, {tag, sha});
  await f.publish();
  assert.equal(f.changes.length, mutations);
});

test('other branches, tag refs, PRs, deletions and invalid SHAs cannot tag or publish', async t => {
  for (const change of [
    {ref: 'refs/heads/other'}, {ref: 'refs/tags/main'}, {ref: 'refs/heads/Main'},
    {eventName: 'workflow_dispatch', ref: 'refs/heads/dev'},
    {eventName: 'workflow_dispatch', ref: 'refs/tags/main'},
    {eventName: 'pull_request_target'}, {eventName: 'pull_request'}, {eventName: 'schedule'},
    {payload: {deleted: true}}, {payload: {ref: 'refs/heads/other'}},
    {payload: {after: 'a'.repeat(40)}}, {sha: 'main', payload: {after: 'main'}},
    {sha: '0'.repeat(40), payload: {after: '0'.repeat(40)}},
  ]) {
    const f = fixture(t);
    const payload = {...f.context.payload, ...change.payload};
    Object.assign(f.context, change, {payload});
    await assert.rejects(f.tag(), /Expected a main push/);
    await assert.rejects(f.publish(), /tagged main commit/);
    assert.deepEqual(f.changes, []);
  }
});

test('mismatched or malformed run metadata fails closed', async t => {
  for (const change of [{head_sha: 'a'.repeat(40)}, {head_branch: 'other'},
    {created_at: undefined}, {created_at: null}, {created_at: 'not a timestamp'},
    {created_at: 1795305600}, {created_at: '1969-12-31T23:59:59Z'}]) {
    const f = fixture(t);
    Object.assign(f.state.run, change);
    await assert.rejects(f.tag(), /Invalid main workflow run identity/);
    assert.equal(f.changes.length, 0);
  }
});

test('hex timestamps and UTC release dates stay correct across midnight', async t => {
  for (const [time, version, name] of [
    ['2026-11-21T23:59:59Z', 'v_123456.6b02307f', 'v_123456.20261121'],
    ['2026-11-22T00:00:01Z', 'v_123456.6b023081', 'v_123456.20261122'],
  ]) {
    const f = fixture(t);
    f.state.run.created_at = time;
    f.state.now = Date.parse('2030-01-01T12:00:00Z');
    await f.tag();
    assert.equal(f.outputs.tag, version);
    f.environment.env.RELEASE_TAG = version;
    await f.publish();
    const creation = f.changes.find(([action]) => action === 'create')[1];
    assert.equal(creation.tag_name, version);
    assert.equal(creation.name, name);
  }
});

test('publication requires the right SHA, tag format and exact tag target', async t => {
  for (const override of [
    {RELEASE_SHA: 'f'.repeat(40)}, {RELEASE_TAG: 'merge-42-1234567890ab'},
    {RELEASE_TAG: 'v_123456.6b023081'}, {RELEASE_TAG: 'v_eeeeee.6b023080'},
  ]) {
    const f = fixture(t);
    await f.tag();
    Object.assign(f.environment.env, override);
    await assert.rejects(f.publish(), /tagged main commit|Not found/);
    assert.deepEqual(f.changes.map(([action]) => action), ['tag']);
  }
});

test('short-prefix collisions do not select a different commit or an ambiguous tag', async t => {
  const f = fixture(t);
  f.state.refs.push({ref: 'refs/tags/v_123456.6a', object: {type: 'commit', sha: '123456' + 'f'.repeat(34)}});
  await f.tag();
  assert.deepEqual(f.outputs, {tag, sha});
  f.state.refs.push({ref: 'refs/tags/v_123456.6b', object: {type: 'commit', sha}});
  await assert.rejects(f.tag(), /Multiple release tags/);
  assert.equal(f.changes.length, 1);
});

test('existing tags are never moved, even after a failed or repeated run', async t => {
  const f = fixture(t);
  f.state.refs.push({ref: 'refs/tags/' + tag, object: {type: 'commit', sha: 'f'.repeat(40)}});
  await assert.rejects(f.tag(), /Refusing to move/);
  await assert.rejects(f.publish(), /no longer points/);
  assert.equal(f.changes.length, 0);
});

test('API permission failures are surfaced instead of treated as missing tags', async t => {
  const f = fixture(t);
  f.github.rest.git.listMatchingRefs = async () => { throw Object.assign(new Error('Forbidden'), {status: 403}); };
  await assert.rejects(f.tag(), /Forbidden/);
  assert.equal(f.changes.length, 0);
});

test('all CLI and native desktop downloads verify before publication', async t => {
  const f = fixture(t);
  await f.tag();
  await f.publish();
  const creation = f.changes.find(([action]) => action === 'create')[1];
  assert.equal(creation.tag_name, tag);
  assert.equal(creation.name, releaseName);
  assert.equal(creation.target_commitish, sha);
  assert.equal(creation.draft, true);
  assert.equal(creation.generate_release_notes, true);
  assert.deepEqual(f.changes.filter(([action]) => action === 'upload').map(([, args]) => args.name).sort(), names);
  assert.equal(f.changes.at(-1)[0], 'publish');
  const mutations = f.changes.length;
  await f.publish();
  assert.equal(f.changes.length, mutations, 'published assets must not be overwritten on rerun');
});

test('an interrupted upload stays a draft and a rerun completes it', async t => {
  const f = fixture(t);
  await f.tag();
  f.state.uploadFailure = binaries[2];
  await assert.rejects(f.publish(), /interrupted upload/);
  assert.equal(f.state.release.draft, true);
  assert.ok(f.state.assets.length > 0);
  assert.ok(!f.changes.some(([action]) => action === 'publish'));
  f.state.uploadFailure = undefined;
  f.context.eventName = 'workflow_dispatch';
  f.context.payload = {};
  f.context.runId++;
  f.state.run.created_at = '2026-12-16T10:00:00Z';
  await f.tag();
  assert.deepEqual(f.outputs, {tag, sha});
  await f.publish();
  assert.equal(f.state.release.draft, false);
  assert.deepEqual(f.state.assets.map(asset => asset.name).sort(), names);
});

test('corrupt, missing, extra, and non-regular downloads cannot create a release', async t => {
  const mutations = [
    f => fs.appendFileSync(f.file(binaries[0]), 'corrupted'),
    f => fs.unlinkSync(f.file(binaries[1])),
    f => fs.unlinkSync(f.file(desktop[0])),
    f => fs.appendFileSync(f.file(desktop[1]), 'corrupt native package'),
    f => fs.writeFileSync(f.file(`${desktop[2]}.sha256`), 'bad checksum'),
    f => fs.writeFileSync(f.file('unexpected.sh'), 'bad'),
    f => { fs.unlinkSync(f.file(binaries[0])); fs.symlinkSync(f.file(binaries[1]), f.file(binaries[0])); },
    f => fs.writeFileSync(f.file(binaries[0]), ''),
    f => fs.appendFileSync(f.file('SHA256SUMS'), f.checksums.split('\n')[0] + '\n'),
    f => fs.writeFileSync(f.file('SHA256SUMS'), `${'a'.repeat(64)}  ../../private\n`),
  ];
  for (const mutate of mutations) {
    const f = fixture(t);
    await f.tag();
    mutate(f);
    await assert.rejects(f.publish(), /Checksum mismatch|all six|regular file|Empty release|checksum entry/);
    assert.deepEqual(f.changes.map(([action]) => action), ['tag']);
  }
});

test('incomplete public releases and unexpected draft assets are left untouched', async t => {
  for (const draft of [true, false]) {
    const f = fixture(t);
    await f.tag();
    f.state.release = {id: 7, tag_name: tag, draft};
    f.state.assets = [{id: 10, name: 'unexpected', state: 'uploaded', size: 12}];
    await assert.rejects(f.publish(), /incomplete|unexpected assets/);
    assert.deepEqual(f.changes.map(([action]) => action), ['tag']);
  }
});


test('latest release follows release timestamps even when older builds finish later', async t => {
  for (const newer of [false, true]) {
    const f = fixture(t);
    f.state.otherReleases = [{tag_name: newer ? 'v_eeeeee.6b023081' : 'v_ffffff.6b02307f',
      draft: false, prerelease: false,
      assets: names.map(name => ({name, state: 'uploaded', size: 100}))}];
    await f.tag();
    await f.publish();
    assert.equal(f.changes.at(-1)[1].make_latest, newer ? 'false' : 'true');
  }
});

test('draft, prerelease, malformed and incomplete newer releases cannot block latest', async t => {
  for (const override of [{draft: true}, {prerelease: true}, {assets: []},
    {tag_name: 'v_bad.6b023090'}, {assets: names.map(name => ({name, state: 'uploaded', size: 0}))}]) {
    const f = fixture(t);
    f.state.otherReleases = [{tag_name: 'v_eeeeee.6b023090', draft: false, prerelease: false,
      assets: names.map(name => ({name, state: 'uploaded', size: 100})), ...override}];
    await f.tag();
    await f.publish();
    assert.equal(f.changes.at(-1)[1].make_latest, 'true');
  }
});
