import { apiClient } from '../client'

export interface NotificationWebhookSettings {
  enabled: boolean
  webhook_url: string
  has_secret: boolean
  version: string
  encryption_key_configured: boolean
}

export interface UpdateNotificationWebhookSettings {
  enabled: boolean
  webhook_url: string
  secret: string
  clear_secret: boolean
  version: string
}

export interface NotificationWebhookDelivery {
  id: number
  event_id: string
  event_type: string
  order_id: number
  status: 'pending' | 'delivering' | 'delivered' | 'failed' | 'skipped'
  attempts: number
  last_status_code: number
  last_error: string
  created_at: string
  finished_at: string | null
}

export async function getNotificationWebhookSettings(): Promise<NotificationWebhookSettings> {
  const { data } = await apiClient.get<NotificationWebhookSettings>('/admin/settings/notification-webhook')
  return data
}

export async function updateNotificationWebhookSettings(input: UpdateNotificationWebhookSettings): Promise<NotificationWebhookSettings> {
  const { data } = await apiClient.put<NotificationWebhookSettings>('/admin/settings/notification-webhook', input)
  return data
}

export async function listNotificationWebhookDeliveries(): Promise<NotificationWebhookDelivery[]> {
  const { data } = await apiClient.get<NotificationWebhookDelivery[]>('/admin/settings/notification-webhook/deliveries')
  return data
}

export async function testNotificationWebhook(): Promise<void> {
  await apiClient.post('/admin/settings/notification-webhook/test')
}

export interface AdminNotificationSettings {
  enabled: boolean
  recharge_enabled: boolean
  login_enabled: boolean
  webhook_enabled: boolean
  email_enabled: boolean
  email_recipients: string[]
  webhook_configured: boolean
}

export interface UpdateAdminNotificationSettings {
  enabled: boolean
  recharge_enabled: boolean
  login_enabled: boolean
  webhook_enabled: boolean
  email_enabled: boolean
  email_recipients: string[]
}

export async function getAdminNotificationSettings(): Promise<AdminNotificationSettings> {
  const { data } = await apiClient.get<AdminNotificationSettings>('/admin/settings/admin-notification')
  return data
}

export async function updateAdminNotificationSettings(input: UpdateAdminNotificationSettings): Promise<AdminNotificationSettings> {
  const { data } = await apiClient.put<AdminNotificationSettings>('/admin/settings/admin-notification', input)
  return data
}
