import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";

import ExclusiveUsageView from "../ExclusiveUsageView.vue";

const { getAllIncludingInactive, getExclusiveUsage, showError } = vi.hoisted(
  () => ({
    getAllIncludingInactive: vi.fn(),
    getExclusiveUsage: vi.fn(),
    showError: vi.fn(),
  }),
);

vi.mock("@/api/admin", () => ({
  adminAPI: {
    groups: { getAllIncludingInactive },
    exclusiveUsage: { getExclusiveUsage },
  },
}));

vi.mock("@/stores/app", () => ({
  useAppStore: () => ({ showError }),
}));

vi.mock("vue-i18n", async () => {
  const actual = await vi.importActual<typeof import("vue-i18n")>("vue-i18n");
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  };
});

const SelectStub = {
  props: ["modelValue", "options"],
  emits: ["update:modelValue"],
  template:
    '<div class="select-stub"><span v-for="option in options" :key="option.value" :data-value="option.value">{{ option.label }}</span></div>',
};

const mountView = () =>
  mount(ExclusiveUsageView, {
    global: {
      stubs: {
        AppLayout: { template: "<div><slot /></div>" },
        Select: SelectStub,
      },
    },
  });

describe("ExclusiveUsageView", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getAllIncludingInactive.mockResolvedValue([
      { id: 1, name: "Shared", exclusive_scheduling_enabled: false },
      { id: 2, name: "Exclusive A", exclusive_scheduling_enabled: true },
      { id: 3, name: "Exclusive B", exclusive_scheduling_enabled: true },
    ]);
    getExclusiveUsage.mockResolvedValue({
      group_id: 2,
      hours: 24,
      accounts: [
        {
          account_id: 11,
          name: "acc-1",
          platform: "anthropic",
          status: "active",
          requests: 120,
          input_tokens: 1000,
          output_tokens: 500,
          total_cost: 1.23456,
          peak_concurrency: 4,
          utilization: 0.625,
          sampled_at: "2026-12-12T00:00:00Z",
          hourly: [
            { hour: "2026-12-11T23:00:00Z", requests: 10, total_cost: 0.1, peak_concurrency: 2 },
            { hour: "2026-12-12T00:00:00Z", requests: 30, total_cost: 0.3, peak_concurrency: 4 },
          ],
        },
        {
          account_id: 12,
          name: "acc-2",
          platform: "anthropic",
          status: "active",
          requests: 0,
          input_tokens: 0,
          output_tokens: 0,
          total_cost: 0,
          peak_concurrency: 0,
          utilization: null,
          sampled_at: null,
          hourly: [],
        },
      ],
    });
  });

  it("only offers exclusive groups and loads usage for the first one", async () => {
    const wrapper = mountView();
    await flushPromises();

    const optionValues = wrapper
      .findAll(".select-stub [data-value]")
      .map((option) => option.attributes("data-value"));
    // 分组选项只含专属组（2/3），时间范围选项为 24/72/168
    expect(optionValues).toEqual(["2", "3", "24", "72", "168"]);
    expect(getExclusiveUsage).toHaveBeenCalledWith(2, 24);
  });

  it("renders account rows, unknown utilization and hourly bars", async () => {
    const wrapper = mountView();
    await flushPromises();

    expect(wrapper.text()).toContain("acc-1");
    expect(wrapper.text()).toContain("acc-2");
    expect(wrapper.get('[data-testid="utilization-value"]').text()).toBe(
      "62.5%",
    );
    // utilization 为 null 必须显示 unknown，不能显示 0%
    const unknown = wrapper.get('[data-testid="utilization-unknown"]');
    expect(unknown.text()).toBe("admin.exclusiveUsage.utilizationUnknown");
    expect(wrapper.text()).not.toContain("0.0%");
    // 小时趋势条形数量与 hourly 点数一致
    expect(
      wrapper.get('[data-testid="hourly-trend"]').findAll("div"),
    ).toHaveLength(2);
  });

  it("shows the empty hint when no exclusive group exists", async () => {
    getAllIncludingInactive.mockResolvedValue([
      { id: 1, name: "Shared", exclusive_scheduling_enabled: false },
    ]);
    const wrapper = mountView();
    await flushPromises();

    expect(wrapper.text()).toContain("admin.exclusiveUsage.noExclusiveGroups");
    expect(getExclusiveUsage).not.toHaveBeenCalled();
  });
});
