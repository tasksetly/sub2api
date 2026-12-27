interface RedeemHistoryValue {
  type: string
  value: number
  validity_days?: number
  group_name?: string
}

// Short codes have no preview so the displayed prefix is never the full code.
export function formatRedeemCodePreview(code: string): string {
  const characters = Array.from(code)
  return characters.length > 8 ? `${characters.slice(0, 8).join('')}...` : ''
}

export function formatRedeemHistoryValue(item: RedeemHistoryValue, t: (key: string) => string): string {
  if (item.type === 'subscription') {
    const days = item.validity_days || Math.round(item.value)
    return `${days}${t('redeem.days')}${item.group_name ? ` - ${item.group_name}` : ''}`
  }
  const sign = item.value >= 0 ? '+' : ''
  if (item.type === 'balance' || item.type === 'admin_balance') {
    return `${sign}￥${item.value.toFixed(2)}`
  }
  return `${sign}${item.value} ${t('redeem.requests')}`
}
