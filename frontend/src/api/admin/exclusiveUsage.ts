/**
 * Admin Exclusive Usage API endpoints
 * 专属方案（锁定调度）分组的账号用量看板
 */

import { apiClient } from '../client'

// ==================== Types ====================

export interface ExclusiveUsageHourlyPoint {
  hour: string
  requests: number
  total_cost: number
  peak_concurrency: number
}

export interface ExclusiveUsageAccount {
  account_id: number
  name: string
  platform: string
  status: string
  requests: number
  input_tokens: number
  output_tokens: number
  total_cost: number
  peak_concurrency: number
  // 0-1 小数；null = 无采样数据（unknown），不得按 0% 展示
  utilization: number | null
  sampled_at: string | null
  hourly: ExclusiveUsageHourlyPoint[]
}

export interface ExclusiveUsageResponse {
  group_id: number
  hours: number
  accounts: ExclusiveUsageAccount[]
}

export type ExclusiveUsageHours = 24 | 72 | 168

/**
 * Get per-account usage for an exclusive-scheduling group
 * @param groupId - Group ID (exclusive_scheduling_enabled groups only)
 * @param hours - Time window in hours (24 / 72 / 168)
 */
export async function getExclusiveUsage(
  groupId: number,
  hours: ExclusiveUsageHours
): Promise<ExclusiveUsageResponse> {
  const { data } = await apiClient.get<ExclusiveUsageResponse>('/admin/exclusive-usage', {
    params: {
      group_id: groupId,
      hours
    }
  })
  return data
}

export const exclusiveUsageAPI = {
  getExclusiveUsage
}

export default exclusiveUsageAPI
