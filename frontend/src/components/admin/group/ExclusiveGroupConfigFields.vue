<template>
  <!-- 专属方案锁定调度（首期仅 anthropic 平台；与 is_exclusive 可见性解耦） -->
  <div v-if="platform === 'anthropic'" class="border-t pt-4">
    <div class="flex items-center gap-3">
      <Toggle v-model="enabledModel" />
      <span class="text-sm text-gray-700 dark:text-gray-300">
        {{ t("admin.groups.exclusiveScheduling.enable") }}
      </span>
    </div>
    <p class="mb-3 mt-1.5 text-xs text-gray-500 dark:text-gray-400">
      {{
        enabled
          ? t("admin.groups.exclusiveScheduling.enabledHint")
          : t("admin.groups.exclusiveScheduling.disabledHint")
      }}
    </p>
    <div
      v-if="enabled"
      class="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-2"
    >
      <div>
        <label :for="`${idPrefix}-idle-release`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.idleReleaseMinutes") }}
        </label>
        <input
          :id="`${idPrefix}-idle-release`"
          v-model.number="idleReleaseMinutesModel"
          type="number"
          step="1"
          min="1"
          max="120"
          class="input"
          placeholder="12"
          :title="t('admin.groups.exclusiveScheduling.idleReleaseMinutesHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-preempt-idle`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.preemptIdleMinutes") }}
        </label>
        <input
          :id="`${idPrefix}-preempt-idle`"
          v-model.number="preemptIdleMinutesModel"
          type="number"
          step="1"
          min="1"
          max="120"
          class="input"
          placeholder="3"
          :title="t('admin.groups.exclusiveScheduling.preemptIdleMinutesHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-cooldown-min`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.cooldownMinSeconds") }}
        </label>
        <input
          :id="`${idPrefix}-cooldown-min`"
          v-model.number="cooldownMinSecondsModel"
          type="number"
          step="1"
          min="0"
          max="86400"
          class="input"
          placeholder="60"
          :title="t('admin.groups.exclusiveScheduling.cooldownMinSecondsHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-cooldown-max`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.cooldownMaxSeconds") }}
        </label>
        <input
          :id="`${idPrefix}-cooldown-max`"
          v-model.number="cooldownMaxSecondsModel"
          type="number"
          step="1"
          min="0"
          max="86400"
          class="input"
          placeholder="3600"
          :title="t('admin.groups.exclusiveScheduling.cooldownMaxSecondsHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-safety-ratio`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.safetyRatio") }}
        </label>
        <input
          :id="`${idPrefix}-safety-ratio`"
          v-model.number="safetyRatioModel"
          type="number"
          step="0.01"
          min="0"
          max="1"
          class="input"
          placeholder="0.85"
          :title="t('admin.groups.exclusiveScheduling.safetyRatioHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-lock-max-concurrency`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.lockMaxConcurrency") }}
        </label>
        <input
          :id="`${idPrefix}-lock-max-concurrency`"
          v-model.number="lockMaxConcurrencyModel"
          type="number"
          step="1"
          min="0"
          max="100"
          class="input"
          placeholder="5"
          :title="t('admin.groups.exclusiveScheduling.lockMaxConcurrencyHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-lock-concurrency-min`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.lockConcurrencyMin") }}
        </label>
        <input
          :id="`${idPrefix}-lock-concurrency-min`"
          v-model.number="lockConcurrencyMinModel"
          type="number"
          step="1"
          min="0"
          max="100"
          class="input"
          placeholder="4"
          :title="t('admin.groups.exclusiveScheduling.randomRangeHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-lock-concurrency-max`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.lockConcurrencyMax") }}
        </label>
        <input
          :id="`${idPrefix}-lock-concurrency-max`"
          v-model.number="lockConcurrencyMaxModel"
          type="number"
          step="1"
          min="0"
          max="100"
          class="input"
          placeholder="8"
          :title="t('admin.groups.exclusiveScheduling.randomRangeHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-idle-release-min-minutes`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.idleReleaseMinMinutes") }}
        </label>
        <input
          :id="`${idPrefix}-idle-release-min-minutes`"
          v-model.number="idleReleaseMinMinutesModel"
          type="number"
          step="1"
          min="0"
          max="120"
          class="input"
          placeholder="8"
          :title="t('admin.groups.exclusiveScheduling.randomRangeHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-idle-release-max-minutes`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.idleReleaseMaxMinutes") }}
        </label>
        <input
          :id="`${idPrefix}-idle-release-max-minutes`"
          v-model.number="idleReleaseMaxMinutesModel"
          type="number"
          step="1"
          min="0"
          max="120"
          class="input"
          placeholder="16"
          :title="t('admin.groups.exclusiveScheduling.randomRangeHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-rpm-min`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.rpmMin") }}
        </label>
        <input
          :id="`${idPrefix}-rpm-min`"
          v-model.number="rpmMinModel"
          type="number"
          step="1"
          min="0"
          max="1000"
          class="input"
          placeholder="10"
          :title="t('admin.groups.exclusiveScheduling.randomRangeHint')"
        />
      </div>
      <div>
        <label :for="`${idPrefix}-rpm-max`" class="input-label">
          {{ t("admin.groups.exclusiveScheduling.rpmMax") }}
        </label>
        <input
          :id="`${idPrefix}-rpm-max`"
          v-model.number="rpmMaxModel"
          type="number"
          step="1"
          min="0"
          max="1000"
          class="input"
          placeholder="20"
          :title="t('admin.groups.exclusiveScheduling.randomRangeHint')"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import type { GroupPlatform } from "@/types";
import Toggle from "@/components/common/Toggle.vue";

// 逐字段 props/emits，与 ReasoningEffortPolicyFields 一致；
// 父组件以 v-model:enabled / v-model:idle-release-minutes 等绑定表单字段。
const props = defineProps<{
  idPrefix: string;
  platform: GroupPlatform;
  enabled: boolean;
  idleReleaseMinutes: number;
  preemptIdleMinutes: number;
  cooldownMinSeconds: number;
  cooldownMaxSeconds: number;
  safetyRatio: number;
  lockMaxConcurrency: number;
  lockConcurrencyMin: number;
  lockConcurrencyMax: number;
  idleReleaseMinMinutes: number;
  idleReleaseMaxMinutes: number;
  rpmMin: number;
  rpmMax: number;
}>();

const emit = defineEmits<{
  (event: "update:enabled", value: boolean): void;
  (event: "update:idleReleaseMinutes", value: number): void;
  (event: "update:preemptIdleMinutes", value: number): void;
  (event: "update:cooldownMinSeconds", value: number): void;
  (event: "update:cooldownMaxSeconds", value: number): void;
  (event: "update:safetyRatio", value: number): void;
  (event: "update:lockMaxConcurrency", value: number): void;
  (event: "update:lockConcurrencyMin", value: number): void;
  (event: "update:lockConcurrencyMax", value: number): void;
  (event: "update:idleReleaseMinMinutes", value: number): void;
  (event: "update:idleReleaseMaxMinutes", value: number): void;
  (event: "update:rpmMin", value: number): void;
  (event: "update:rpmMax", value: number): void;
}>();

const { t } = useI18n();

const enabledModel = computed({
  get: () => props.enabled,
  set: (value: boolean) => emit("update:enabled", value),
});

// v-model.number 清空输入框时运行时会传入 ""，与利润控制字段一致：
// 类型上仍是 number，提交组装/校验时按非法值处理（见 groupsExclusive.ts）。
const numberModel = (
  get: () => number,
  emitValue: (value: number) => void,
) =>
  computed({
    get,
    set: (value: number) => emitValue(value),
  });

const idleReleaseMinutesModel = numberModel(
  () => props.idleReleaseMinutes,
  (value) => emit("update:idleReleaseMinutes", value),
);
const preemptIdleMinutesModel = numberModel(
  () => props.preemptIdleMinutes,
  (value) => emit("update:preemptIdleMinutes", value),
);
const cooldownMinSecondsModel = numberModel(
  () => props.cooldownMinSeconds,
  (value) => emit("update:cooldownMinSeconds", value),
);
const cooldownMaxSecondsModel = numberModel(
  () => props.cooldownMaxSeconds,
  (value) => emit("update:cooldownMaxSeconds", value),
);
const safetyRatioModel = numberModel(
  () => props.safetyRatio,
  (value) => emit("update:safetyRatio", value),
);
const lockMaxConcurrencyModel = numberModel(
  () => props.lockMaxConcurrency,
  (value) => emit("update:lockMaxConcurrency", value),
);
const lockConcurrencyMinModel = numberModel(
  () => props.lockConcurrencyMin,
  (value) => emit("update:lockConcurrencyMin", value),
);
const lockConcurrencyMaxModel = numberModel(
  () => props.lockConcurrencyMax,
  (value) => emit("update:lockConcurrencyMax", value),
);
const idleReleaseMinMinutesModel = numberModel(
  () => props.idleReleaseMinMinutes,
  (value) => emit("update:idleReleaseMinMinutes", value),
);
const idleReleaseMaxMinutesModel = numberModel(
  () => props.idleReleaseMaxMinutes,
  (value) => emit("update:idleReleaseMaxMinutes", value),
);
const rpmMinModel = numberModel(
  () => props.rpmMin,
  (value) => emit("update:rpmMin", value),
);
const rpmMaxModel = numberModel(
  () => props.rpmMax,
  (value) => emit("update:rpmMax", value),
);
</script>
