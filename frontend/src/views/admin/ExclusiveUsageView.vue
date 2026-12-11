<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- 筛选：专属分组 + 时间范围 -->
      <div class="card p-4">
        <div class="flex flex-wrap items-end gap-4">
          <div class="min-w-56">
            <label class="input-label">{{ t("admin.exclusiveUsage.group") }}</label>
            <Select
              v-model="selectedGroupId"
              :options="groupOptions"
              :placeholder="t('admin.exclusiveUsage.selectGroup')"
              :disabled="groupsLoading || groupOptions.length === 0"
              :searchable="false"
            />
          </div>
          <div class="w-40">
            <label class="input-label">{{ t("admin.exclusiveUsage.timeRange") }}</label>
            <Select
              v-model="selectedHours"
              :options="hoursOptions"
              :searchable="false"
            />
          </div>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loading || selectedGroupId === null"
            @click="loadUsage"
          >
            {{ t("common.refresh") }}
          </button>
        </div>
        <p
          v-if="!groupsLoading && groupOptions.length === 0"
          class="mt-3 text-sm text-gray-500 dark:text-gray-400"
        >
          {{ t("admin.exclusiveUsage.noExclusiveGroups") }}
        </p>
      </div>

      <!-- 账号用量表 -->
      <div class="card overflow-hidden">
        <div
          v-if="groupsLoading || loading"
          class="p-8 text-center text-sm text-gray-500 dark:text-gray-400"
        >
          {{ t("common.loading") }}
        </div>
        <div
          v-else-if="accounts.length === 0"
          class="p-8 text-center text-sm text-gray-500 dark:text-gray-400"
        >
          {{ t("admin.exclusiveUsage.emptyAccounts") }}
        </div>
        <div v-else class="overflow-x-auto">
          <table class="w-full text-sm">
            <thead class="bg-gray-50 dark:bg-dark-800">
              <tr class="text-left text-xs uppercase tracking-wide text-gray-500 dark:text-gray-400">
                <th class="px-4 py-3 font-medium">{{ t("admin.exclusiveUsage.account") }}</th>
                <th class="px-4 py-3 font-medium">{{ t("admin.exclusiveUsage.status") }}</th>
                <th class="px-4 py-3 text-right font-medium">{{ t("admin.exclusiveUsage.requests") }}</th>
                <th class="px-4 py-3 text-right font-medium">{{ t("admin.exclusiveUsage.inputTokens") }}</th>
                <th class="px-4 py-3 text-right font-medium">{{ t("admin.exclusiveUsage.outputTokens") }}</th>
                <th class="px-4 py-3 text-right font-medium">{{ t("admin.exclusiveUsage.totalCost") }}</th>
                <th class="px-4 py-3 text-right font-medium">{{ t("admin.exclusiveUsage.peakConcurrency") }}</th>
                <th class="px-4 py-3 font-medium">{{ t("admin.exclusiveUsage.utilization") }}</th>
                <th class="px-4 py-3 font-medium">{{ t("admin.exclusiveUsage.hourlyTrend") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="account in accounts"
                :key="account.account_id"
                class="border-t border-gray-100 dark:border-dark-700"
              >
                <td class="px-4 py-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ account.name }}</div>
                  <div class="text-xs text-gray-500 dark:text-gray-400">
                    #{{ account.account_id }} · {{ account.platform }}
                  </div>
                </td>
                <td class="px-4 py-3 text-gray-700 dark:text-gray-300">{{ account.status }}</td>
                <td class="px-4 py-3 text-right tabular-nums">{{ formatNumberLocaleString(account.requests) }}</td>
                <td class="px-4 py-3 text-right tabular-nums">{{ formatNumberLocaleString(account.input_tokens) }}</td>
                <td class="px-4 py-3 text-right tabular-nums">{{ formatNumberLocaleString(account.output_tokens) }}</td>
                <td class="px-4 py-3 text-right tabular-nums">${{ formatCostFixed(account.total_cost) }}</td>
                <td class="px-4 py-3 text-right tabular-nums">{{ account.peak_concurrency }}</td>
                <td class="px-4 py-3">
                  <!-- utilization 为 null 表示无采样数据，显示 unknown，绝不能按 0% 展示 -->
                  <span
                    v-if="account.utilization === null"
                    class="text-gray-500 dark:text-gray-400"
                    data-testid="utilization-unknown"
                  >
                    {{ t("admin.exclusiveUsage.utilizationUnknown") }}
                  </span>
                  <!-- 后端 utilization 为 0-1 小数，展示时换算为百分比 -->
                  <span v-else class="tabular-nums" data-testid="utilization-value">
                    {{ (account.utilization * 100).toFixed(1) }}%
                  </span>
                  <div
                    v-if="account.sampled_at"
                    class="text-xs text-gray-400 dark:text-gray-500"
                    :title="account.sampled_at"
                  >
                    {{ t("admin.exclusiveUsage.sampledAt") }}: {{ formatSampledAt(account.sampled_at) }}
                  </div>
                </td>
                <td class="px-4 py-3">
                  <!-- 每账号小时趋势：请求数条形（高度按本账号峰值归一） -->
                  <div
                    v-if="account.hourly.length > 0"
                    class="flex h-10 items-end gap-px"
                    data-testid="hourly-trend"
                  >
                    <div
                      v-for="point in account.hourly"
                      :key="point.hour"
                      class="w-1.5 shrink-0 rounded-t bg-primary-500/70 dark:bg-primary-400/70"
                      :style="{ height: `${hourlyBarHeight(account, point.requests)}%` }"
                      :title="`${formatHour(point.hour)} · ${t('admin.exclusiveUsage.requests')}: ${point.requests} · $${formatCostFixed(point.total_cost)} · ${t('admin.exclusiveUsage.peakConcurrency')}: ${point.peak_concurrency}`"
                    />
                  </div>
                  <span v-else class="text-gray-400 dark:text-gray-500">-</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import AppLayout from "@/components/layout/AppLayout.vue";
import Select from "@/components/common/Select.vue";
import { adminAPI } from "@/api/admin";
import type {
  ExclusiveUsageAccount,
  ExclusiveUsageHours,
} from "@/api/admin/exclusiveUsage";
import { useAppStore } from "@/stores/app";
import { extractApiErrorMessage } from "@/utils/apiError";
import { formatCostFixed, formatNumberLocaleString } from "@/utils/format";
import type { AdminGroup } from "@/types";

const { t } = useI18n();
const appStore = useAppStore();

const groupsLoading = ref(false);
const loading = ref(false);
const exclusiveGroups = ref<AdminGroup[]>([]);
const selectedGroupId = ref<number | null>(null);
const selectedHours = ref<ExclusiveUsageHours>(24);
const accounts = ref<ExclusiveUsageAccount[]>([]);

const groupOptions = computed(() =>
  exclusiveGroups.value.map((group) => ({
    value: group.id,
    label: group.name,
  })),
);

const hoursOptions = computed(() => [
  { value: 24, label: t("admin.exclusiveUsage.last24Hours") },
  { value: 72, label: t("admin.exclusiveUsage.last72Hours") },
  { value: 168, label: t("admin.exclusiveUsage.last168Hours") },
]);

// 小时条形高度：按本账号小时请求峰值归一，最小 4% 保证非零可见。
const hourlyBarHeight = (
  account: ExclusiveUsageAccount,
  requests: number,
): number => {
  const peak = Math.max(...account.hourly.map((point) => point.requests), 0);
  if (peak <= 0 || requests <= 0) {
    return 4;
  }
  return Math.max(4, Math.round((requests / peak) * 100));
};

const formatHour = (hour: string): string => {
  const date = new Date(hour);
  return Number.isNaN(date.getTime()) ? hour : date.toLocaleString();
};

const formatSampledAt = (sampledAt: string): string => {
  const date = new Date(sampledAt);
  return Number.isNaN(date.getTime()) ? sampledAt : date.toLocaleString();
};

// 防止快速切换分组/时间范围时旧响应覆盖新结果。
let loadSeq = 0;

const loadUsage = async () => {
  if (selectedGroupId.value === null) {
    accounts.value = [];
    return;
  }
  const seq = ++loadSeq;
  loading.value = true;
  try {
    const data = await adminAPI.exclusiveUsage.getExclusiveUsage(
      selectedGroupId.value,
      selectedHours.value,
    );
    if (seq !== loadSeq) {
      return;
    }
    accounts.value = data.accounts ?? [];
  } catch (error) {
    if (seq !== loadSeq) {
      return;
    }
    accounts.value = [];
    appStore.showError(
      extractApiErrorMessage(error, t("admin.exclusiveUsage.loadFailed")),
    );
  } finally {
    if (seq === loadSeq) {
      loading.value = false;
    }
  }
};

const loadGroups = async () => {
  groupsLoading.value = true;
  try {
    const groups = await adminAPI.groups.getAllIncludingInactive();
    exclusiveGroups.value = groups.filter(
      (group) => group.exclusive_scheduling_enabled,
    );
    if (exclusiveGroups.value.length > 0) {
      selectedGroupId.value = exclusiveGroups.value[0].id;
    }
  } catch (error) {
    appStore.showError(
      extractApiErrorMessage(error, t("admin.exclusiveUsage.loadFailed")),
    );
  } finally {
    groupsLoading.value = false;
  }
};

watch([selectedGroupId, selectedHours], () => {
  loadUsage();
});

onMounted(loadGroups);
</script>
