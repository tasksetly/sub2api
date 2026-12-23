export const STATUS_PAGE_BASE_URL = 'https://status.tasksetly.com'
export const STATUS_PAGE_SLUG = 'tasksetly'
export const STATUS_PAGE_PUBLIC_URL = STATUS_PAGE_BASE_URL
export const STATUS_PAGE_API_URL = `${STATUS_PAGE_BASE_URL}/api/status-page/${STATUS_PAGE_SLUG}`
export const STATUS_PAGE_HEARTBEAT_API_URL = `${STATUS_PAGE_BASE_URL}/api/status-page/heartbeat/${STATUS_PAGE_SLUG}`

const REQUEST_TIMEOUT_MS = 15000

export interface RawStatusMonitor {
  id?: string | number | null
  name?: string | null
}

export interface RawStatusGroup {
  name?: string | null
  monitorList?: RawStatusMonitor[] | null
}

export interface RawStatusPageResponse {
  publicGroupList?: RawStatusGroup[] | null
}

export interface RawHeartbeat {
  status?: string | number | null
  time?: string | number | null
  ping?: string | number | null
  msg?: string | null
}

export interface RawHeartbeatResponse {
  heartbeatList?: Record<string, RawHeartbeat[] | null | undefined> | null
  uptimeList?: Record<string, string | number | null | undefined> | null
}

async function fetchPublicJson<T>(url: string): Promise<T> {
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS)

  try {
    const response = await fetch(url, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      cache: 'no-store',
      signal: controller.signal,
    })
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`)
    }

    const data: unknown = await response.json()
    if (data === null || typeof data !== 'object') {
      throw new Error('Invalid JSON response')
    }
    return data as T
  } finally {
    window.clearTimeout(timeout)
  }
}

export function fetchStatusPage(): Promise<RawStatusPageResponse> {
  return fetchPublicJson<RawStatusPageResponse>(STATUS_PAGE_API_URL)
}

export function fetchStatusHeartbeats(): Promise<RawHeartbeatResponse> {
  return fetchPublicJson<RawHeartbeatResponse>(STATUS_PAGE_HEARTBEAT_API_URL)
}
