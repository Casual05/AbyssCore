<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { CalendarDays, ChevronDown, RotateCcw, Search } from "lucide-vue-next";
import type { LogFilter, LogPage } from "./api";
import LogKindFilter from "./LogKindFilter.vue";
import TerminalText from "./TerminalText.vue";

const props = defineProps<{ data: LogPage; loading: boolean }>();
const filter = defineModel<LogFilter>({ required: true });
const emit = defineEmits<{ search: []; more: [] }>();
const query = ref(filter.value.Value);
const records = ref<HTMLElement>();
const periods = computed(() => {
  const period = filter.value.Period;
  const year = period.slice(0, 4);
  const month = period.length >= 7 ? period.slice(0, 7) : "";
  const day = period.length === 10 ? period : "";
  const dates = props.data.dates;
  const years = [...new Set(dates.map((d) => d.slice(0, 4)))];
  const inYear = year ? dates.filter((d) => d.startsWith(year)) : [];
  const months = [...new Set(inYear.map((d) => d.slice(0, 7)))];
  const days = month ? inYear.filter((d) => d.startsWith(month)) : [];
  return [
    { label: "年份", unit: "年", values: years, parent: "", value: year },
    { label: "月份", unit: "月", values: months, parent: year, value: month },
    { label: "日期", unit: "日", values: days, parent: month, value: day },
  ];
});
const groups = computed(() => {
  const days = new Map<string, LogPage["items"]>();
  for (const item of props.data.items) {
    if (!days.has(item.Day)) days.set(item.Day, []);
    days.get(item.Day)!.push(item);
  }
  return [...days];
});
function search(Period = filter.value.Period, Name = filter.value.Name) {
  filter.value = { Period, Name, Value: query.value };
  emit("search");
}
function reset() {
  query.value = "";
  search("", "");
}
watch(
  () => props.data,
  () => records.value?.scrollTo(0, 0),
);
</script>

<template>
  <section class="pad log-history">
    <div class="bar">
      <h3><CalendarDays />筛选日志</h3>
      <button class="quiet" @click="reset"><RotateCcw />重置</button>
    </div>
    <div class="calendar">
      <select
        v-for="p in periods"
        :key="p.unit"
        :aria-label="p.label"
        :disabled="!p.values.length"
        :value="p.value"
        @change="search(($event.target as HTMLSelectElement).value || p.parent)"
      >
        <option value="">全部{{ p.label }}</option>
        <option v-for="v in p.values" :key="v" :value="v">
          {{ v.split("-").pop() }}{{ p.unit }}
        </option>
      </select>
    </div>
    <LogKindFilter
      :model-value="filter.Name"
      @update:model-value="search(filter.Period, $event)"
    />
    <form @submit.prevent="search()">
      <input
        v-model="query"
        type="search"
        aria-label="搜索记录"
        placeholder="搜索记录"
      />
      <button><Search />查询</button>
    </form>
    <small class="bar">
      <span>服务器时间 · 从新到旧</span>
      <span>已加载 {{ data.items.length }} 条</span>
    </small>
    <p class="empty" v-if="!loading && !data.items.length">未找到匹配记录</p>
    <div class="records" ref="records">
      <details v-for="[day, items] in groups" :key="day" open>
        <summary>
          <ChevronDown />
          {{ day.replace("-", "年").replace("-", "月") }}日
          <small>{{ items.length }} 条</small>
        </summary>
        <div v-for="l in items" :key="l.ID" class="line" :class="l.Kind">
          <time>{{ l.Clock }}</time><small>{{ l.Src }} · {{ l.Kind }}</small>
          <TerminalText :entry="l" />
        </div>
      </details>
      <button
        v-if="data.more"
        class="wide"
        :disabled="loading"
        @click="emit('more')"
      >
        {{ loading ? "加载中…" : "加载更早记录" }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.log-history {
  gap: 12px;
  font-variant-numeric: tabular-nums;
}
.quiet {
  padding: 6px 0 6px 10px;
  color: var(--mint);
}
.calendar,
form {
  display: grid;
  gap: 8px;
}
.calendar {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
form {
  grid-template-columns: minmax(0, 1fr) auto;
}
.records {
  max-height: 60dvh;
}
summary {
  display: flex;
  gap: 8px;
  align-items: center;
  background: var(--surface-raised);
  color: var(--fg);
  padding: 11px;
  border-radius: 8px;
  position: sticky;
  top: 0;
  margin-bottom: 4px;
}
summary::-webkit-details-marker {
  display: none;
}
summary svg {
  color: var(--mint);
}
details:not([open]) svg {
  transform: rotate(-90deg);
}
summary small {
  margin-left: auto;
}
.line {
  display: grid;
  grid-template-columns: 64px 90px minmax(0, 1fr);
  align-items: baseline;
  padding: 10px 4px;
}
time {
  color: var(--fg-medium);
  font-size: 13px;
}
@media (max-width: 660px) {
  .calendar {
    gap: 5px;
  }
  .calendar select {
    padding-inline: 6px;
    font-size: 14px;
  }
  .line {
    grid-template-columns: auto 1fr;
    gap: 4px 12px;
  }
  .terminal-text {
    grid-column: 1 / -1;
  }
}
@media (max-width: 350px) {
  .calendar select {
    font-size: 13px;
    padding-inline: 3px;
  }
}
</style>
