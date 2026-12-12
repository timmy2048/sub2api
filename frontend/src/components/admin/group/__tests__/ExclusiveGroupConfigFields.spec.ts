import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import ExclusiveGroupConfigFields from "../ExclusiveGroupConfigFields.vue";

vi.mock("vue-i18n", async () => {
  const actual = await vi.importActual<typeof import("vue-i18n")>("vue-i18n");
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  };
});

const baseProps = {
  idPrefix: "create-group-exclusive",
  platform: "anthropic" as const,
  enabled: false,
  idleReleaseMinutes: 12,
  preemptIdleMinutes: 3,
  cooldownMinSeconds: 60,
  cooldownMaxSeconds: 3600,
  safetyRatio: 0.85,
  lockMaxConcurrency: 5,
  lockConcurrencyMin: 4,
  lockConcurrencyMax: 8,
  idleReleaseMinMinutes: 8,
  idleReleaseMaxMinutes: 16,
  rpmMin: 10,
  rpmMax: 20,
};

describe("ExclusiveGroupConfigFields", () => {
  it("renders nothing on non-anthropic platforms", () => {
    const wrapper = mount(ExclusiveGroupConfigFields, {
      props: { ...baseProps, platform: "openai", enabled: true },
    });
    expect(wrapper.find('[role="switch"]').exists()).toBe(false);
    expect(wrapper.find("input").exists()).toBe(false);
  });

  it("hides numeric fields until enabled and emits toggle changes", async () => {
    const wrapper = mount(ExclusiveGroupConfigFields, {
      props: { ...baseProps },
    });
    expect(wrapper.find("input").exists()).toBe(false);
    expect(wrapper.text()).toContain(
      "admin.groups.exclusiveScheduling.disabledHint",
    );

    await wrapper.get('[role="switch"]').trigger("click");
    expect(wrapper.emitted("update:enabled")).toEqual([[true]]);
  });

  it("shows twelve numeric inputs with values when enabled and emits edits", async () => {
    const wrapper = mount(ExclusiveGroupConfigFields, {
      props: { ...baseProps, enabled: true },
    });
    const inputs = wrapper.findAll("input");
    expect(inputs).toHaveLength(12);
    expect(
      (wrapper.get("#create-group-exclusive-idle-release").element as HTMLInputElement)
        .value,
    ).toBe("12");
    expect(
      (wrapper.get("#create-group-exclusive-safety-ratio").element as HTMLInputElement)
        .value,
    ).toBe("0.85");

    await wrapper
      .get("#create-group-exclusive-idle-release")
      .setValue("20");
    expect(wrapper.emitted("update:idleReleaseMinutes")).toEqual([[20]]);

    await wrapper
      .get("#create-group-exclusive-lock-max-concurrency")
      .setValue("0");
    expect(wrapper.emitted("update:lockMaxConcurrency")).toEqual([[0]]);
  });
});
