import { describe, expect, it } from "vitest";

import {
  exclusiveSchedulingDefaults,
  exclusiveSchedulingRequestFields,
  isExclusiveSchedulingPlatform,
  resetExclusiveSchedulingFormState,
  validateExclusiveSchedulingFormState,
  type ExclusiveSchedulingFormState,
} from "../groupsExclusive";

const formState = (
  overrides: Partial<ExclusiveSchedulingFormState> = {},
): ExclusiveSchedulingFormState => ({
  platform: "anthropic",
  exclusive_scheduling_enabled: true,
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
  ...overrides,
});

describe("isExclusiveSchedulingPlatform", () => {
  it("only supports anthropic in the first phase", () => {
    expect(isExclusiveSchedulingPlatform("anthropic")).toBe(true);
    for (const platform of ["openai", "gemini", "grok", "antigravity", "composite"]) {
      expect(isExclusiveSchedulingPlatform(platform)).toBe(false);
    }
  });
});

describe("validateExclusiveSchedulingFormState", () => {
  it("passes valid enabled configurations including boundary values", () => {
    expect(validateExclusiveSchedulingFormState(formState())).toBeNull();
    expect(
      validateExclusiveSchedulingFormState(
        formState({
          exclusive_idle_release_minutes: 120,
          exclusive_preempt_idle_minutes: 120,
          exclusive_cooldown_min_seconds: 0,
          exclusive_cooldown_max_seconds: 86400,
          exclusive_safety_ratio: 1,
          exclusive_lock_max_concurrency: 0,
        }),
      ),
    ).toBeNull();
  });

  it("skips validation when disabled or on unsupported platforms", () => {
    expect(
      validateExclusiveSchedulingFormState(
        formState({
          exclusive_scheduling_enabled: false,
          exclusive_idle_release_minutes: 999,
        }),
      ),
    ).toBeNull();
    expect(
      validateExclusiveSchedulingFormState(
        formState({ platform: "openai", exclusive_idle_release_minutes: 999 }),
      ),
    ).toBeNull();
  });

  it("rejects out-of-range values with the matching error key", () => {
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_idle_release_minutes: 0 }),
      ),
    ).toBe("idleReleaseRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_idle_release_minutes: 121 }),
      ),
    ).toBe("idleReleaseRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_idle_release_minutes: "" }),
      ),
    ).toBe("idleReleaseRangeError");
    // 抢占阈值不得超过空闲释放
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_preempt_idle_minutes: 13 }),
      ),
    ).toBe("preemptIdleRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_cooldown_min_seconds: -1 }),
      ),
    ).toBe("cooldownMinRangeError");
    // 冷却上限不得小于下限
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_cooldown_max_seconds: 59 }),
      ),
    ).toBe("cooldownMaxRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_safety_ratio: 0 }),
      ),
    ).toBe("safetyRatioRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_safety_ratio: 1.01 }),
      ),
    ).toBe("safetyRatioRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_lock_max_concurrency: 101 }),
      ),
    ).toBe("lockMaxConcurrencyRangeError");
    expect(
      validateExclusiveSchedulingFormState(
        formState({ exclusive_lock_max_concurrency: 1.5 }),
      ),
    ).toBe("lockMaxConcurrencyRangeError");
  });
});

describe("exclusiveSchedulingRequestFields", () => {
  it("passes through enabled anthropic configuration", () => {
    expect(exclusiveSchedulingRequestFields(formState())).toEqual({
      exclusive_scheduling_enabled: true,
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
    });
  });

  it("forces the switch off on non-anthropic platforms", () => {
    expect(
      exclusiveSchedulingRequestFields(formState({ platform: "openai" }))
        .exclusive_scheduling_enabled,
    ).toBe(false);
  });

  it("falls back to defaults for cleared or invalid numeric inputs", () => {
    const fields = exclusiveSchedulingRequestFields(
      formState({
        exclusive_scheduling_enabled: false,
        exclusive_idle_release_minutes: "",
        exclusive_safety_ratio: null,
      }),
    );
    expect(fields.exclusive_idle_release_minutes).toBe(
      exclusiveSchedulingDefaults.exclusive_idle_release_minutes,
    );
    expect(fields.exclusive_safety_ratio).toBe(
      exclusiveSchedulingDefaults.exclusive_safety_ratio,
    );
  });
});

describe("resetExclusiveSchedulingFormState", () => {
  it("restores defaults and turns the switch off", () => {
    const form = formState({
      exclusive_idle_release_minutes: 30,
      exclusive_safety_ratio: 0.5,
    });
    resetExclusiveSchedulingFormState(form);
    expect(form.exclusive_scheduling_enabled).toBe(false);
    expect(form.exclusive_idle_release_minutes).toBe(12);
    expect(form.exclusive_preempt_idle_minutes).toBe(3);
    expect(form.exclusive_cooldown_min_seconds).toBe(60);
    expect(form.exclusive_cooldown_max_seconds).toBe(3600);
    expect(form.exclusive_safety_ratio).toBe(0.85);
    expect(form.exclusive_lock_max_concurrency).toBe(5);
  });
});
