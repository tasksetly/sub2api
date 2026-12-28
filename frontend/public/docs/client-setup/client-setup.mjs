#!/usr/bin/env node
import { randomUUID } from 'node:crypto'
import {
  closeSync, fchmodSync, fsyncSync, lstatSync, mkdirSync, mkdtempSync, openSync, readFileSync,
  readdirSync, realpathSync, renameSync, rmSync, unlinkSync, writeFileSync
} from 'node:fs'
import { homedir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { emitKeypressEvents } from 'node:readline'
import { createInterface } from 'node:readline/promises'
import { stdin, stdout } from 'node:process'
import { Writable } from 'node:stream'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

export const DEFAULT_URL = 'https://z.tasksetly.com'
const MODEL_LIST_TIMEOUT_MS = 15000
const MODEL_LIST_MAX_BYTES = 2 * 1024 * 1024
const REASONING_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max']
const DEFAULT_REASONING_EFFORT = 'medium'
const WORKBUDDY_RESPONSES_PATH = '/v1/responses'
const WORKBUDDY_CHAT_PATH = '/v1/chat/completions'
const PROVIDER = 'tasksetly-quick-setup'
const CODEX_PROVIDER = 'tasksetly'
const LEGACY_CODEX_PROFILE = 'tasksetly.config.toml'
const DSH_REF = 'TASKSETLY_QUICK_SETUP_API_KEY'
const DSH_ROW = `llm-pi-ai-${PROVIDER}`
const CLIENTS = {
  codex: ['Codex', 'CODEX_HOME', '.codex', ['config.toml']],
  pi: ['Pi', 'PI_CODING_AGENT_DIR', '.pi/agent', ['models.json', 'auth.json', 'settings.json']],
  claude: ['Claude Code', 'CLAUDE_CONFIG_DIR', '.claude', ['settings.json']],
  dsh: ['DeepSeek Harness', 'DSH_HOME', '.dsh', ['cordis.patch.yml', '.env']],
  workbuddy: ['WorkBuddy', null, '.workbuddy-ai', ['models.json']]
}
const ACTIONS = ['apply', 'restore', 'backups', 'delete-backup']
const BACKUP_ID = /^[0-9]{8}T[0-9]{12}Z-[a-zA-Z0-9_]+$/
const UTF8 = new TextDecoder('utf-8', { fatal: true })
const WINDOWS = process.platform === 'win32'

class SetupError extends Error {}
const file = (data, mode = 0o600) => ({ data: Buffer.from(data), mode: WINDOWS ? 0o600 : mode })
const jsonFile = (value) => file(`${JSON.stringify(value, null, 2)}\n`)
const sameFile = (a, b) => a === b || (a != null && b != null && a.mode === b.mode && a.data.equals(b.data))

function homePath(path) {
  if (path === '~') return homedir()
  return (path.startsWith('~/') || (WINDOWS && path.startsWith('~\\'))) ? join(homedir(), path.slice(2)) : path
}

function realDirectory(path) {
  try {
    return realpathSync.native(path)
  } catch (error) {
    const parent = dirname(path)
    if (error.code !== 'ENOENT' || parent === path) throw error
    return join(realDirectory(parent), basename(path))
  }
}

export function configPaths(client, workbuddyConfig) {
  const [, env, fallback, names] = CLIENTS[client]
  const override = env && process.env[env]
  const directory = override?.trim() ? homePath(override) : join(homedir(), fallback)
  if (workbuddyConfig !== undefined) {
    const path = resolve(homePath(workbuddyConfig))
    if (basename(path).toLowerCase() !== 'models.json') {
      throw new SetupError('--workbuddy-config 必须指向 WorkBuddy 模型设置中的 models.json。')
    }
    return [join(realDirectory(dirname(path)), basename(path))]
  }
  const parent = realDirectory(resolve(directory))
  return names.map((name) => join(parent, name))
}

export function readConfig(path) {
  let info
  try {
    info = lstatSync(path)
  } catch (error) {
    if (error.code === 'ENOENT') return null
    throw error
  }
  if (!info.isFile()) throw new SetupError(`不是普通文件，不会修改：${path}`)
  return file(readFileSync(path), info.mode & 0o7777)
}

function removeFile(path) {
  try {
    unlinkSync(path)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
  }
}

export function writeConfig(path, value) {
  if (value === null) return removeFile(path)
  mkdirSync(dirname(path), { mode: 0o700, recursive: true })
  const temp = join(dirname(path), `.tasksetly-${randomUUID()}`)
  const fd = openSync(temp, 'wx', 0o600)
  try {
    try {
      writeFileSync(fd, value.data)
      if (!WINDOWS) fchmodSync(fd, value.mode)
      fsyncSync(fd)
    } finally {
      closeSync(fd)
    }
    renameSync(temp, path)
  } finally {
    removeFile(temp)
  }
}

function asObject(value) {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    throw new SetupError('预期为 JSON 对象，未覆盖现有配置。')
  }
  return value
}

function readJsonObject(text, allowArray = false) {
  const result = JSON.parse(text, (_name, value) => {
    if (typeof value === 'number' && (!Number.isFinite(value) || (Number.isInteger(value) && !Number.isSafeInteger(value)))) {
      throw new SetupError('现有 JSON 含无法无损保存的数字，未覆盖配置。')
    }
    return value
  })
  // JSON.parse has already checked the grammar; scan string and structural tokens
  // solely to detect duplicate keys that JSON.parse would otherwise silently drop.
  const tokens = text.match(/"(?:[^"\\]|\\.)*"|[{}:]/g) ?? []
  const objects = []
  for (let index = 0; index < tokens.length; index++) {
    const token = tokens[index]
    if (token === '{') objects.push(new Set())
    else if (token === '}') objects.pop()
    else if (token.startsWith('"') && tokens[index + 1] === ':') {
      const key = JSON.parse(token)
      const keys = objects.at(-1)
      if (keys.has(key)) throw new SetupError('现有 JSON 含重复字段，未覆盖配置。')
      keys.add(key)
    }
  }
  return allowArray && Array.isArray(result) ? result : asObject(result)
}

export function gatewayRoot(raw) {
  if (/[\s\x00-\x1f\x7f\\?#]/u.test(raw)) throw new SetupError('地址不能包含空白、反斜杠、查询参数或片段。')
  let url
  try {
    if (!/^https?:\/\/[^/]/i.test(raw)) throw new Error()
    url = new URL(raw)
    if (raw.split('/')[2].includes('@') || !url.hostname || url.port === '0') throw new Error()
  } catch {
    throw new SetupError('请输入有效的 HTTP(S) 网关地址，不要在地址里附带用户名或密码。')
  }
  return url.origin + url.pathname.replace(/\/+$/, '').replace(/\/v1(?:\/(?:chat\/completions|responses|messages|models))?$/, '')
}

export async function listGatewayModels(root, key, { signal, request = fetch } = {}) {
  const timeout = AbortSignal.timeout(MODEL_LIST_TIMEOUT_MS)
  try {
    // The same authenticated data[].id catalog used by frontend/src/api/playground.ts.
    const response = await request(`${root}/v1/models`, {
      method: 'GET',
      headers: { Authorization: `Bearer ${key}`, Accept: 'application/json' },
      redirect: 'manual',
      signal: signal ? AbortSignal.any([signal, timeout]) : timeout
    })
    if (!response.ok) {
      void response.body?.cancel().catch(() => {})
      const { status } = response
      if (status === 401 || status === 403) throw new SetupError(`无法读取模型列表（HTTP ${status}），请检查 API Key 和分组权限。`)
      if (status >= 300 && status < 400) throw new SetupError('模型列表接口返回重定向。为保护 API Key，请从可信来源获取最终网关地址后重试。')
      if (status === 404) throw new SetupError('网关没有提供 /v1/models（HTTP 404），请检查 Base URL。')
      if (status === 429) throw new SetupError('读取模型列表被限流（HTTP 429），请稍后重试。')
      throw new SetupError(`无法读取模型列表（HTTP ${status}），请检查网关状态。`)
    }

    const chunks = []
    let size = 0
    for await (const chunk of response.body ?? []) {
      size += chunk.byteLength
      if (size > MODEL_LIST_MAX_BYTES) throw new SetupError('模型列表响应过大，未修改配置。')
      chunks.push(chunk)
    }
    let payload
    try {
      payload = JSON.parse(UTF8.decode(Buffer.concat(chunks)))
    } catch {
      throw new SetupError('模型列表不是有效的 JSON，请检查 Base URL 是否指向 API 网关。')
    }
    if (!Array.isArray(payload?.data)) throw new SetupError('网关返回的模型列表没有 data 数组。')
    const models = new Set()
    for (const item of payload.data) {
      const id = item?.id
      if (typeof id === 'string' && id.length > 0 && id.length <= 512 &&
        !/[\s\p{Cc}\p{Cf}\p{Cs}]/u.test(id) && !id.includes(key)) models.add(id)
    }
    if (!models.size) throw new SetupError('这个 Key 没有可选模型，请检查它所属的分组。')
    return [...models]
  } catch (error) {
    signal?.throwIfAborted()
    if (timeout.aborted) throw new SetupError('读取模型列表超时，请检查网络后重试。')
    if (error instanceof SetupError) throw error
    throw new SetupError('无法连接网关或读取模型列表，请检查地址、网络和 HTTPS 证书。')
  }
}

function fitTerminalLine(text, columns) {
  // Keep each row within one terminal line; non-ASCII may take two cells.
  const limit = Math.max(1, (columns || 80) - 1)
  const prefix = []
  let width = 0
  for (const char of text) {
    const cells = char.codePointAt(0) < 128 ? 1 : 2
    if (width + cells > limit) return `${prefix.slice(0, -1).join('')}.`
    prefix.push(char)
    width += cells
  }
  return prefix.join('')
}

export function pickModel(models, terminal) {
  return withPickerInput(terminal, (session) => pickOption(models, '模型', session))
}

async function withPickerInput({ input = stdin, output = stdout, signal } = {}, choose) {
  signal?.throwIfAborted()
  const wasRaw = input.isRaw
  emitKeypressEvents(input)
  input.setRawMode(true)
  try {
    const pending = choose({ input, output, signal })
    input.resume()
    return await pending
  } finally {
    input.pause()
    input.setRawMode(Boolean(wasRaw))
  }
}

function pickReasoning(terminal) {
  return pickOption([...REASONING_EFFORTS, ''], '推理等级', {
    ...terminal,
    initial: REASONING_EFFORTS.indexOf(DEFAULT_REASONING_EFFORT),
    label: (effort) => effort === DEFAULT_REASONING_EFFORT ? `${effort}（默认）` : effort || '不指定推理等级'
  })
}

async function pickOption(options, title, { input, output, signal, initial = 0, label = (value) => value }) {
  signal?.throwIfAborted()
  if (!options.length) throw new SetupError(`没有可选${title}。`)
  let selected = initial
  let renderedRows = 0
  const pageSize = () => Math.min(8, Math.max(1, (output.rows || 24) - 3))
  function clear() {
    if (!renderedRows) return
    output.moveCursor(0, -renderedRows)
    output.cursorTo(0)
    output.clearScreenDown()
    renderedRows = 0
  }
  function render() {
    clear()
    const count = pageSize()
    const start = Math.min(Math.max(selected - Math.floor(count / 2), 0), Math.max(options.length - count, 0))
    const rows = [`${title} ${selected + 1}/${options.length}：↑/↓ 移动，Enter 确认，Esc 取消`]
    options.slice(start, start + count).forEach((value, offset) => rows.push(`${start + offset === selected ? '> ' : '  '}${label(value)}`))
    output.cursorTo(0)
    output.write(`${rows.map((row) => fitTerminalLine(row, output.columns)).join('\r\n')}\r\n`)
    renderedRows = rows.length
  }

  let onKey, onAbort
  try {
    return await new Promise((accept, reject) => {
      let finished = false
      const finish = (value) => {
        finished = true
        accept(value)
      }
      onAbort = () => {
        finished = true
        reject(signal.reason)
      }
      onKey = (_text, key) => {
        // Ignore any trailing bytes in this input chunk after a selection (e.g. CRLF).
        if (finished) return
        if (key?.name === 'escape' || (key?.ctrl && ['c', 'd'].includes(key.name))) return finish(null)
        if (key?.name === 'return' || key?.name === 'enter') return finish(options[selected])
        switch (key?.name) {
          case 'up': selected = (selected + options.length - 1) % options.length; break
          case 'down': selected = (selected + 1) % options.length; break
          case 'pageup': selected = Math.max(0, selected - pageSize()); break
          case 'pagedown': selected = Math.min(options.length - 1, selected + pageSize()); break
          case 'home': selected = 0; break
          case 'end': selected = options.length - 1; break
          default: return
        }
        render()
      }
      signal?.addEventListener('abort', onAbort, { once: true })
      input.on('keypress', onKey)
      render()
    })
  } finally {
    if (onKey) input.off('keypress', onKey)
    if (onAbort) signal?.removeEventListener('abort', onAbort)
    clear()
  }
}

function managedText(text, label, body) {
  const start = `# BEGIN TASKSETLY QUICK SETUP (${label})`
  const end = `# END TASKSETLY QUICK SETUP (${label})`
  const lines = text.split('\n')
  const indices = lines.flatMap((line, index) => line === start || line === end ? [index] : [])
  if (indices.length) {
    const [first, last] = indices
    if (indices.length !== 2 || lines[first] !== start || lines[last] !== end) {
      throw new SetupError('托管配置标记不完整或重复，未覆盖现有配置。')
    }
    lines.splice(first, last - first + 1)
  }
  return { original: lines.join('\n'), block: `${start}\n${body}\n${end}\n` }
}

function appendBlock(text, block) {
  return text + (text && !text.endsWith('\n') ? '\n' : '') + block
}

function codexConfig(apiBase, key, model, effort) {
  const reasoning = effort ? `model_reasoning_effort = ${JSON.stringify(effort)}\n` : ''
  return `model_provider = ${JSON.stringify(CODEX_PROVIDER)}
model = ${JSON.stringify(model)}
${reasoning}
[model_providers.${CODEX_PROVIDER}]
name = "Tasksetly"
base_url = ${JSON.stringify(apiBase)}
wire_api = "responses"
supports_websockets = false
requires_openai_auth = false
experimental_bearer_token = ${JSON.stringify(key)}
`
}

export function dshPatch(apiBase, model, effort) {
  const reasoning = effort ? `        reasoning: ${JSON.stringify(effort)}
        compat:
          supportsReasoningEffort: true
          thinkingFormat: openai
` : ''
  const efforts = effort ? `            reasoningEfforts:\n${REASONING_EFFORTS.map((level) => `              ${level}: ${level}\n`).join('')}` : ''
  return `- insert:
    - id: ${DSH_ROW}
      name: '@deepseek-ai/dsh-llm-pi-ai/provider'
      config:
        provider: ${PROVIDER}
        displayName: Tasksetly
        apiKeyEnv: ${DSH_REF}
        api: openai-completions
        baseURL: ${JSON.stringify(apiBase)}
${reasoning}        models:
          - id: ${JSON.stringify(model)}
${efforts}`
}

export function dshEnv(text, key) {
  const { original, block } = managedText(text, 'dsh key', `${DSH_REF}=${key}`)
  if (new RegExp(`^[ \\t]*(?:export[ \\t]+)?${DSH_REF}[ \\t]*=`, 'm').test(original)) {
    throw new SetupError('dsh 的 .env 中已有同名的自定义凭据，未覆盖配置。')
  }
  return appendBlock(original, block)
}

function workbuddyEndpointPath(input = '') {
  const protocol = input.trim().toLowerCase()
  if (!protocol || protocol === 'responses' || protocol === WORKBUDDY_RESPONSES_PATH) return WORKBUDDY_RESPONSES_PATH
  if (['chat-completions', 'chat/completions', WORKBUDDY_CHAT_PATH].includes(protocol)) return WORKBUDDY_CHAT_PATH
  throw new SetupError(`WorkBuddy 接口协议无效，请输入 ${WORKBUDDY_RESPONSES_PATH} 或 ${WORKBUDDY_CHAT_PATH}。自定义网关前缀请填在 Base URL 中。`)
}

function workbuddyModels(settings, root, key, model, effort, endpoint) {
  // WorkBuddy accepts a plain model array as well as the object produced by workbuddyImport.ts.
  // Both formats use a single model ID regardless of vendor.
  const isArray = Array.isArray(settings)
  const models = isArray ? settings : Object.hasOwn(settings, 'models') ? settings.models : []
  if (!Array.isArray(models)) throw new SetupError('WorkBuddy 的 models 不是数组，未修改原配置。')
  const existingIds = new Set()
  let existing
  for (const entry of models) {
    const { id, vendor } = asObject(entry)
    if (typeof id === 'string' && id) existingIds.add(id)
    if (id !== model) continue
    if (existing || typeof vendor !== 'string' || vendor.trim().toLowerCase() !== 'tasksetly') {
      throw new SetupError('WorkBuddy 已有同 ID 的其他模型或重复条目，为避免覆盖，请选择其他模型。')
    }
    existing = entry
  }

  const label = typeof existing?.name === 'string' ? existing.name.trimEnd() || model : model
  const name = label.toLowerCase().endsWith(' (tasksetly)') ? label : `${label} (tasksetly)`
  const entry = existing ?? { id: model, vendor: 'Tasksetly', supportsToolCall: true }
  const responses = endpoint === WORKBUDDY_RESPONSES_PATH
  // supportsReasoning exposes the capability; onlyReasoning selects thinking mode even without an effort override.
  Object.assign(entry, {
    name, apiKey: key, url: `${root}${endpoint}`, useCustomProtocol: responses, supportsReasoning: true, onlyReasoning: true
  })
  // `api` selects the request format; `useCustomProtocol` only preserves the URL.
  if (responses) entry.api = 'openai-responses'
  else delete entry.api
  if (effort) {
    const reasoning = entry.reasoning == null ? {} : asObject(entry.reasoning)
    const supported = Object.hasOwn(reasoning, 'supportedEfforts') ? reasoning.supportedEfforts : REASONING_EFFORTS
    if (!Array.isArray(supported) || !supported.every((level) => typeof level === 'string')) {
      throw new SetupError('WorkBuddy 的 supportedEfforts 格式不正确，未修改原配置。')
    }
    entry.reasoning = {
      ...reasoning, defaultEffort: effort, supportedEfforts: supported.includes(effort) ? supported : [...supported, effort]
    }
  }
  if (!existing) models.push(entry)
  if (isArray) return models

  // If the config has no availability list, keep its existing model IDs selectable.
  const availableModels = Object.hasOwn(settings, 'availableModels') ? settings.availableModels : [...existingIds]
  if (!Array.isArray(availableModels) || !availableModels.every((id) => typeof id === 'string')) {
    throw new SetupError('WorkBuddy 的 availableModels 格式不正确，未修改原配置。')
  }
  if (!availableModels.includes(model)) availableModels.push(model)
  return { ...settings, models, availableModels }
}

export function configuredFiles(client, paths, before, root, key, model, effort = '', { workbuddyProtocol } = {}) {
  if (effort !== '' && !REASONING_EFFORTS.includes(effort)) throw new SetupError('无效的推理等级。')
  const apiBase = `${root}/v1`
  const [path, second, third] = paths
  // WorkBuddy models and shared credential files are merged, not reset.
  function updateExisting(target, transform, useJson = true) {
    try {
      const previous = before.get(target)
      const raw = previous ? UTF8.decode(previous.data) : ''
      if (useJson) return [target, jsonFile(transform(previous ? readJsonObject(raw, client === 'workbuddy') : {}))]
      const text = transform(raw.replaceAll('\r\n', '\n'))
      return [target, file(raw.includes('\r\n') ? text.replaceAll('\n', '\r\n') : text)]
    } catch (error) {
      const message = error instanceof SetupError ? error.message : '无法安全读取或合并配置格式。'
      throw new SetupError(`${target}：${message}`)
    }
  }

  switch (client) {
    case 'codex':
      return new Map([[path, file(codexConfig(apiBase, key, model, effort))]])
    case 'claude':
      return new Map([[path, jsonFile({
        env: {
          ANTHROPIC_BASE_URL: root, ANTHROPIC_AUTH_TOKEN: key, ANTHROPIC_MODEL: model,
          CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
          ...(effort && { CLAUDE_CODE_EFFORT_LEVEL: effort })
        }
      })]])
    case 'pi': {
      const modelConfig = { id: model, name: model }
      if (effort) Object.assign(modelConfig, {
        reasoning: true,
        thinkingLevelMap: { xhigh: 'xhigh', max: 'max' },
        compat: { supportsReasoningEffort: true, thinkingFormat: 'openai' }
      })
      return new Map([
        [path, jsonFile({ providers: {
          [PROVIDER]: { baseUrl: apiBase, api: 'openai-completions', authHeader: true, models: [modelConfig] }
        } })],
        updateExisting(second, (auth) => ({ ...auth, [PROVIDER]: { type: 'api_key', key } })),
        [third, jsonFile({ defaultProvider: PROVIDER, defaultModel: model, ...(effort && { defaultThinkingLevel: effort }) })]
      ])
    }
    case 'dsh':
      return new Map([
        updateExisting(second, (text) => dshEnv(text, key), false),
        [path, file(dshPatch(apiBase, model, effort))]
      ])
    case 'workbuddy': {
      const endpoint = workbuddyEndpointPath(workbuddyProtocol)
      return new Map([updateExisting(path, (settings) => workbuddyModels(settings, root, key, model, effort, endpoint))])
    }
    default:
      throw new SetupError('不支持的客户端。')
  }
}

function saveBackup(directory, files, action) {
  mkdirSync(directory, { mode: 0o700, recursive: true })
  const stamp = new Date().toISOString().replace(/[-:.]/g, '').replace('Z', '000Z')
  const backup = mkdtempSync(join(directory, `${stamp}-`))
  const entries = []
  for (const [path, value] of files) {
    if (value !== null) writeConfig(join(backup, `${entries.length}.bak`), file(value.data))
    entries.push({ path, mode: value?.mode ?? null })
  }
  // Same on-disk format as the previous Python wizard; manifest completes a backup.
  writeConfig(join(backup, 'manifest.json'), jsonFile({ action, files: entries }))
  return backup
}

export function backupsFor(directory) {
  let entries
  try {
    entries = readdirSync(directory, { withFileTypes: true })
  } catch (error) {
    if (error.code === 'ENOENT') return []
    throw error
  }
  return entries.filter((entry) => entry.isDirectory() && BACKUP_ID.test(entry.name))
    .map((entry) => join(directory, entry.name))
    .filter((path) => readConfig(join(path, 'manifest.json')) !== null).sort().reverse()
}

export function deleteBackup(directory, id) {
  if (typeof id !== 'string' || !BACKUP_ID.test(id) || /[\r\n]/.test(id)) throw new SetupError('备份编号无效。')
  const backup = join(directory, id)
  if (!lstatSync(backup, { throwIfNoEntry: false })?.isDirectory() ||
      readConfig(join(backup, 'manifest.json')) === null) throw new SetupError('找不到对应的备份。')
  // Remove only the actual snapshot directory, never any path from its manifest.
  rmSync(backup, { recursive: true })
}

function readManifest(backup) {
  const item = readConfig(join(backup, 'manifest.json'))
  try {
    const data = readJsonObject(UTF8.decode(item.data))
    if (!['apply', 'restore'].includes(data.action) || !Array.isArray(data.files) || !data.files.length ||
        !data.files.every((entry) => typeof entry?.path === 'string' && (entry.mode === null ||
          (Number.isInteger(entry.mode) && entry.mode >= 0 && entry.mode <= 0o7777))) ||
        new Set(data.files.map(({ path }) => pathKey(path))).size !== data.files.length) throw new Error()
    return data
  } catch {
    throw new SetupError(`备份清单无效：${backup}`)
  }
}

function showBackups(backups) {
  if (!backups.length) return console.log('没有备份。')
  for (const backup of backups) {
    let manifest
    try {
      manifest = readManifest(backup)
    } catch (error) {
      if (!(error instanceof SetupError)) throw error
      console.log(`${basename(backup)} · 清单无效`)
      continue
    }
    console.log(`${basename(backup)} · ${manifest.action === 'apply' ? '配置前' : '恢复前'}`)
    for (const { path, mode } of manifest.files) console.log(`  ${path}${mode === null ? '（当时不存在）' : ''}`)
  }
}

const pathKey = (path) => WINDOWS ? path.toLowerCase() : path

export function restoreFiles(backup, paths) {
  const allowed = new Map(paths.map((path) => [pathKey(path), path]))
  return new Map(readManifest(backup).files.map((entry, index) => {
    const path = allowed.get(pathKey(entry.path))
    if (!path) throw new SetupError('备份路径与当前路径不一致。请使用备份时的工具目录或 --workbuddy-config。')
    if (entry.mode === null) return [path, null]
    const source = readConfig(join(backup, `${index}.bak`))
    if (source === null) throw new SetupError(`备份缺少文件：${join(backup, `${index}.bak`)}`)
    return [path, file(source.data, entry.mode)]
  }))
}

export function applyChanges(directory, before, desired, action, write = writeConfig) {
  const changed = [...desired].filter(([path, value]) => !sameFile(before.get(path), value))
  if (!changed.length) return console.log('配置没有变化。')
  const backup = saveBackup(directory, changed.map(([path]) => [path, before.get(path)]), action)
  console.log(`已创建备份：${backup}`)
  const written = []
  try {
    for (const [path, value] of changed) {
      if (!sameFile(readConfig(path), before.get(path))) {
        throw new SetupError(`配置在操作期间被修改，请关闭客户端后重试：${path}`)
      }
      write(path, value)
      written.push([path, value])
    }
  } catch (error) {
    for (const [path, value] of written.reverse()) {
      try {
        if (!sameFile(readConfig(path), value)) throw new SetupError('配置已被其他程序修改。')
        write(path, before.get(path))
      } catch {
        console.error(`未能自动撤销 ${path}，请使用上述备份恢复。`)
      }
    }
    throw error
  }
  console.log(action === 'apply' ? '已配置，请重新启动客户端。' : '已恢复，请重新启动客户端。')
}

function maskApiKey(key) {
  return key.length < 16 ? '*'.repeat(key.length) : `${key.slice(0, 4)}********${key.slice(-4)}`
}

export function createPrompts({ input = stdin, output: terminal = stdout } = {}) {
  if (!input.isTTY || !terminal.isTTY) throw new SetupError('请在交互式终端中运行，不要重定向输入或输出。')
  let muted = false
  const output = new Writable({ write: (chunk, _encoding, done) => terminal.write(chunk, done) })
  const write = output.write.bind(output)
  // Drop secret output before it can enter the stream's write queue.
  output.write = (chunk, encoding, callback) => {
    if (!muted) return write(chunk, encoding, callback)
    const done = typeof encoding === 'function' ? encoding : callback
    if (done) queueMicrotask(done)
    return true
  }
  Object.defineProperty(output, 'columns', { get: () => terminal.columns })
  const abort = new AbortController()
  let reader
  const close = () => {
    const current = reader
    reader = undefined
    current?.close()
  }
  const getReader = () => {
    if (!reader) {
      const current = createInterface({ input, output, terminal: true, historySize: 0 })
      reader = current
      current.once('SIGINT', () => abort.abort())
      current.once('close', () => {
        if (reader === current) abort.abort()
      })
    }
    return reader
  }
  const question = (text) => getReader().question(text, { signal: abort.signal })
  function drawSecretLine(text) {
    terminal.cursorTo(0)
    terminal.clearLine(0)
    terminal.write(fitTerminalLine(text, terminal.columns))
  }
  const pickerTerminal = { input, output: terminal, signal: abort.signal }
  return {
    question,
    signal: abort.signal,
    selectModelAndReasoning(list, onModelChosen) {
      close()
      // Keep the same raw input session across both lists; do not briefly re-enable terminal echo.
      return withPickerInput(pickerTerminal, async (session) => {
        const model = await pickOption(list, '模型', session)
        if (model === null) return null
        onModelChosen?.(model)
        const effort = await pickReasoning(session)
        return effort === null ? null : { model, effort }
      })
    },
    async secret() {
      let current
      let preview = ''
      let active = true
      let queued = false
      const redraw = () => {
        if (queued) return
        queued = true
        queueMicrotask(() => {
          queued = false
          if (!active) return
          const length = current.line.length
          const stars = '*'.repeat(Math.min(length, terminal.columns || 80))
          drawSecretLine(`API Key（已输入 ${length} 位）：${stars}`)
        })
      }
      muted = true
      try {
        current = getReader()
        const pending = current.question('', { signal: abort.signal })
        drawSecretLine('API Key（输入以 * 显示）：')
        input.on('keypress', redraw)
        const key = (await pending).trim()
        if (!/^[a-zA-Z0-9._~+/\-]+=*$/.test(key)) {
          throw new SetupError('请输入有效的 API Key（Bearer token），不要附带引号或 Bearer 前缀。')
        }
        // Show the suffix only after Enter; a moving suffix would leak typed characters.
        preview = maskApiKey(key)
        return key
      } finally {
        active = false
        input.off('keypress', redraw)
        muted = false
        drawSecretLine(preview ? `API Key：${preview}` : '')
        terminal.write('\r\n')
      }
    },
    close
  }
}

async function menu(question) {
  const clients = Object.keys(CLIENTS)
  console.log('选择客户端（输入 0 退出）：')
  clients.forEach((client, index) => console.log(`  ${index + 1}. ${CLIENTS[client][0]}`))
  const choice = (await question('客户端编号：')).trim()
  if (choice === '0') return []
  if (!/^[1-5]$/.test(choice)) throw new SetupError('无效的客户端编号。')
  const action = (await question('1. 配置（默认）  2. 恢复  3. 查看备份  4. 删除备份：')).trim() || '1'
  if (!/^[1-4]$/.test(action)) throw new SetupError('无效的操作编号。')
  return [ACTIONS[Number(action) - 1], clients[Number(choice) - 1]]
}

const HELP = `Tasksetly 客户端配置向导
  tasksetly-client-setup                                      打开交互菜单
  tasksetly-client-setup apply <客户端> [--base-url URL]
  tasksetly-client-setup backups <客户端>
  tasksetly-client-setup restore <客户端> [--backup ID]
  tasksetly-client-setup delete-backup <客户端> [--backup ID]
客户端：codex | pi | claude | dsh | workbuddy
配置时先输入 API Key，再用 ↑/↓ 选择模型和推理等级（默认 ${DEFAULT_REASONING_EFFORT}）。确认等级后自动备份并写入配置。
WorkBuddy 可额外指定 --workbuddy-config PATH；配置时可用 --workbuddy-protocol responses|chat-completions，默认 ${WORKBUDDY_RESPONSES_PATH}。
默认网关：${DEFAULT_URL}`

function parseCommand(argv) {
  let command
  try {
    command = parseArgs({ args: argv, allowPositionals: true, options: {
      'base-url': { type: 'string' }, backup: { type: 'string' },
      'workbuddy-config': { type: 'string' }, 'workbuddy-protocol': { type: 'string' }, help: { type: 'boolean', short: 'h' }
    } })
  } catch {
    // Don't echo unrecognized arguments: a user may have inadvertently passed a key.
    throw new SetupError('参数有误，请使用 --help 查看用法。API Key 只能在终端提示时输入。')
  }
  const { positionals: [action, client, ...rest], values } = command
  if (values.help) return null
  if (rest.length || !ACTIONS.includes(action) || !Object.hasOwn(CLIENTS, client) ||
      (client !== 'workbuddy' && values['workbuddy-config'] !== undefined) ||
      ((client !== 'workbuddy' || action !== 'apply') && values['workbuddy-protocol'] !== undefined) ||
      (action !== 'apply' && values['base-url'] !== undefined) ||
      (!['restore', 'delete-backup'].includes(action) && values.backup !== undefined)) {
    throw new SetupError('参数有误，请使用 --help 查看用法。')
  }
  return { action, client, values }
}

async function main(argv) {
  if (Number(process.versions.node.split('.')[0]) < 22) throw new SetupError('请使用 Node.js 22 或更新版本。')
  let prompts
  const ask = () => prompts ??= createPrompts()
  try {
    const interactive = !argv.length
    if (interactive) argv = await menu(ask().question)
    if (!argv.length) return
    const command = parseCommand(argv)
    if (!command) return console.log(HELP)
    const { client, action, values } = command
    const directory = join(homedir(), '.tasksetly', 'client-setup-backups', client)
    if (action === 'apply') {
      const paths = configPaths(client, values['workbuddy-config'])
      const { question, secret, signal, selectModelAndReasoning } = ask()
      const root = gatewayRoot(values['base-url'] ?? ((await question(`Base URL [${DEFAULT_URL}]：`)).trim() || DEFAULT_URL))
      const cancel = () => console.log('已取消，未修改配置。')
      const merge = client === 'workbuddy'
      const workbuddyProtocol = merge ? workbuddyEndpointPath(values['workbuddy-protocol'] ??
        await question(`WorkBuddy 接口协议 [${WORKBUDDY_RESPONSES_PATH}]（可输入 ${WORKBUDDY_CHAT_PATH}）：`)) : undefined
      if (workbuddyProtocol) console.log(`WorkBuddy 接口地址：${root}${workbuddyProtocol}`)
      console.log(merge ? '请先完全退出 WorkBuddy，并选择支持思考的模型。确认推理等级后将自动备份，并将该模型设为「仅思考模式」。'
        : '请先完全退出客户端。选定推理等级后将自动备份并覆盖原配置。')
      console.log(`将使用 API Key 从网关 ${root} 读取模型列表。`)
      if (root.startsWith('http://') &&
        (await question('HTTP 不加密。确认信任此网关并继续？[y/N]：')).trim().toLowerCase() !== 'y') return cancel()
      const key = await secret()
      console.log('正在读取模型列表…')
      const models = await listGatewayModels(root, key, { signal })
      const selection = await selectModelAndReasoning(models, (model) => {
        console.log(`将为 ${CLIENTS[client][0]} 配置模型：${model}`)
        const sharedCredentials = ['pi', 'dsh'].includes(client) ? paths[1] : undefined
        for (const path of paths) {
          const operation = merge ? '合并模型' : path === sharedCredentials ? '仅更新凭据条目' : '整份覆盖'
          console.log(`  ${operation}：${path}`)
        }
        console.log('请选择模型支持的推理等级；不确定时可选「不指定推理等级」。')
      })
      if (selection === null) return cancel()
      signal.throwIfAborted()
      const { model, effort } = selection
      console.log(`推理等级：${effort || '不指定'}`)
      const before = new Map(paths.map((path) => [path, readConfig(path)]))
      const desired = configuredFiles(client, paths, before, root, key, model, effort, { workbuddyProtocol })
      applyChanges(directory, before, desired, 'apply')
      if (client === 'codex') console.log('直接运行 codex 即可使用新配置。')
      if (client === 'dsh') console.log(`重启后在模型选择器中选择 Tasksetly 的 ${model}。`)
      if (client === 'workbuddy') console.log(`重启 WorkBuddy 后，新建任务并选择带 (tasksetly) 标记的模型（ID：${model}）。`)
      return
    }

    const backups = backupsFor(directory)
    if (action === 'backups') return showBackups(backups)
    if (action === 'delete-backup') {
      let id = values.backup
      if (id === undefined) {
        showBackups(backups)
        if (!backups.length) return
        id = (await ask().question('输入要删除的备份编号，或回车取消：')).trim()
        if (!id) return
      }
      if (!backups.some((path) => basename(path) === id)) throw new SetupError('找不到对应的备份，请使用 backups 查看可用编号。')
      console.log(`将永久删除 ${CLIENTS[client][0]} 的备份 ${id}，不会修改客户端当前配置。`)
      if ((await ask().question('确认删除此备份？[y/N]：')).trim().toLowerCase() !== 'y') return
      deleteBackup(directory, id)
      console.log(`已删除备份：${id}`)
      return
    }

    const paths = configPaths(client, values['workbuddy-config'])
    // Restoring a removed named profile remains possible by explicit snapshot ID.
    const legacyPaths = client === 'codex' ? [...paths, join(dirname(paths[0]), LEGACY_CODEX_PROFILE)] : paths
    const currentPaths = new Set(paths.map(pathKey))
    let id = values.backup
    if (interactive && backups.length) {
      showBackups(backups)
      id = (await ask().question('输入编号，或回车选择当前路径的最近一次：')).trim() || undefined
    }
    const backup = id === undefined
      ? backups.find((p) => readManifest(p).files.every(({ path }) => currentPaths.has(pathKey(path))))
      : backups.find((p) => basename(p) === id)
    if (!backup) throw new SetupError('找不到对应的备份，请使用 backups 查看可用编号和配置路径。')
    const desired = restoreFiles(backup, legacyPaths)
    console.log(`备份编号：${basename(backup)}。请先完全退出客户端，恢复前也会保存当前配置。`)
    for (const [path, value] of desired) console.log(`  ${value === null ? '删除（备份时不存在）' : '恢复'}：${path}`)
    if ((await ask().question('确认恢复？[y/N]：')).trim().toLowerCase() === 'y') {
      applyChanges(directory, new Map([...desired.keys()].map((path) => [path, readConfig(path)])), desired, 'restore')
    }
  } finally {
    prompts?.close()
  }
}

// npm links the bin on Unix; compare resolved paths so the same entry works via
// that link, a Windows npm shim, or a downloaded file run with `node`.
if (process.argv[1] && realpathSync(resolve(process.argv[1])) === realpathSync(fileURLToPath(import.meta.url))) {
  main(process.argv.slice(2)).catch((error) => {
    if (error.name === 'AbortError' || error.code === 'ERR_USE_AFTER_CLOSE') console.error('\n操作已取消。')
    else if (error instanceof SetupError || error.syscall) console.error(`操作未完成：${error.message}`)
    else console.error('操作未完成：发生意外错误。')
    process.exitCode = 1
  })
}
