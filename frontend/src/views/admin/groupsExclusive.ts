// 分组专属方案（锁定调度）表单辅助：默认值、提交组装与提交前校验。
// 首期仅 anthropic 平台可启用，与 is_exclusive 可见性解耦；
// 校验范围与后端 ValidateExclusiveSchedulingConfig 对齐（唯一校验来源在后端，
// 前端先拦下避免 400）。数值字段与后端同名同单位（分钟/秒/小数），无换算。

export type ExclusiveSchedulingFormState = {
  platform: string;
  exclusive_scheduling_enabled: boolean;
  exclusive_idle_release_minutes: number | string | null;
  exclusive_preempt_idle_minutes: number | string | null;
  exclusive_cooldown_min_seconds: number | string | null;
  exclusive_cooldown_max_seconds: number | string | null;
  exclusive_safety_ratio: number | string | null;
  exclusive_lock_max_concurrency: number | string | null;
  exclusive_lock_concurrency_min: number | string | null;
  exclusive_lock_concurrency_max: number | string | null;
  exclusive_idle_release_min_minutes: number | string | null;
  exclusive_idle_release_max_minutes: number | string | null;
  exclusive_rpm_min: number | string | null;
  exclusive_rpm_max: number | string | null;
};

export const exclusiveSchedulingDefaults = {
  exclusive_scheduling_enabled: false,
  exclusive_idle_release_minutes: 12,
  exclusive_preempt_idle_minutes: 3,
  exclusive_cooldown_min_seconds: 60,
  exclusive_cooldown_max_seconds: 3600,
  exclusive_safety_ratio: 0.85,
  exclusive_lock_max_concurrency: 5,
  exclusive_lock_concurrency_min: 4,
  exclusive_lock_concurrency_max: 8,
  exclusive_idle_release_min_minutes: 8,
  exclusive_idle_release_max_minutes: 16,
  exclusive_rpm_min: 10,
  exclusive_rpm_max: 20,
} as const;

export const isExclusiveSchedulingPlatform = (platform: string): boolean =>
  platform === "anthropic";

// 平台切换到非 anthropic / 关闭弹窗时重置为默认值（开关强制关）。
export const resetExclusiveSchedulingFormState = (
  form: ExclusiveSchedulingFormState,
): void => {
  form.exclusive_scheduling_enabled =
    exclusiveSchedulingDefaults.exclusive_scheduling_enabled;
  form.exclusive_idle_release_minutes =
    exclusiveSchedulingDefaults.exclusive_idle_release_minutes;
  form.exclusive_preempt_idle_minutes =
    exclusiveSchedulingDefaults.exclusive_preempt_idle_minutes;
  form.exclusive_cooldown_min_seconds =
    exclusiveSchedulingDefaults.exclusive_cooldown_min_seconds;
  form.exclusive_cooldown_max_seconds =
    exclusiveSchedulingDefaults.exclusive_cooldown_max_seconds;
  form.exclusive_safety_ratio =
    exclusiveSchedulingDefaults.exclusive_safety_ratio;
  form.exclusive_lock_max_concurrency =
    exclusiveSchedulingDefaults.exclusive_lock_max_concurrency;
  form.exclusive_lock_concurrency_min = exclusiveSchedulingDefaults.exclusive_lock_concurrency_min;
  form.exclusive_lock_concurrency_max = exclusiveSchedulingDefaults.exclusive_lock_concurrency_max;
  form.exclusive_idle_release_min_minutes = exclusiveSchedulingDefaults.exclusive_idle_release_min_minutes;
  form.exclusive_idle_release_max_minutes = exclusiveSchedulingDefaults.exclusive_idle_release_max_minutes;
  form.exclusive_rpm_min = exclusiveSchedulingDefaults.exclusive_rpm_min;
  form.exclusive_rpm_max = exclusiveSchedulingDefaults.exclusive_rpm_max;
};

const toFiniteNumber = (
  value: number | string | null | undefined,
): number | null => {
  if (value === null || value === undefined || value === "") {
    return null;
  }
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
};

const isIntegerInRange = (
  value: number | null,
  min: number,
  max: number,
): boolean =>
  value !== null && Number.isInteger(value) && value >= min && value <= max;

// 提交前校验：仅 anthropic 平台且开关开启时校验（与后端一致，关闭时后端
// 只做归一化清洗）。返回 null 表示通过，否则返回错误信息的 i18n key
//（相对 admin.groups.exclusiveScheduling 前缀）。
export const validateExclusiveSchedulingFormState = (
  form: ExclusiveSchedulingFormState,
): string | null => {
  if (!isExclusiveSchedulingPlatform(form.platform) || !form.exclusive_scheduling_enabled) {
    return null;
  }
  const idleRelease = toFiniteNumber(form.exclusive_idle_release_minutes);
  if (!isIntegerInRange(idleRelease, 1, 120)) {
    return "idleReleaseRangeError";
  }
  const preemptIdle = toFiniteNumber(form.exclusive_preempt_idle_minutes);
  if (!isIntegerInRange(preemptIdle, 1, idleRelease as number)) {
    return "preemptIdleRangeError";
  }
  const cooldownMin = toFiniteNumber(form.exclusive_cooldown_min_seconds);
  if (!isIntegerInRange(cooldownMin, 0, 86400)) {
    return "cooldownMinRangeError";
  }
  const cooldownMax = toFiniteNumber(form.exclusive_cooldown_max_seconds);
  if (!isIntegerInRange(cooldownMax, cooldownMin as number, 86400)) {
    return "cooldownMaxRangeError";
  }
  const safetyRatio = toFiniteNumber(form.exclusive_safety_ratio);
  if (safetyRatio === null || safetyRatio <= 0 || safetyRatio > 1) {
    return "safetyRatioRangeError";
  }
  const lockMaxConcurrency = toFiniteNumber(
    form.exclusive_lock_max_concurrency,
  );
  if (!isIntegerInRange(lockMaxConcurrency, 0, 100)) {
    return "lockMaxConcurrencyRangeError";
  }
  // 随机区间：两端同为 0=未配置回退固定值；其余须 1<=min<=max<=上限。
  const ranges: Array<[number | string | null, number | string | null, number]> = [
    [form.exclusive_lock_concurrency_min, form.exclusive_lock_concurrency_max, 100],
    [form.exclusive_idle_release_min_minutes, form.exclusive_idle_release_max_minutes, 120],
    [form.exclusive_rpm_min, form.exclusive_rpm_max, 1000],
  ];
  for (const [rawMin, rawMax, cap] of ranges) {
    const rangeMin = toFiniteNumber(rawMin);
    const rangeMax = toFiniteNumber(rawMax);
    if (rangeMin === 0 && rangeMax === 0) continue;
    if (
      !isIntegerInRange(rangeMin, 1, cap) ||
      !isIntegerInRange(rangeMax, rangeMin as number, cap)
    ) {
      return "randomRangeError";
    }
  }
  return null;
};

// 提交组装：非 anthropic 平台开关强制关；数值字段统一转 number，
// 清空输入框产生的 "" / 非法值回落默认值，避免后端 *int/*float64 反序列化 400
//（关闭开关时不走校验，但字段仍随请求发送）。
export const exclusiveSchedulingRequestFields = (
  form: ExclusiveSchedulingFormState,
) => {
  const numberOrDefault = (
    value: number | string | null,
    fallback: number,
  ): number => toFiniteNumber(value) ?? fallback;
  return {
    exclusive_scheduling_enabled:
      isExclusiveSchedulingPlatform(form.platform) &&
      form.exclusive_scheduling_enabled,
    exclusive_idle_release_minutes: numberOrDefault(
      form.exclusive_idle_release_minutes,
      exclusiveSchedulingDefaults.exclusive_idle_release_minutes,
    ),
    exclusive_preempt_idle_minutes: numberOrDefault(
      form.exclusive_preempt_idle_minutes,
      exclusiveSchedulingDefaults.exclusive_preempt_idle_minutes,
    ),
    exclusive_cooldown_min_seconds: numberOrDefault(
      form.exclusive_cooldown_min_seconds,
      exclusiveSchedulingDefaults.exclusive_cooldown_min_seconds,
    ),
    exclusive_cooldown_max_seconds: numberOrDefault(
      form.exclusive_cooldown_max_seconds,
      exclusiveSchedulingDefaults.exclusive_cooldown_max_seconds,
    ),
    exclusive_safety_ratio: numberOrDefault(
      form.exclusive_safety_ratio,
      exclusiveSchedulingDefaults.exclusive_safety_ratio,
    ),
    exclusive_lock_max_concurrency: numberOrDefault(
      form.exclusive_lock_max_concurrency,
      exclusiveSchedulingDefaults.exclusive_lock_max_concurrency,
    ),
    exclusive_lock_concurrency_min: numberOrDefault(
      form.exclusive_lock_concurrency_min,
      exclusiveSchedulingDefaults.exclusive_lock_concurrency_min,
    ),
    exclusive_lock_concurrency_max: numberOrDefault(
      form.exclusive_lock_concurrency_max,
      exclusiveSchedulingDefaults.exclusive_lock_concurrency_max,
    ),
    exclusive_idle_release_min_minutes: numberOrDefault(
      form.exclusive_idle_release_min_minutes,
      exclusiveSchedulingDefaults.exclusive_idle_release_min_minutes,
    ),
    exclusive_idle_release_max_minutes: numberOrDefault(
      form.exclusive_idle_release_max_minutes,
      exclusiveSchedulingDefaults.exclusive_idle_release_max_minutes,
    ),
    exclusive_rpm_min: numberOrDefault(
      form.exclusive_rpm_min,
      exclusiveSchedulingDefaults.exclusive_rpm_min,
    ),
    exclusive_rpm_max: numberOrDefault(
      form.exclusive_rpm_max,
      exclusiveSchedulingDefaults.exclusive_rpm_max,
    ),
  };
};
