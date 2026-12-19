<script setup lang="ts">
import { computed } from "vue";
import { Activity } from "lucide-vue-next";
type Point = { T: number; Value: number };
const props = defineProps<{
  perf?: { Points: Point[] | null; Status: string; Threshold: number };
  connected: boolean;
}>();
const points = computed(() => props.perf?.Points || []);
const last = computed(() => points.value.at(-1));
const status = computed(() =>
  !props.connected ? "面板连接已断开" : props.perf?.Status,
);
const min = computed(() => Math.min(...points.value.map((p) => p.Value)));
const max = computed(() => Math.max(65, ...points.value.map((p) => p.Value)));
const y = (v: number) => 78 - (74 * v) / max.value;
const line = computed(() =>
  points.value
    .map(
      (p, i) =>
        (!i || p.T - points.value[i - 1].T > 5 ? "M" : "L") +
        (600 + ((p.T - last.value!.T) * 600) / 180) +
        "," +
        y(p.Value),
    )
    .join(" "),
);
</script>
<template>
  <section class="panel">
    <div class="bar">
      <h3>
        <Activity />游戏 TPS
        <strong
          :class="{ warn: last && last.Value < (perf?.Threshold || 55) }"
          >{{ status || !last ? "—" : last.Value.toFixed(1) }}</strong
        >
      </h3>
      <small v-if="status">{{ status }}</small>
      <small v-else-if="last"
        >最近 3 分钟 · 最低 {{ min.toFixed(1) }} · 目标 60</small
      >
    </div>
    <template v-if="last && !status">
      <svg
        viewBox="0 0 600 82"
        preserveAspectRatio="none"
        role="img"
        aria-label="最近三分钟游戏 TPS 曲线"
      >
        <path
          :d="'M0 ' + y(perf?.Threshold || 55) + 'H600'"
          stroke="var(--color-amber)"
          stroke-dasharray="4 6"
          opacity=".7"
        />
        <path
          :d="line"
          stroke="var(--mint)"
          stroke-width="2"
          vector-effect="non-scaling-stroke"
          stroke-linejoin="round"
          fill="none"
        />
        <circle cx="598" :cy="y(last.Value)" r="2.5" fill="var(--mint)" />
      </svg>
      <div class="bar">
        <small>3 分钟前</small
        ><small>局内低于 {{ perf?.Threshold }} TPS 时记录日志</small
        ><small>现在</small>
      </div>
    </template>
  </section>
</template>
<style scoped>
.panel {
  padding: 14px 20px;
  font-variant-numeric: tabular-nums;
}
.panel > svg {
  width: 100%;
  height: 80px;
  display: block;
  background: linear-gradient(transparent, var(--overlay));
  margin: 8px 0;
}
strong {
  color: var(--mint);
  font-size: 20px;
}
</style>
