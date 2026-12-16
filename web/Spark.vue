<script setup lang="ts">
import { computed } from "vue";
const props = defineProps<{ points: any[]; field: string; active: boolean }>();
const curve = computed(() => {
  const a = props.points.slice(-36).map((p) => Number(p[props.field] || 0));
  const max = Math.max(props.field === "cpu" ? 2 : 32, ...a) * 1.15;
  return a
    .map(
      (v, i) =>
        (i ? "L" : "M") + (i + 36 - a.length) * 4 + "," + (37 - (v / max) * 34),
    )
    .join(" ");
});
</script>
<template>
  <svg viewBox="0 0 140 42" aria-hidden="true" preserveAspectRatio="none">
    <defs>
      <linearGradient :id="'spark' + field" x2="0" y2="1">
        <stop stop-color="currentColor" stop-opacity=".3" />
        <stop offset="1" stop-color="currentColor" stop-opacity="0" />
      </linearGradient>
    </defs>
    <path
      d="M0 37H140"
      stroke="currentColor"
      stroke-dasharray="3 5"
      opacity=".3"
    />
    <g v-if="active && curve">
      <path :d="curve + 'L140 42H0Z'" :fill="'url(#spark' + field + ')'" />
      <path
        :d="curve"
        stroke="currentColor"
        stroke-width="2"
        stroke-linejoin="round"
        fill="none"
      />
    </g>
  </svg>
</template>
