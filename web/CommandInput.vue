<script setup lang="ts">
import { computed, ref, nextTick, watch } from "vue";
import { ChevronRight, Send } from "lucide-vue-next";
import { suggest } from "./commands";
const props = defineProps<{ players: string[]; disabled: boolean }>();
const emit = defineEmits<{ send: []; recall: [delta: number] }>();
const cmd = defineModel<string>({ required: true });
const field = ref<HTMLInputElement>(),
  menu = ref<HTMLElement>(),
  open = ref(false),
  active = ref(0);
const rows = computed(() =>
  open.value && !props.disabled ? suggest(cmd.value, props.players) : [],
);
watch(cmd, () => {
  active.value = 0;
  if (menu.value) menu.value.scrollTop = 0;
});
watch(rows, (r) => {
  if (active.value >= r.length) active.value = 0;
});
function choose(i: number) {
  const row = rows.value[i];
  if (!row) return;
  cmd.value = row.value;
  field.value?.focus();
  open.value = true;
}
function key(e: KeyboardEvent) {
  if (e.isComposing || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return;
  if (e.key === "Escape") {
    open.value = false;
    return;
  }
  if (e.key === "Tab" && field.value?.selectionStart === cmd.value.length) {
    open.value = true;
    if (rows.value.length) {
      e.preventDefault();
      choose(active.value);
    }
    return;
  }
  if (!["ArrowUp", "ArrowDown"].includes(e.key)) return;
  e.preventDefault();
  const delta = e.key === "ArrowUp" ? -1 : 1,
    n = rows.value.length;
  if (!n) {
    open.value = false;
    emit("recall", delta);
    return;
  }
  active.value = (active.value + delta + n) % n;
  nextTick(() =>
    menu.value?.children[active.value]?.scrollIntoView({ block: "nearest" }),
  );
}
</script>
<template>
  <form class="input" @submit.prevent="emit('send')">
    <ChevronRight />
    <input
      ref="field"
      v-model="cmd"
      :disabled="disabled"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      role="combobox"
      aria-label="游戏命令"
      aria-autocomplete="list"
      aria-controls="suggestions"
      :aria-expanded="!!rows.length"
      :aria-activedescendant="rows.length ? 'cmd-' + active : undefined"
      :placeholder="
        disabled ? '当前控制台只读' : '输入命令 · Tab 补全 · Enter 发送'
      "
      @focus="open = true"
      @input="open = true"
      @blur="open = false"
      @keydown="key"
    />
    <button title="发送" :disabled="disabled || !cmd.trim()"><Send /></button>
    <div
      v-if="rows.length"
      id="suggestions"
      role="listbox"
      ref="menu"
      @mousedown.prevent
    >
      <button
        v-for="(item, i) in rows"
        type="button"
        role="option"
        :key="item.label"
        :id="'cmd-' + i"
        :aria-selected="i === active"
        tabindex="-1"
        @click="choose(i)"
      >
        <strong>{{ item.label }}</strong><small>{{ item.hint }}</small>
      </button>
    </div>
  </form>
</template>
<style scoped>
.input {
  position: relative;
}
#suggestions {
  position: absolute;
  z-index: 4;
  bottom: 100%;
  left: 12px;
  right: 12px;
  max-width: 520px;
  max-height: min(158px, 32dvh);
  overflow: auto;
  border: none;
  border-radius: 4px;
  background: var(--surface);
  box-shadow: var(--elev-4);
  animation: rise 0.14s cubic-bezier(0.4,0,0.2,1);
}
#suggestions button {
  display: flex;
  width: 100%;
  justify-content: space-between;
  text-align: left;
  border: 0;
  border-radius: 0;
  background: transparent;
  min-height: 38px;
  overflow-wrap: anywhere;
  text-transform: none;
  letter-spacing: 0;
  font-weight: 400;
  color: var(--fg);
}
#suggestions button[aria-selected="true"],
#suggestions button:hover {
  background: var(--overlay-hover);
  color: var(--primary);
}
strong {
  font: 500 14px var(--font-mono);
}
small {
  color: var(--muted);
}
</style>
