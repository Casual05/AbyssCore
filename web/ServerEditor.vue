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
    <div class="row">
      <Search /><input
        v-model="search"
        placeholder="跨分类搜索中文名称或 XML 字段"
      /><button :class="{ active: modified }" @click="modified = !modified">
        仅看改动 · {{ changes }}
      </button>
    </div>
    <p v-if="running" class="warn">
      可以先编辑，停服后保存。修改前会自动备份原件。<button
        @click="$emit('stop')"
      >
        停服并保留编辑内容
      </button>
    </p>
    <div class="split">
      <div class="groups">
        <button
          v-for="g in groups"
          :class="{ active: !search && !modified && group === g }"
          @click="
            group = g;
            search = '';
            modified = false;
          "
        >
          {{ g }}<small>{{ fields.filter((x) => x.group === g).length }}</small>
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
.split {
  display: grid;
  grid-template-columns: 175px minmax(0, 1fr);
  gap: 24px;
  align-items: start;
}
.groups {
  display: grid;
  gap: 2px;
  position: sticky;
  top: 12px;
}
.groups button {
  justify-content: space-between;
  padding: 10px 12px;
  background: transparent;
  border-color: transparent;
  color: var(--fg-medium);
  text-transform: none;
  letter-spacing: 0;
  font-weight: 400;
  border-radius: var(--radius-btn);
}
.groups button:hover {
  background: var(--overlay-hover);
  color: var(--primary);
}
.groups button.active {
  background: var(--overlay-hover);
  color: var(--primary);
  font-weight: 500;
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
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--muted);
}
.changed strong {
  color: var(--primary);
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
  background: var(--surface);
  color: var(--fg);
  font: inherit;
  border: 1px solid var(--edge-strong);
  border-radius: var(--radius-input);
  resize: vertical;
  padding: 8px;
}
textarea:focus {
  border-color: var(--primary);
  border-width: 2px;
  outline: none;
  box-shadow: 0 0 0 4px rgba(98,0,238,0.08);
}
input[type="range"] {
  accent-color: var(--primary);
  padding: 0;
  flex: 1;
  border: none;
  box-shadow: none;
  background: transparent;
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
  border: none;
  box-shadow: none;
  transition: background 250ms cubic-bezier(0.4,0,0.2,1);
}
.switch i {
  display: block;
  border-radius: 50%;
  width: 16px;
  height: 16px;
  background: var(--surface);
  transition: transform 250ms cubic-bezier(0.4,0,0.2,1);
}
.switch[aria-checked="true"] {
  background: var(--primary);
}
.switch[aria-checked="true"] i {
  background: var(--on-primary);
  transform: translateX(20px);
}
@media (max-width: 1000px) {
  .split {
    display: block;
  }
  .groups {
    position: static;
    display: flex;
    overflow: auto;
  }
  .groups button {
    white-space: nowrap;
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
