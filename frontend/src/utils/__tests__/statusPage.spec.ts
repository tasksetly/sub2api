import { describe, expect, it } from 'vitest'
import {
  buildStatusGroups,
  buildStatusServices,
  formatAvailabilityPercent,
  mapHeartbeatStatus,
  parseHeartbeatTime,
  summarizeStatusServices,
} from '../statusPage'

function statusPageResponse() {
  return {
    publicGroupList: [
      {
        monitorList: [
          { id: 1, name: 'Claude' },
          { id: 2, name: 'GPT' },
          { id: 3, name: 'Codex' },
          { id: 4, name: 'Gemini' },
        ],
      },
    ],
  }
}

describe('statusPage helpers', () => {
  it('parses timezone-less heartbeat times as UTC', () => {
    expect(parseHeartbeatTime('2026-12-23 09:50:00')).toBe(Date.UTC(2026, 11, 23, 9, 50, 0))
    expect(parseHeartbeatTime('2026-12-23T09:50:00Z')).toBe(Date.UTC(2026, 11, 23, 9, 50, 0))
    expect(parseHeartbeatTime('2026-12-23 17:50:00+08:00')).toBe(Date.UTC(2026, 11, 23, 9, 50, 0))
    expect(parseHeartbeatTime('not-a-date')).toBeNull()
  })

  it('maps Uptime Kuma status codes', () => {
    expect(mapHeartbeatStatus(0)).toBe('down')
    expect(mapHeartbeatStatus(1)).toBe('normal')
    expect(mapHeartbeatStatus(2)).toBe('pending')
    expect(mapHeartbeatStatus(3)).toBe('maintenance')
    expect(mapHeartbeatStatus(99)).toBe('unknown')
  })

  it('picks the latest heartbeat by time and reads 24h uptime', () => {
    const now = Date.UTC(2026, 11, 23, 10, 0, 0)
    const services = buildStatusServices(
      statusPageResponse(),
      {
        heartbeatList: {
          '1': [
            { status: 1, time: '2026-12-23 09:50:00', ping: 120 },
            { status: 0, time: '2026-12-23 09:58:00', ping: 50 },
          ],
          '2': [{ status: 1, time: '2026-12-23 09:39:00', ping: 80 }],
          '3': [{ status: 1, time: '2026-12-23 09:55:00', ping: 0 }],
          '4': [{ status: 3, time: '2026-12-23 09:56:00', ping: 30 }],
        },
        uptimeList: { '1_24': 0.995, '3_24': 1 },
      },
      now,
    )

    expect(services.map((service) => service.label)).toEqual(['Claude', 'GPT', 'Codex', 'Gemini'])
    expect(services[0].currentStatus).toBe('down')
    expect(services[0].ping).toBe(50)
    expect(services[0].availability24).toBeCloseTo(99.5)
    expect(services[0].heartbeats).toHaveLength(2)
    expect(services[0].heartbeats[0].time).toBeLessThan(services[0].heartbeats[1].time)
    expect(services[0].stale).toBe(false)

    expect(services[1].stale).toBe(true)
    expect(services[2].ping).toBe(0)
    expect(services[2].availability24).toBe(100)
    expect(services[3].currentStatus).toBe('maintenance')
  })

  it('uses custom monitor names from the API in API order', () => {
    const now = Date.UTC(2026, 11, 23, 10, 0, 0)
    const services = buildStatusServices(
      {
        publicGroupList: [
          {
            monitorList: [
              { id: 1, name: 'Claude Max 满血版 · 0.8x' },
              { id: 2, name: 'ChatGPT-企业级高速 · 0.11x' },
              { id: 3, name: '🔥【特惠】Plus 满血路线｜原汁原味不降智·日常首选 · 0.06x' },
              { id: 4, name: 'Gemini Ultra · 0.5x' },
            ],
          },
        ],
      },
      {
        heartbeatList: {
          '1': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
          '2': [{ status: 1, time: '2026-12-23 09:55:00', ping: 20 }],
          '3': [{ status: 1, time: '2026-12-23 09:55:00', ping: 30 }],
          '4': [{ status: 1, time: '2026-12-23 09:55:00', ping: 40 }],
        },
        uptimeList: {},
      },
      now,
    )

    expect(services.map((service) => service.label)).toEqual([
      'Claude Max 满血版 · 0.8x',
      'ChatGPT-企业级高速 · 0.11x',
      '🔥【特惠】Plus 满血路线｜原汁原味不降智·日常首选 · 0.06x',
      'Gemini Ultra · 0.5x',
    ])
    expect(services[2].monitorId).toBe('3')
    expect(services[2].currentStatus).toBe('normal')
    expect(services[2].ping).toBe(30)
  })

  it('renders every group and monitor dynamically from the status page API', () => {
    const now = Date.UTC(2026, 11, 23, 10, 0, 0)
    const groups = buildStatusGroups(
      {
        publicGroupList: [
          {
            id: 3,
            name: 'API 服务',
            monitorList: [
              { id: 1, name: 'Claude Max 满血版 · 0.8x' },
              { id: 4, name: 'Gemini Ultra · 0.5x' },
            ],
          },
          {
            id: 5,
            name: '其他服务',
            monitorList: [
              { id: 7, name: '自定义服务' },
            ],
          },
        ],
      },
      {
        heartbeatList: {
          '1': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
          '4': [{ status: 1, time: '2026-12-23 09:55:00', ping: 20 }],
          '7': [{ status: 2, time: '2026-12-23 09:56:00', ping: 30 }],
        },
        uptimeList: { '7_24': 0.98 },
      },
      now,
    )

    expect(groups.map((group) => group.name)).toEqual(['API 服务', '其他服务'])
    expect(groups[0].services.map((service) => service.label)).toEqual([
      'Claude Max 满血版 · 0.8x',
      'Gemini Ultra · 0.5x',
    ])
    expect(groups[1].services[0].label).toBe('自定义服务')
    expect(groups[1].services[0].monitorId).toBe('7')
    expect(groups[1].services[0].currentStatus).toBe('pending')
    expect(groups[1].services[0].availability24).toBeCloseTo(98)
  })

  it('marks monitors without heartbeats as missing and skips groups without monitors', () => {
    const now = Date.UTC(2026, 11, 23, 10, 0, 0)
    const services = buildStatusServices(
      {
        publicGroupList: [
          { name: 'Empty group', monitorList: [] },
          { name: 'API 服务', monitorList: [{ id: 1, name: 'Claude' }] },
        ],
      },
      { heartbeatList: { '1': [] }, uptimeList: {} },
      now,
    )

    expect(services).toHaveLength(1)
    expect(services[0].currentStatus).toBe('missing')
    expect(services[0].lastCheckedAt).toBeNull()
  })

  it('computes overall status from all four services', () => {
    const now = Date.UTC(2026, 11, 23, 10, 0, 0)
    const build = (heartbeats: Record<string, unknown[]>) =>
      buildStatusServices(statusPageResponse(), { heartbeatList: heartbeats, uptimeList: {} }, now)

    const allNormal = build({
      '1': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '2': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '3': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '4': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
    })
    expect(summarizeStatusServices(allNormal).state).toBe('allNormal')

    const missingOne = build({
      '1': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '2': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '3': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
    })
    expect(summarizeStatusServices(missingOne).state).toBe('missing')

    const staleOne = build({
      '1': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '2': [{ status: 1, time: '2026-12-23 09:30:00', ping: 10 }],
      '3': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '4': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
    })
    expect(summarizeStatusServices(staleOne).state).toBe('stale')

    const downOne = build({
      '1': [{ status: 0, time: '2026-12-23 09:55:00', ping: 10 }],
      '2': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '3': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
      '4': [{ status: 1, time: '2026-12-23 09:55:00', ping: 10 }],
    })
    expect(summarizeStatusServices(downOne).state).toBe('outage')

    const empty = build({})
    expect(summarizeStatusServices(empty).state).toBe('empty')
  })

  it('formats 24h uptime percentages', () => {
    expect(formatAvailabilityPercent(99.5)).toBe('99.5%')
    expect(formatAvailabilityPercent(99.999)).toBe('100%')
    expect(formatAvailabilityPercent(null)).toBeNull()
  })
})
