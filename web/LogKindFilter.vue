<script setup lang="ts">
const kind = defineModel<string>({ required: true });
const levels = ["", "信息", "警告", "错误"];
const events = ["加入", "离开", "开局", "局末", "死亡", "低 TPS"];
</script>

<template>
  <div class="log-kinds" role="group" aria-label="日志类型">
    <button
      v-for="level in levels"
      :key="level"
      type="button"
      :aria-pressed="kind === level"
      :data-kind="level"
      @click="kind = level"
    >
      <i v-if="level" aria-hidden="true" />
      {{ level || "全部" }}
    </button>
    <select
      aria-label="事件类型"
      :class="{ selected: events.includes(kind) }"
      :value="events.includes(kind) ? kind : ''"
      @change="kind = ($event.target as HTMLSelectElement).value"
    >
      <option disabled value="">事件</option>
      <option v-for="event in events" :key="event">{{ event }}</option>
    </select>
  </div>
</template>

<style scoped>
.log-kinds {
  --accent: var(--mint);
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr)) minmax(64px, 1.2fr);
  gap: 6px;
}
[data-kind="信息"] {
  --accent: light-dark(#205f99, #8ccaff);
}
[data-kind="警告"] {
  --accent: var(--color-amber);
}
[data-kind="错误"] {
  --accent: var(--color-pink);
}
button,
select {
  color: var(--fg);
  font-size: 14px;
  min-height: 40px;
  padding: 6px;
  gap: 6px;
  white-space: nowrap;
  background: var(--base);
  border-color: var(--edge);
}
i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
}
button[aria-pressed="true"],
select.selected {
  color: var(--accent);
  border-color: color-mix(in srgb, var(--accent) 45%, var(--edge));
  background: color-mix(in srgb, var(--accent) 12%, var(--base));
  font-weight: 600;
}
@media (max-width: 480px) {
  .log-kinds {
    gap: 4px;
  }
  button,
  select {
    font-size: 13px;
    padding-inline: 3px;
    gap: 4px;
  }
}
@media (max-width: 359px) {
  i {
    display: none;
  }
}
</style>
