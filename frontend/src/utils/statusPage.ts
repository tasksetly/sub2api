import type {
  RawHeartbeat,
  RawHeartbeatResponse,
  RawStatusMonitor,
  RawStatusPageResponse,
} from '@/api/statusPage'

export const STATUS_SERVICE_DEFINITIONS = [
  { key: 'claude', label: 'Claude', aliases: ['claude'] },
  { key: 'gpt', label: 'GPT', aliases: ['gpt'] },
  { key: 'codex', label: 'Codex', aliases: ['codex'] },
  { key: 'gemini', label: 'Gemini', aliases: ['gemini'] },
] as const

export type StatusServiceKey = (typeof STATUS_SERVICE_DEFINITIONS)[number]['key']

export const STATUS_STALE_AFTER_MS = 20 * 60 * 1000
export const STATUS_ACCUMULATING_SAMPLE_THRESHOLD = 12

export type HeartbeatStatusKind = 'normal' | 'down' | 'pending' | 'maintenance' | 'unknown'
export type ServiceStatusKind = HeartbeatStatusKind | 'missing'

export interface StatusHeartbeat {
  status: HeartbeatStatusKind
  rawStatus: number | null
  time: number
  ping: number | null
  msg: string
}

export interface StatusServiceView {
  key: StatusServiceKey
  label: string
  monitorId: string | null
  currentStatus: ServiceStatusKind
  ping: number | null
  lastCheckedAt: number | null
  stale: boolean
  availability24: number | null
  heartbeats: StatusHeartbeat[]
  accumulating: boolean
}

export interface StatusCounts {
  normal: number
  down: number
  pending: number
  maintenance: number
  stale: number
  missing: number
}

export type OverallStatusState =
  | 'allNormal'
  | 'outage'
  | 'stale'
  | 'missing'
  | 'pending'
  | 'maintenance'
  | 'empty'

function toFiniteNumber(value: unknown): number | null {
  if (typeof value === 'number') {
    return Number.isFinite(value) ? value : null
  }
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value)
    return Number.isFinite(parsed) ? parsed : null
  }
  return null
}

/**
 * Uptime Kuma heartbeats use UTC timestamps without an explicit timezone
 * (`YYYY-MM-DD HH:mm:ss`). Parse those as UTC before rendering in local time.
 */
export function parseHeartbeatTime(value: unknown): number | null {
  if (typeof value === 'number') {
    if (!Number.isFinite(value)) return null
    // Accept both epoch milliseconds and epoch seconds.
    return value > 1e11 ? value : value * 1000
  }

  if (typeof value !== 'string') return null
  const trimmed = value.trim()
  if (!trimmed) return null

  if (/^\d+(?:\.\d+)?$/.test(trimmed)) {
    return parseHeartbeatTime(Number(trimmed))
  }

  let candidate = trimmed
  if (/^\d{4}-\d{2}-\d{2}$/.test(candidate)) {
    candidate = `${candidate}T00:00:00Z`
  } else {
    candidate = candidate.replace(' ', 'T')
    if (!/(?:Z|[+-]\d{2}:?\d{2})$/i.test(candidate)) {
      candidate = `${candidate}Z`
    }
  }

  const parsed = Date.parse(candidate)
  return Number.isNaN(parsed) ? null : parsed
}

export function mapHeartbeatStatus(value: unknown): HeartbeatStatusKind {
  const status = toFiniteNumber(value)
  switch (status) {
    case 0:
      return 'down'
    case 1:
      return 'normal'
    case 2:
      return 'pending'
    case 3:
      return 'maintenance'
    default:
      return 'unknown'
  }
}

function parsePing(value: unknown): number | null {
  const ping = toFiniteNumber(value)
  if (ping === null || ping < 0) return null
  return ping
}

export function normalizeHeartbeats(raw: RawHeartbeat[] | null | undefined): StatusHeartbeat[] {
  if (!Array.isArray(raw)) return []

  const heartbeats: StatusHeartbeat[] = []
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue
    const time = parseHeartbeatTime(entry.time)
    if (time === null) continue
    const rawStatus = toFiniteNumber(entry.status)
    heartbeats.push({
      status: mapHeartbeatStatus(entry.status),
      rawStatus,
      time,
      ping: parsePing(entry.ping),
      msg: typeof entry.msg === 'string' ? entry.msg : '',
    })
  }

  return heartbeats.sort((a, b) => a.time - b.time)
}

function flattenMonitors(response: RawStatusPageResponse | null | undefined): RawStatusMonitor[] {
  const groups = Array.isArray(response?.publicGroupList) ? response.publicGroupList : []
  const monitors: RawStatusMonitor[] = []
  for (const group of groups) {
    const monitorList = Array.isArray(group?.monitorList) ? group.monitorList : []
    for (const monitor of monitorList) {
      if (!monitor || monitor.id === undefined || monitor.id === null || String(monitor.id).trim() === '') {
        continue
      }
      monitors.push(monitor)
    }
  }
  return monitors
}

function findMonitorForService(
  monitors: RawStatusMonitor[],
  def: (typeof STATUS_SERVICE_DEFINITIONS)[number],
): RawStatusMonitor | null {
  const aliases = [def.label.toLowerCase(), def.key, ...def.aliases]
  const names = monitors.map((monitor) => ({
    monitor,
    name: typeof monitor.name === 'string' ? monitor.name.trim().toLowerCase() : '',
  }))

  const exact = names.find((entry) => aliases.includes(entry.name))
  if (exact) return exact.monitor

  const startsWith = names.find((entry) => aliases.some((alias) => entry.name.startsWith(alias)))
  if (startsWith) return startsWith.monitor

  const includes = names.find((entry) => aliases.some((alias) => entry.name.includes(alias)))
  return includes ? includes.monitor : null
}

export function buildStatusServices(
  statusPage: RawStatusPageResponse | null | undefined,
  heartbeatResponse: RawHeartbeatResponse | null | undefined,
  now: number,
): StatusServiceView[] {
  const monitors = flattenMonitors(statusPage)
  const usedIds = new Set<string>()
  const availableMonitors = () => monitors.filter((monitor) => !usedIds.has(String(monitor.id)))
  const assignments = new Map<StatusServiceKey, RawStatusMonitor>()

  // First match monitors whose names contain a known service keyword.
  for (const def of STATUS_SERVICE_DEFINITIONS) {
    const monitor = findMonitorForService(availableMonitors(), def)
    if (monitor) {
      assignments.set(def.key, monitor)
      usedIds.add(String(monitor.id))
    }
  }

  // Custom monitor names (e.g. route names without "Codex") still get assigned in
  // API order so all returned monitors keep their exact names and IDs.
  for (const def of STATUS_SERVICE_DEFINITIONS) {
    if (assignments.has(def.key)) continue
    const [monitor] = availableMonitors()
    if (!monitor) break
    assignments.set(def.key, monitor)
    usedIds.add(String(monitor.id))
  }

  const heartbeatList = heartbeatResponse?.heartbeatList ?? {}
  const uptimeList = heartbeatResponse?.uptimeList ?? {}

  return STATUS_SERVICE_DEFINITIONS.map((def) => {
    const monitor = assignments.get(def.key) ?? null
    const monitorId = monitor ? String(monitor.id) : null

    const fallbackLabel = def.label
    const label = monitor && typeof monitor.name === 'string' && monitor.name.trim()
      ? monitor.name.trim()
      : fallbackLabel

    if (monitorId === null) {
      return {
        key: def.key,
        label,
        monitorId: null,
        currentStatus: 'missing',
        ping: null,
        lastCheckedAt: null,
        stale: false,
        availability24: null,
        heartbeats: [],
        accumulating: false,
      }
    }

    const heartbeats = normalizeHeartbeats(heartbeatList[monitorId])
    const latest = heartbeats.length > 0 ? heartbeats[heartbeats.length - 1] : null
    const uptimeValue = toFiniteNumber(uptimeList[`${monitorId}_24`])
    const availability24 = uptimeValue === null ? null : uptimeValue * 100
    const lastCheckedAt = latest ? latest.time : null
    const currentStatus: ServiceStatusKind = latest ? latest.status : 'missing'
    const stale = lastCheckedAt !== null &&
      currentStatus !== 'missing' &&
      now - lastCheckedAt > STATUS_STALE_AFTER_MS

    return {
      key: def.key,
      label,
      monitorId,
      currentStatus,
      ping: latest ? latest.ping : null,
      lastCheckedAt,
      stale,
      availability24,
      heartbeats,
      accumulating: heartbeats.length > 0 && heartbeats.length < STATUS_ACCUMULATING_SAMPLE_THRESHOLD,
    }
  })
}

export function summarizeStatusServices(services: StatusServiceView[]): {
  state: OverallStatusState
  counts: StatusCounts
  hasAnyData: boolean
} {
  const counts: StatusCounts = {
    normal: 0,
    down: 0,
    pending: 0,
    maintenance: 0,
    stale: 0,
    missing: 0,
  }

  for (const service of services) {
    const hasHeartbeat = service.monitorId !== null &&
      service.heartbeats.length > 0 &&
      service.currentStatus !== 'missing' &&
      service.currentStatus !== 'unknown'

    if (!hasHeartbeat) {
      counts.missing += 1
      continue
    }
    if (service.stale) {
      counts.stale += 1
      continue
    }

    switch (service.currentStatus) {
      case 'normal':
        counts.normal += 1
        break
      case 'down':
        counts.down += 1
        break
      case 'pending':
        counts.pending += 1
        break
      case 'maintenance':
        counts.maintenance += 1
        break
      default:
        counts.missing += 1
    }
  }

  const hasAnyData = services.some((service) =>
    service.monitorId !== null &&
    service.heartbeats.length > 0 &&
    service.currentStatus !== 'missing' &&
    service.currentStatus !== 'unknown'
  )

  let state: OverallStatusState
  if (services.length === 0 || !hasAnyData) {
    state = 'empty'
  } else if (counts.down > 0) {
    state = 'outage'
  } else if (counts.stale > 0) {
    state = 'stale'
  } else if (counts.missing > 0) {
    state = 'missing'
  } else if (counts.pending > 0) {
    state = 'pending'
  } else if (counts.maintenance > 0) {
    state = 'maintenance'
  } else if (counts.normal === services.length) {
    state = 'allNormal'
  } else {
    state = 'missing'
  }

  return { state, counts, hasAnyData }
}

export function formatAvailabilityPercent(value: number | null): string | null {
  if (value === null || !Number.isFinite(value)) return null
  const rounded = Math.round(value * 100) / 100
  return `${rounded}%`
}
