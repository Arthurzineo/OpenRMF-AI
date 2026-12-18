import { readFileSync, existsSync, readdirSync } from 'node:fs';
import { dirname, join, resolve, relative, isAbsolute } from 'node:path';
import { fileURLToPath } from 'node:url';
import assert from 'node:assert/strict';

const root = fileURLToPath(new URL('../', import.meta.url));
const read = path => readFileSync(join(root, path), 'utf8');
const version = read('VERSION').trim();
assert.match(version, /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(?:beta|rc)\.[1-9]\d*)?$/);
const pkg = JSON.parse(read('frontend/package.json'));
const lock = JSON.parse(read('frontend/package-lock.json'));
for (const item of [pkg, lock, lock.packages['']]) assert.equal(item.version, version);
assert.equal(pkg.license, 'Apache-2.0');
assert.ok(read('LICENSE').includes('END OF TERMS AND CONDITIONS'));
assert.equal(read('backend/Dockerfile').match(/^ARG VERSION=(\S+)/m)?.[1], version);
assert.ok(read('CHANGELOG.md').split(/\r?\n/).some(line => line === '## ' + version || line.startsWith('## ' + version + ' ')));
if (process.env.GITHUB_REF_TYPE === 'tag') assert.equal(process.env.GITHUB_REF_NAME, 'v' + version);

const migrations = new Map();
for (const file of readdirSync(join(root, 'backend/migrations')).filter(f => f.endsWith('.sql'))) {
  const match = /^(\d{4})_([a-z0-9_]+)\.(up|down)\.sql$/.exec(file);
  assert.ok(match, 'Unexpected migration: ' + file);
  const [, id, name, direction] = match;
  const entry = migrations.get(+id) ?? { name, directions: new Set() };
  assert.equal(entry.name, name, 'Conflicting migration ' + id);
  entry.directions.add(direction);
  migrations.set(+id, entry);
}
assert.ok(migrations.size > 0);
for (let i = 1; i <= migrations.size; i++) {
  assert.equal(migrations.get(i)?.directions.size, 2, 'Missing migration pair ' + i);
}

const pages = ['README.md','backend/README.md','frontend/README.md','README.pt-BR.md','NOTICE.md','CHANGELOG.md','CONTRIBUTING.md',
  'SECURITY.md','CODE_OF_CONDUCT.md','ROADMAP.md', ...readdirSync(join(root,'docs'))
    .filter(name => name.endsWith('.md') && !name.endsWith('-audit.md') && name !== 'status.md')
    .map(name => 'docs/' + name),
  ...readdirSync(join(root, 'docs/wiki')).filter(name => name.endsWith('.md'))
    .map(name => 'docs/wiki/' + name)];
for (const page of pages) {
  for (const [, href] of read(page).matchAll(/\[[^\]]*\]\(([^)\s]+)\)/g)) {
    if (/^(https?:|mailto:|#)/.test(href)) continue;
    const target = resolve(root, dirname(page), decodeURIComponent(href.split('#')[0]));
    const path = relative(root, target).replaceAll('\\', '/');
    assert.ok(!isAbsolute(path) && !/^(\.\.|phases|\.orca|\.codex|frontend\/exports)(\/|$)/.test(path) &&
      existsSync(target), page + ': invalid public link ' + href);
  }
}
console.log('v' + version + ': ' + migrations.size + ' migration pairs; ' + pages.length + ' documentation files checked.');
