import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'
import { PassThrough } from 'node:stream'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import {
  applyChanges, backupsFor, configPaths, configuredFiles, createPrompts, deleteBackup, dshEnv, gatewayRoot,
  listGatewayModels, pickModel, readConfig, restoreFiles, writeConfig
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

function prepare(client, initial, effort) {
  const before = new Map(Object.entries(initial).map(([path, text]) => [path, config(text)]))
  return configuredFiles(client, [...before.keys()], before, ROOT, KEY, MODEL, effort)
}

test('gateway variants keep the prefix and normalize a versioned endpoint only once', () => {
  for (const suffix of ['', '/', '/v1', '/v1/chat/completions/', '/v1/messages', '/v1/responses', '/v1/models']) {
    assert.equal(gatewayRoot(ROOT + suffix), ROOT)
  }
  for (const bad of ['gateway.example', 'https:///path', 'file:///tmp/x', 'https://@example.com', 'https://user:pass@example.com', ROOT + '?token=x']) {
    assert.throws(() => gatewayRoot(bad), /网关地址|查询参数/)
  }
})

test('gateway fetches the key-scoped catalog, keeps server order, and drops unsafe or duplicate IDs', async () => {
  const result = await listGatewayModels(ROOT, KEY, { request: async (url, init) => {
    assert.equal(url, ROOT + '/v1/models')
    assert.equal(init.method, 'GET')
    assert.equal(init.headers.Authorization, `Bearer ${KEY}`)
    assert.equal(init.redirect, 'manual')
    assert.ok(init.signal instanceof AbortSignal)
    return Response.json({ data: [
      { id: 'model/z' }, { id: 'model/a' }, { id: 'model/z' }, {}, null,
      { id: 'bad\u001bId' }, { id: 'bad\u202eId' }, { id: 'with space' }, { id: `echo-${KEY}` }
    ] })
  } })
  assert.deepEqual(result, ['model/z', 'model/a'])
})

test('catalog failures do not leak the response body, follow redirects, or fall back to guessed models', async () => {
  let redirects = 0
  await assert.rejects(listGatewayModels(ROOT, KEY, { request: async () => {
    redirects++
    return new Response(null, { status: 302, headers: { Location: 'https://different.example/models' } })
  } }), /重定向/)
  assert.equal(redirects, 1)
  await assert.rejects(listGatewayModels(ROOT, KEY, { request: async () => new Response(KEY, { status: 401 }) }),
    (error) => /401/.test(error.message) && !error.message.includes(KEY))
  await assert.rejects(listGatewayModels(ROOT, KEY, { request: async () => new Response(KEY) }),
    (error) => /不是有效的 JSON/.test(error.message) && !error.message.includes(KEY))
  await assert.rejects(listGatewayModels(ROOT, KEY, { request: async () => Response.json({ data: [] }) }), /没有可选模型/)
  await assert.rejects(listGatewayModels(ROOT, KEY, {
    request: async () => new Response(Buffer.alloc(2 * 1024 * 1024 + 1))
  }), /响应过大/)
})

function fakeTerminal() {
  const input = new PassThrough()
  input.isTTY = true
  input.isRaw = false
  const rawModes = []
  input.setRawMode = (enabled) => {
    rawModes.push(enabled)
    input.isRaw = enabled
  }
  const screen = []
  const output = {
    isTTY: true, rows: 6, columns: 80,
    write(text, callback) {
      screen.push(String(text))
      callback?.()
      return true
    },
    moveCursor() {}, cursorTo() {}, clearScreenDown() {}, clearLine() {}
  }
  return { input, output, screen, rawModes }
}

function startModelAndReasoning(prompts, input) {
  const modelChosen = Promise.withResolvers()
  const selection = prompts.selectModelAndReasoning(['first', MODEL], modelChosen.resolve)
  input.write('\x1b[B\r\n')
  return { selection, modelChosen: modelChosen.promise }
}

test('API Key shows only stars while editing and a masked preview after Enter', async (t) => {
  const { input, output, screen } = fakeTerminal()
  const prompts = createPrompts({ input, output })
  t.after(prompts.close)
  const result = prompts.secret()
  input.write(KEY + 'x')
  await Promise.resolve()
  const editing = screen.join('')
  assert.ok(editing.includes(`已输入 ${KEY.length + 1} 位`))
  assert.ok(editing.includes('*'.repeat(KEY.length + 1)))
  assert.ok(!editing.includes(KEY.slice(0, 4)))
  assert.ok(!editing.includes(KEY.slice(-4)))
  input.write('\x7f\r')
  assert.equal(await result, KEY)
  const transcript = screen.join('')
  assert.ok(transcript.includes(`${KEY.slice(0, 4)}********${KEY.slice(-4)}`))
  assert.ok(!transcript.includes(KEY))
})

test('short API Keys remain fully masked after Enter', async (t) => {
  const { input, output, screen } = fakeTerminal()
  const prompts = createPrompts({ input, output })
  t.after(prompts.close)
  const result = prompts.secret()
  input.write('short-key\r')
  assert.equal(await result, 'short-key')
  assert.ok(screen.join('').includes('API Key：*********'))
  assert.ok(!screen.join('').includes('short-key'))
})

test('model picker decodes arrow keys and Enter and releases raw input afterward', async () => {
  const { input, output, screen } = fakeTerminal()
  const chosen = pickModel(['one', 'two', 'three', 'four'], { input, output })
  assert.equal(input.isRaw, true)
  input.write('\x1b[B\x1b[B\x1b[A\r')
  assert.equal(await chosen, 'two')
  assert.ok(screen.some((frame) => frame.includes('> two')))
  assert.equal(input.isRaw, false)
  assert.equal(input.listenerCount('keypress'), 0)
})

test('escaping the model picker cancels without selecting a model', async () => {
  const { input, output } = fakeTerminal()
  const chosen = pickModel(['one'], { input, output })
  input.emit('keypress', undefined, { name: 'escape' })
  assert.equal(await chosen, null)
  assert.equal(input.isRaw, false)
})

test('model and reasoning pickers share raw input, and Enter keeps the default effort', async (t) => {
  const { input, output, screen, rawModes } = fakeTerminal()
  const prompts = createPrompts({ input, output })
  t.after(prompts.close)
  const { selection, modelChosen } = startModelAndReasoning(prompts, input)
  assert.equal(await modelChosen, MODEL)
  assert.deepEqual(rawModes, [true])
  assert.equal(input.isPaused(), false)
  assert.ok(screen.some((frame) => frame.includes('> medium（默认）')))

  input.write('\r')
  assert.deepEqual(await selection, { model: MODEL, effort: 'medium' })
  assert.deepEqual(rawModes, [true, false])
  assert.equal(input.listenerCount('keypress'), 0)
})

test('reasoning picker decodes both arrow keys after model selection', async (t) => {
  const { input, output, screen } = fakeTerminal()
  const prompts = createPrompts({ input, output })
  t.after(prompts.close)
  const { selection, modelChosen } = startModelAndReasoning(prompts, input)
  await modelChosen
  input.write('\x1b')
  input.write('[B\x1b[B\x1b[A\r')
  assert.deepEqual(await selection, { model: MODEL, effort: 'high' })
  assert.ok(screen.some((frame) => frame.includes('> xhigh')))
})

test('reasoning picker supports omitting the effort and restores raw mode on cancellation', async (t) => {
  const { input, output, rawModes } = fakeTerminal()
  const prompts = createPrompts({ input, output })
  t.after(prompts.close)
  const omitted = startModelAndReasoning(prompts, input)
  await omitted.modelChosen
  input.write('\x1b[F\r')
  assert.deepEqual(await omitted.selection, { model: MODEL, effort: '' })

  const cancelled = startModelAndReasoning(prompts, input)
  await cancelled.modelChosen
  input.emit('keypress', undefined, { name: 'escape' })
  assert.equal(await cancelled.selection, null)
  assert.deepEqual(rawModes, [true, false, true, false])
  assert.equal(input.listenerCount('keypress'), 0)
})

test('Codex backs up and overwrites config.toml without creating a profile or touching its login', (t) => {
  const folder = temp(t)
  const backupDir = join(folder, 'backups')
  const previous = process.env.CODEX_HOME
  process.env.CODEX_HOME = folder
  t.after(() => {
    if (previous === undefined) delete process.env.CODEX_HOME
    else process.env.CODEX_HOME = previous
  })
  const paths = configPaths('codex')
  assert.deepEqual(paths.map((path) => basename(path)), ['config.toml'])
  const [original] = paths
  const login = join(folder, 'auth.json')
  const old = config('# original\r\n[model_providers.other]\r\nname = "Other"\r\n')
  const loginData = config('{"login":"keep"}')
  writeConfig(original, old)
  writeConfig(login, loginData)
  const before = new Map([[original, old]])
  const desired = configuredFiles('codex', paths, before, ROOT, KEY, MODEL, 'medium')
  const text = desired.get(original).data.toString()
  assert.match(text, /^model_provider = "tasksetly"/)
  assert.match(text, /model_reasoning_effort = "medium"\n\n\[model_providers\.tasksetly\]/)
  assert.ok(text.includes(`base_url = "${ROOT}/v1"`))
  assert.ok(!text.includes('original'))
  applyChanges(backupDir, before, desired, 'apply', (path, value) => {
    const [backup] = backupsFor(backupDir)
    assert.deepEqual(restoreFiles(backup, paths).get(path), old)
    writeConfig(path, value)
  })
  assert.deepEqual(readConfig(original), desired.get(original))
  assert.equal(readConfig(join(folder, 'tasksetly.config.toml')), null)
  assert.deepEqual(readConfig(login), loginData)
  const [backup] = backupsFor(backupDir)
  assert.deepEqual([...restoreFiles(backup, paths)], [[original, old]])
})

test('Claude replaces settings.json and writes an Anthropic Messages gateway without /v1', () => {
  const result = prepare('claude', {
    'settings.json': '{"permissions":{"deny":["Read(.env)"]},"env":{"ANTHROPIC_API_KEY":"previous","UNRELATED":"old"}}'
  })
  assert.deepEqual(parsed(result.get('settings.json')), { env: {
    ANTHROPIC_BASE_URL: ROOT, ANTHROPIC_AUTH_TOKEN: KEY, ANTHROPIC_MODEL: MODEL,
    CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1'
  } })
})

test('Pi replaces its configs but updates only the Tasksetly credential', () => {
  const result = prepare('pi', {
    'models.json': '{"providers":{"other":{"baseUrl":"https://example.com/v1"}}}',
    'auth.json': '{"other":{"type":"api_key","key":"placeholder"}}',
    'settings.json': '{"theme":"dark"}'
  })
  assert.deepEqual(Object.keys(parsed(result.get('models.json')).providers), [PROVIDER])
  assert.ok(parsed(result.get('auth.json')).other)
  assert.equal(parsed(result.get('auth.json'))[PROVIDER].key, KEY)
  assert.deepEqual(parsed(result.get('settings.json')), { defaultProvider: PROVIDER, defaultModel: MODEL })
})

test('dsh replaces the patch and keeps unrelated .env variables', () => {
  const result = prepare('dsh', { 'cordis.patch.yml': '- id: old-plugin\n', '.env': 'UNRELATED=keep\n' })
  const text = result.get('cordis.patch.yml').data.toString()
  const env = result.get('.env').data.toString()
  assert.match(text, /'@deepseek-ai\/dsh-llm-pi-ai\/provider'/)
  assert.ok(text.includes(keyRef))
  assert.ok(!text.includes('old-plugin'))
  assert.ok(!text.includes(KEY))
  assert.ok(env.startsWith('UNRELATED=keep\n'))
  assert.ok(env.includes(`${keyRef}=${KEY}`))
  assert.throws(() => dshEnv(`${keyRef}=existing\n`, KEY), /同名/)
})

test('reasoning selections are persisted in the client-specific settings', () => {
  const claude = prepare('claude', { 'settings.json': '{}' }, 'max')
  assert.equal(parsed(claude.get('settings.json')).env.CLAUDE_CODE_EFFORT_LEVEL, 'max')

  const pi = prepare('pi', { 'models.json': '{}', 'auth.json': '{}', 'settings.json': '{}' }, 'xhigh')
  assert.equal(parsed(pi.get('settings.json')).defaultThinkingLevel, 'xhigh')
  const [piModel] = parsed(pi.get('models.json')).providers[PROVIDER].models
  assert.equal(piModel.reasoning, true)
  assert.equal(piModel.thinkingLevelMap.xhigh, 'xhigh')
  assert.equal(piModel.compat.supportsReasoningEffort, true)

  const dsh = prepare('dsh', { 'cordis.patch.yml': '', '.env': '' }, 'high')
  const patch = dsh.get('cordis.patch.yml').data.toString()
  assert.match(patch, /^        reasoning: "high"$/m)
  assert.match(patch, /^          thinkingFormat: openai$/m)
  assert.match(patch, /reasoningEfforts:\n +low: low\n +medium: medium\n +high: high/)

  const workbuddy = prepare('workbuddy', { 'models.json': '{}' }, 'medium')
  const [entry] = parsed(workbuddy.get('models.json')).models
  assert.equal(entry.supportsReasoning, true)
  assert.equal(entry.onlyReasoning, true)
  assert.equal(entry.reasoning.defaultEffort, 'medium')
  assert.ok(entry.reasoning.supportedEfforts.includes('medium'))
})

test('omitting the effort does not generate new overrides, and unsafe values are rejected', () => {
  const codex = prepare('codex', { 'config.toml': '' }, '')
  assert.doesNotMatch(codex.get('config.toml').data.toString(), /model_reasoning_effort/)
  const dsh = prepare('dsh', { 'cordis.patch.yml': '', '.env': '' }, '')
  assert.doesNotMatch(dsh.get('cordis.patch.yml').data.toString(), /reasoning/)
  assert.throws(() => prepare('dsh', { 'cordis.patch.yml': '', '.env': '' }, 'high\nextra: value'), /无效的推理等级/)
})

test('WorkBuddy appends a model without removing, modifying or enabling previous models', () => {
  const original = {
    models: [{ id: 'old-model', name: MODEL, vendor: 'Other', apiKey: 'existing-key' }, { id: 'disabled-model', custom: true }],
    availableModels: ['built-in', 'old-model'],
    extra: { keep: true }
  }
  const path = 'models.json'
  const result = prepare('workbuddy', { [path]: JSON.stringify(original) })
  const after = parsed(result.get(path))
  assert.deepEqual(after.models.slice(0, -1), original.models)
  assert.deepEqual(after.availableModels, ['built-in', 'old-model', MODEL])
  assert.deepEqual(after.extra, original.extra)
  assert.equal(after.models.at(-1).id, MODEL)
  assert.equal(after.models.at(-1).name, `${MODEL} (tasksetly)`)
  assert.equal(after.models.at(-1).url, ROOT + '/v1/responses')
  assert.equal(after.models.at(-1).api, 'openai-responses')
  assert.equal(after.models.at(-1).useCustomProtocol, true)
  assert.equal(after.models.at(-1).supportsReasoning, true)
  assert.equal(after.models.at(-1).onlyReasoning, true)
  assert.equal(after.models.at(-1).reasoning, undefined)
  assert.deepEqual(configuredFiles('workbuddy', [path], result, ROOT, KEY, MODEL).get(path), result.get(path))
})

test('WorkBuddy can switch wire protocol without keeping a stale Responses flag', () => {
  const path = 'models.json'
  const before = prepare('workbuddy', { [path]: '{}' }, 'high')
  const [original] = parsed(before.get(path)).models
  for (const workbuddyProtocol of ['chat-completions', '/v1/chat/completions']) {
    const [chat] = parsed(configuredFiles('workbuddy', [path], before, ROOT, KEY, MODEL, '', { workbuddyProtocol }).get(path)).models
    assert.equal(chat.url, ROOT + '/v1/chat/completions')
    assert.equal(chat.api, undefined)
    assert.equal(chat.useCustomProtocol, false)
    assert.equal(chat.supportsReasoning, true)
    assert.equal(chat.onlyReasoning, true)
    assert.deepEqual(chat.reasoning, original.reasoning)
  }
  for (const workbuddyProtocol of ['responses', '/v1/responses']) {
    const [responses] = parsed(configuredFiles('workbuddy', [path], before, ROOT, KEY, MODEL, '', { workbuddyProtocol }).get(path)).models
    assert.deepEqual(responses, original)
  }
  assert.throws(() => configuredFiles('workbuddy', [path], before, ROOT, KEY, MODEL, '', {
    workbuddyProtocol: 'https://other.example/v1/responses'
  }), /接口协议无效/)
})

test('WorkBuddy keeps old models selectable when the availability list is missing', () => {
  const path = 'models.json'
  const before = { models: [{ id: 'existing-a' }, { id: 'existing-b' }] }
  const after = prepare('workbuddy', { [path]: JSON.stringify(before) })
  assert.deepEqual(parsed(after.get(path)).availableModels, ['existing-a', 'existing-b', MODEL])
  const created = configuredFiles('workbuddy', [path], new Map([[path, null]]), ROOT, KEY, MODEL)
  assert.deepEqual(parsed(created.get(path)).availableModels, [MODEL])
})

test('WorkBuddy updates the selected Tasksetly model and tags custom names just once', () => {
  const path = 'models.json'
  const old = { id: MODEL, vendor: 'Tasksetly', name: 'Custom label', supportsToolCall: false, apiKey: 'old', url: 'old' }
  const after = prepare('workbuddy', { [path]: JSON.stringify({ models: [old], availableModels: [MODEL] }) })
  assert.deepEqual(parsed(after.get(path)), {
    models: [{
      ...old, name: 'Custom label (tasksetly)', apiKey: KEY, url: ROOT + '/v1/responses',
      api: 'openai-responses', useCustomProtocol: true, supportsReasoning: true, onlyReasoning: true
    }],
    availableModels: [MODEL]
  })
  assert.deepEqual(configuredFiles('workbuddy', [path], after, ROOT, KEY, MODEL).get(path), after.get(path))
})

test('WorkBuddy enables thinking and updates the chosen effort in an existing model array without changing other models', () => {
  const path = 'models.json'
  const other = { id: 'other-model', vendor: 'Other', disabled: true, supportsReasoning: true, onlyReasoning: false }
  const reasoning = { defaultEffort: 'low', supportedEfforts: ['low', 'medium'], summary: 'auto' }
  const old = { id: MODEL, vendor: 'Tasksetly', name: MODEL, supportsReasoning: true, onlyReasoning: false, reasoning }
  const initial = { [path]: JSON.stringify([other, old]) }
  const omitted = parsed(prepare('workbuddy', initial, '').get(path))
  assert.equal(omitted[1].onlyReasoning, true)
  assert.deepEqual(omitted[1].reasoning, reasoning)
  const after = prepare('workbuddy', initial, 'high')
  assert.deepEqual(parsed(after.get(path)), [other, {
    ...old, name: `${MODEL} (tasksetly)`, apiKey: KEY, url: ROOT + '/v1/responses',
    api: 'openai-responses', useCustomProtocol: true, onlyReasoning: true,
    reasoning: { ...reasoning, defaultEffort: 'high', supportedEfforts: ['low', 'medium', 'high'] }
  }])
  assert.deepEqual(configuredFiles('workbuddy', [path], after, ROOT, KEY, MODEL, 'high').get(path), after.get(path))
})

test('WorkBuddy refuses to overwrite other vendors, duplicate IDs or unsupported config formats', () => {
  const path = 'models.json'
  const settings = (models) => JSON.stringify({ models, availableModels: [] })
  for (const models of [[{ id: MODEL, vendor: 'Other' }], [{ id: MODEL, vendor: 'Tasksetly' }, { id: MODEL, vendor: 'Tasksetly' }]]) {
    assert.throws(() => prepare('workbuddy', { [path]: settings(models) }), /同 ID|重复/)
  }
  assert.throws(() => prepare('workbuddy', { [path]: JSON.stringify({ models: [], availableModels: {} }) }), /availableModels/)
  assert.throws(() => prepare('workbuddy', { [path]: `malformed ${KEY}` }), (error) => !error.message.includes(KEY))
})

test('malformed shared credentials are not overwritten or disclosed', () => {
  const pi = (text) => prepare('pi', { 'models.json': '{}', 'auth.json': text, 'settings.json': '{}' })
  const examples = [`{ invalid ${KEY}`, '{"env":{},"env":{}}', '{"env":{},"\\u0065nv":{}}', '{"n":9007199254740997}']
  for (const text of examples) {
    assert.throws(() => pi(text), (error) => !error.message.includes(KEY))
  }
  assert.doesNotThrow(() => pi('{"env":{"X":"escaped \\\"{prop}\\\": ok"}}'))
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

test('deleting a backup removes only the selected snapshot, not client files or other backups', (t) => {
  const root = temp(t)
  const target = join(root, 'config.toml')
  const directory = join(root, 'backups', 'codex')
  const afterFirst = config('first')
  const afterSecond = config('second')
  applyChanges(directory, new Map([[target, null]]), new Map([[target, afterFirst]]), 'apply')
  const [first] = backupsFor(directory)
  applyChanges(directory, new Map([[target, afterFirst]]), new Map([[target, afterSecond]]), 'apply')
  const remaining = backupsFor(directory).filter((path) => path !== first)
  assert.equal(remaining.length, 1)
  assert.throws(() => deleteBackup(directory, '../../config.toml'), /编号无效/)
  deleteBackup(directory, basename(first))
  assert.deepEqual(backupsFor(directory), remaining)
  assert.deepEqual(readConfig(target), afterSecond)
  assert.throws(() => deleteBackup(directory, basename(first)), /找不到/)
})

test('configuration is unchanged when the automatic backup cannot be created', (t) => {
  const root = temp(t)
  const target = join(root, 'config.toml')
  const backups = join(root, 'backups')
  const old = config('original')
  writeConfig(target, old)
  writeConfig(backups, config('not a directory'))
  assert.throws(() => applyChanges(backups, new Map([[target, old]]), new Map([[target, config('new')]]), 'apply'))
  assert.deepEqual(readConfig(target), old)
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
  assert.match(help.stdout, /delete-backup/)
  assert.match(help.stdout, /--workbuddy-protocol/)
  assert.doesNotMatch(help.stdout, /--model/)
  const wrongClient = spawnSync(process.execPath, [SOURCE, 'apply', 'codex', '--workbuddy-protocol', 'responses'], { encoding: 'utf8' })
  assert.equal(wrongClient.status, 1)
  assert.match(wrongClient.stderr, /参数有误/)
  const error = spawnSync(process.execPath, [SOURCE, 'apply', 'codex', '--key', KEY], { encoding: 'utf8' })
  assert.equal(error.status, 1)
  assert.ok(!`${error.stdout}${error.stderr}`.includes(KEY))
})
