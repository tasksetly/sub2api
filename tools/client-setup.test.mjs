import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import {
  applyChanges, backupsFor, codexProfile, configuredFiles, dshEnv, dshPatch, gatewayRoot,
  readConfig, restoreFiles, workbuddyModels, writeConfig
} from '../frontend/public/docs/client-setup/client-setup.mjs'

const SOURCE = fileURLToPath(new URL('../frontend/public/docs/client-setup/client-setup.mjs', import.meta.url))
const ROOT = 'https://gateway.example/prefix'
const KEY = 'sk-placeholder-only'
const MODEL = 'test-model-1'
const PROVIDER = 'tasksetly-quick-setup'
const keyRef = 'TASKSETLY_QUICK_SETUP_API_KEY'
const config = (text, mode = 0o600) => ({ data: Buffer.from(text), mode })
const parsed = (file) => JSON.parse(file.data.toString())

function temp(t) {
  const folder = mkdtempSync(join(tmpdir(), 'tasksetly-tests-'))
  t.after(() => rmSync(folder, { recursive: true, force: true }))
  return folder
}

function prepare(client, initial) {
  const before = new Map(Object.entries(initial).map(([path, text]) => [path, config(text)]))
  return configuredFiles(client, [...before.keys()], before, ROOT, KEY, MODEL)
}

test('gateway variants keep the prefix and normalize a versioned endpoint only once', () => {
  for (const suffix of ['', '/', '/v1', '/v1/chat/completions/', '/v1/messages', '/v1/responses']) {
    assert.equal(gatewayRoot(ROOT + suffix), ROOT)
  }
  for (const bad of ['gateway.example', 'https:///path', 'file:///tmp/x', 'https://@example.com', 'https://user:pass@example.com', ROOT + '?token=x']) {
    assert.throws(() => gatewayRoot(bad), /网关地址|查询参数/)
  }
})

test('Codex only writes a managed profile and never replaces an unowned profile', (t) => {
  const folder = temp(t)
  const original = join(folder, 'config.toml')
  const profile = join(folder, 'tasksetly.config.toml')
  const backupDir = join(folder, 'backups')
  const old = config('# original\r\n[model_providers.other]\r\nname = "Other"\r\n')
  writeConfig(original, old)
  const before = new Map([[profile, null]])
  const desired = configuredFiles('codex', [profile], before, ROOT, KEY, MODEL)
  const text = desired.get(profile).data.toString()
  assert.match(text, /\[model_providers\.tasksetly-profile\]/)
  assert.ok(text.includes(`base_url = "${ROOT}/v1"`))
  assert.equal(codexProfile(text, ROOT + '/v1', KEY, MODEL), text)
  assert.throws(() => codexProfile('model = "unowned"\n', ROOT + '/v1', KEY, MODEL), /已有同名/)
  applyChanges(backupDir, before, desired, 'apply')
  assert.deepEqual(readConfig(original), old)
  const [backup] = backupsFor(backupDir)
  assert.deepEqual([...restoreFiles(backup, [profile])], [[profile, null]])
})

test('Claude keeps permissions and writes an Anthropic Messages gateway without /v1', () => {
  const result = prepare('claude', {
    'settings.json': '{"permissions":{"deny":["Read(.env)"]},"env":{"ANTHROPIC_API_KEY":"previous","UNRELATED":"keep"}}'
  })
  const after = parsed(result.get('settings.json'))
  assert.deepEqual(after.permissions, { deny: ['Read(.env)'] })
  assert.equal(after.env.ANTHROPIC_BASE_URL, ROOT)
  assert.equal(after.env.ANTHROPIC_AUTH_TOKEN, KEY)
  assert.equal(after.env.UNRELATED, 'keep')
  assert.equal(Object.hasOwn(after.env, 'ANTHROPIC_API_KEY'), false)
})

test('Pi keeps unrelated providers and credentials', () => {
  const result = prepare('pi', {
    'models.json': '{"providers":{"other":{"baseUrl":"https://example.com/v1"}}}',
    'auth.json': '{"other":{"type":"api_key","key":"placeholder"}}',
    'settings.json': '{"theme":"dark"}'
  })
  assert.ok(parsed(result.get('models.json')).providers.other)
  assert.ok(parsed(result.get('auth.json')).other)
  assert.equal(parsed(result.get('auth.json'))[PROVIDER].key, KEY)
  assert.deepEqual(parsed(result.get('settings.json')), { theme: 'dark', defaultProvider: PROVIDER, defaultModel: MODEL })
})

test('dsh preserves the existing YAML and adds a single managed provider with a credential reference', () => {
  const original = '# original\n- id: existing\n  config:\n    value: keep\n'
  const text = dshPatch(original, ROOT + '/v1', MODEL)
  assert.ok(text.startsWith(original))
  assert.equal(text, dshPatch(text, ROOT + '/v1', MODEL))
  assert.match(text, /'@deepseek-ai\/dsh-llm-pi-ai\/provider'/)
  assert.ok(text.includes(keyRef))
  assert.ok(!text.includes(KEY))
  assert.ok(dshEnv('UNRELATED=keep\n', KEY).includes(`${keyRef}=${KEY}`))
  assert.throws(() => dshEnv(`${keyRef}=existing\n`, KEY), /同名/)
  assert.throws(() => dshPatch('providers: {}\n', ROOT + '/v1', MODEL), /YAML/)
})

test('WorkBuddy keeps unrelated models and deduplicates the selected model', () => {
  const original = { id: 'unrelated', vendor: 'Other' }
  const settings = { models: [original], availableModels: ['unrelated'], custom: true }
  workbuddyModels(settings, ROOT + '/v1', KEY, MODEL)
  workbuddyModels(settings, ROOT + '/v1', KEY, MODEL)
  assert.deepEqual(settings.models[0], original)
  assert.equal(settings.custom, true)
  assert.deepEqual(settings.availableModels, ['unrelated', MODEL])
  assert.equal(settings.models[1].url, ROOT + '/v1/chat/completions')
})

test('bad configuration is rejected without disclosing its contents', () => {
  const examples = [`{ invalid ${KEY}`, '{"env":{},"env":{}}', '{"env":{},"\\u0065nv":{}}', '{"n":9007199254740997}']
  for (const text of examples) {
    assert.throws(() => prepare('claude', { 'settings.json': text }), (error) => !error.message.includes(KEY))
  }
  assert.doesNotThrow(() => prepare('claude', { 'settings.json': '{"env":{"X":"escaped \\\"{prop}\\\": ok"}}' }))
})

test('restore recovers original bytes and mode, deletes created files, and saves undo history', (t) => {
  const root = temp(t)
  const original = join(root, 'existing')
  const created = join(root, 'created')
  const backups = join(root, 'backups')
  const old = config('original contents\r\n', process.platform === 'win32' ? 0o600 : 0o640)
  writeConfig(original, old)
  const desired = new Map([[original, config('updated')], [created, config('new')]])
  applyChanges(backups, new Map([[original, old], [created, null]]), desired, 'apply')
  const [backup] = backupsFor(backups)
  applyChanges(backups, desired, restoreFiles(backup, [original, created]), 'restore')
  assert.deepEqual(readConfig(original), old)
  assert.equal(readConfig(created), null)
  assert.equal(backupsFor(backups).length, 2)
  assert.throws(() => restoreFiles(backup, []), /路径不一致/)
})

test('legacy Python manifest and backup ID can be listed and restored', (t) => {
  const root = temp(t)
  const target = join(root, 'config.toml')
  const legacy = join(root, '20261228T221234123456Z-abcd_123')
  mkdirSync(legacy)
  writeFileSync(join(legacy, 'manifest.json'), JSON.stringify({ action: 'apply', files: [{ path: target, mode: 0o600 }] }))
  writeFileSync(join(legacy, '0.bak'), 'legacy config')
  assert.deepEqual(backupsFor(root), [legacy])
  assert.deepEqual([...restoreFiles(legacy, [target])], [[target, config('legacy config')]])
})

test('partial write is rolled back and retains the backup', (t) => {
  const root = temp(t)
  const first = join(root, 'first')
  const locked = join(root, 'locked')
  const backups = join(root, 'backups')
  assert.throws(() => applyChanges(backups, new Map([[first, null], [locked, null]]),
    new Map([[first, config('one')], [locked, config('two')]]), 'apply', (path, value) => {
      if (path === locked) throw new Error('simulated lock')
      writeConfig(path, value)
    }), /simulated lock/)
  assert.equal(readConfig(first), null)
  assert.equal(backupsFor(backups).length, 1)
})

test('CLI help works without TTY and command errors never echo an accidental key', () => {
  const help = spawnSync(process.execPath, [SOURCE, '--help'], { encoding: 'utf8' })
  assert.equal(help.status, 0)
  assert.match(help.stdout, /https:\/\/z\.tasksetly\.com/)
  const error = spawnSync(process.execPath, [SOURCE, 'apply', 'codex', '--key', KEY], { encoding: 'utf8' })
  assert.equal(error.status, 1)
  assert.ok(!`${error.stdout}${error.stderr}`.includes(KEY))
})
