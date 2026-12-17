<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Save, Search, Undo2, SlidersHorizontal } from "lucide-vue-next";
import metadata from "./serverFields.json";
const props = defineProps<{
  original: Record<string, string>;
  draft: Record<string, string>;
  running: boolean;
}>();
defineEmits(["save", "stop"]);
type Meta = {
  title: string;
  group: string;
  type: string;
  range?: { min: number; max: number; step: number };
  options?: Record<string, string>;
};
const schema: Record<string, Meta> = Object.fromEntries(
  Object.entries(metadata).map(([k, v]) => [k.toLowerCase(), v]),
);
const base = Object.keys(schema);
const group = ref("基础信息"),
  search = ref(""),
  modified = ref(false);
const fields = computed(() =>
  Object.keys(props.original)
    .map((k) => {
      const key = k.toLowerCase(),
        val = props.original[k];
      const info = schema[key] || {
        title: k,
        group: "其他与扩展",
        type: "text",
      };
      let type = info.type;
      if (key === "password") type = "password";
      if (/^(true|false)$/i.test(val) && type !== "password") type = "bool";
      else if (type === "bool") type = "text";
      if (
        ["number", "float", "percentage"].includes(type) &&
        !Number.isFinite(Number(val))
      )
        type = "text";
      const scale = type === "percentage" ? 100 : 1;
      const number = Math.round(Number(props.draft[k]) * scale * 1e7) / 1e7;
      const r = info.range;
      const range = r
        ? {
            min: Math.min(r.min, Number(val) * scale),
            max: Math.max(r.max, Number(val) * scale),
            step: r.step,
          }
        : null;
      const opts = { ...info.options };
      if (type === "select" && !(val in opts)) opts[val] = val || "未指定";
      return {
        k,
        ...info,
        type,
        scale,
        number,
        range,
        opts,
        changed: props.draft[k] !== val,
        idx: base.includes(key) ? base.indexOf(key) : 999,
      };
    })
    .sort((a, b) => a.idx - b.idx),
);
const groups = computed(() => [...new Set(fields.value.map((f) => f.group))]);
watch(
  groups,
  (g) => {
    if (!g.includes(group.value)) group.value = g[0] || "";
  },
  { immediate: true },
);
const changes = computed(() => fields.value.filter((x) => x.changed).length);
const shown = computed(() =>
  fields.value.filter((f) => {
    const s = search.value.trim().toLowerCase();
    if (modified.value && !f.changed) return false;
    return s
      ? (f.title + " " + f.group + " " + f.k).toLowerCase().includes(s)
      : modified.value || f.group === group.value;
  }),
);
function numberInput(k: string, e: Event, scale: number) {
  const v = (e.target as HTMLInputElement).value;
  props.draft[k] =
    v === "" ? "" : String(Math.round((Number(v) / scale) * 1e9) / 1e9);
}
</script>
<template>
  <section class="pad editor">
    <div class="bar">
      <h3><SlidersHorizontal />服务器参数 · {{ fields.length }} 项</h3>
      <button
        class="primary"
        :disabled="running || !changes"
        @click="$emit('save')"
      >
        <Save />保存配置 {{ changes || "" }}
      </button>
    </div>
    <div class="row field-search">
      <Search /><input
        v-model="search"
        aria-label="搜索服务器参数"
        placeholder="跨分类搜索中文名称或 XML 字段"
      /><button
        :class="{ active: modified }"
        :aria-pressed="modified"
        @click="modified = !modified"
      >
        仅看改动 · {{ changes }}
      </button>
    </div>
    <div v-if="running" class="running-note">
      <span>运行中可编辑，停服后保存。<span>保存前自动备份。</span></span>
      <button @click="$emit('stop')">停服并保留编辑</button>
    </div>
    <div class="split">
      <div class="groups" role="group" aria-label="参数分类">
        <button
          v-for="g in groups"
          :key="g"
          :class="{ active: !search && !modified && group === g }"
          :aria-pressed="!search && !modified && group === g"
          @click="
            group = g;
            search = '';
            modified = false;
          "
        >
          <span>{{ g }}</span>
          <small>{{ fields.filter((x) => x.group === g).length }}</small>
        </button>
      </div>
      <div>
        <p v-if="!shown.length">没有匹配的字段。请检查搜索条件和服务端 XML。</p>
        <div
          class="entry"
          v-for="f in shown"
          :key="f.k"
          :class="{ changed: f.changed }"
        >
          <div>
            <strong>{{ f.title }}</strong><small>{{ f.k }}</small>
          </div>
          <div class="control">
            <button
              v-if="f.type === 'bool'"
              class="switch"
              role="switch"
              :aria-label="f.title"
              :aria-checked="draft[f.k].toLowerCase() === 'true'"
              @click="
                draft[f.k] =
                  draft[f.k].toLowerCase() === 'true' ? 'False' : 'True'
              "
            >
              <i />
            </button>
            <textarea
              v-else-if="f.type === 'textarea'"
              :aria-label="f.title"
              v-model="draft[f.k]"
              rows="3"
            ></textarea>
            <select
              v-else-if="f.type === 'select'"
              :aria-label="f.title"
              v-model="draft[f.k]"
            >
              <option v-for="(label, id) in f.opts" :value="id">
                {{ label }}
              </option>
            </select>
            <template
              v-else-if="['number', 'float', 'percentage'].includes(f.type)"
            >
              <input
                v-if="f.range"
                type="range"
                :aria-label="f.title + '滑块'"
                v-bind="f.range"
                :value="f.number"
                @input="numberInput(f.k, $event, f.scale)"
              />
              <input
                type="number"
                :aria-label="f.title"
                :step="f.range?.step || 'any'"
                :value="draft[f.k] === '' ? '' : f.number"
                @input="numberInput(f.k, $event, f.scale)"
              /><span v-if="f.scale === 100">%</span>
            </template>
            <input
              v-else
              :aria-label="f.title"
              :type="f.type === 'password' ? 'password' : 'text'"
              v-model="draft[f.k]"
              :placeholder="f.type === 'password' ? '留空保留现有密码' : ''"
            />
            <button
              v-if="f.changed"
              title="还原字段"
              @click="draft[f.k] = original[f.k]"
            >
              <Undo2 />
            </button>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
<style scoped>
.running-note {
  display: flex;
  align-items: center;
  gap: 12px;
  color: var(--color-amber);
  font-size: 13px;
}
.running-note button {
  flex: none;
  padding: 8px 10px;
}
.split {
  display: grid;
  grid-template-columns: 175px minmax(0, 1fr);
  gap: 24px;
  align-items: start;
}
.groups {
  display: grid;
  gap: 4px;
  position: sticky;
  top: 12px;
}
.groups button {
  justify-content: space-between;
  text-align: left;
  overflow-wrap: anywhere;
  padding: 10px;
  background: transparent;
  border-color: transparent;
  color: var(--fg-medium);
}
.groups small {
  flex: none;
  font-variant-numeric: tabular-nums;
}
.groups button.active,
.groups button:hover {
  background: var(--overlay-hover);
  color: var(--mint);
}
.groups button.active small {
  color: inherit;
}
.entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr);
  align-items: center;
  gap: 12px;
  padding: 15px 4px;
  border-bottom: 1px solid var(--edge);
  overflow-wrap: anywhere;
}
.entry small {
  display: block;
  font-family: Consolas, monospace;
}
.changed strong {
  color: var(--mint);
}
.control {
  display: flex;
  gap: 8px;
  align-items: center;
  justify-content: flex-end;
}
.control > input,
.control > select,
textarea {
  width: 100%;
  min-width: 0;
}
textarea {
  background: var(--base);
  color: inherit;
  font: inherit;
  border: 1px solid var(--edge);
  border-radius: 6px;
  resize: vertical;
  padding: 8px;
}
input[type="range"] {
  accent-color: var(--mint);
  padding: 0;
  flex: 1;
}
input[type="range"] + input {
  width: 94px;
  padding: 8px;
}
.switch {
  border-radius: 20px;
  width: 46px;
  display: block;
  background: var(--edge-strong);
  padding: 4px;
}
.switch i {
  display: block;
  border-radius: 50%;
  width: 16px;
  height: 16px;
  background: var(--surface);
}
.switch[aria-checked="true"] {
  background: var(--mint);
}
.switch[aria-checked="true"] i {
  background: var(--overlay-hover);
  transform: translateX(20px);
}
@media (max-width: 1000px) {
  .split {
    grid-template-columns: minmax(0, 1fr);
    gap: 4px;
  }
  .groups {
    position: static;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 138px), 1fr));
    gap: 6px;
    padding-bottom: 14px;
    border-bottom: 1px solid var(--edge);
  }
  .groups button {
    min-height: 40px;
    padding: 7px 9px;
    gap: 4px;
    font-size: 13px;
    border-color: var(--edge);
    background: var(--base);
  }
  .groups button.active {
    border-color: var(--primary);
  }
}
@media (max-width: 660px) {
  .groups {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .field-search button {
    width: 100%;
    padding: 7px;
    font-size: 13px;
  }
  .running-note {
    font-size: 12px;
    line-height: 1.65;
  }
  .running-note span span {
    display: block;
  }
  .running-note button {
    padding: 9px 8px;
  }
}
@media (max-width: 350px) {
  .groups button {
    padding-inline: 6px;
    font-size: 12px;
  }
}
@media (max-width: 650px) {
  .entry {
    grid-template-columns: minmax(0, 1fr);
  }
  .entry:has(.switch) {
    grid-template-columns: minmax(0, 1fr) auto;
  }
}
</style>
