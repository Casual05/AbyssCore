<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { Search, CornerDownLeft } from "lucide-vue-next";
const props = defineProps<{ titles: string[]; icons: any[] }>();
const emit = defineEmits<{ jump: [number, number] }>();
const dialog = ref<HTMLDialogElement>(),
  input = ref<HTMLInputElement>(),
  term = ref(""),
  cursor = ref(0);
const links = computed(() =>
  [
    ...props.titles.map((label, page) => ({ label, page, tab: 0 })),
    ...[
      { page: 8, tab: 0, label: "服务端路径 · SteamCMD · BarotraumaEP" },
      { page: 8, tab: 1, label: "运行策略 · 自启与动效" },
      { page: 8, tab: 2, label: "AI 分析 · OpenCode Go" },
      { page: 8, tab: 3, label: "访问与密码 · HTTPS" },
      { page: 4, tab: 1, label: "创意工坊 · 下载安装" },
      { page: 4, tab: 2, label: "整合包 · 上传与导出" },
      { page: 6, tab: 1, label: "历史日志 · 搜索记录" },
    ],
  ].filter((x) =>
    x.label.toLowerCase().includes(term.value.trim().toLowerCase()),
  ),
);
watch(term, () => (cursor.value = 0));
function move(by: number) {
  const n = links.value.length;
  if (!n) return;
  cursor.value = (cursor.value + by + n) % n;
  nextTick(() =>
    dialog.value
      ?.querySelector(".chosen")
      ?.scrollIntoView({ block: "nearest" }),
  );
}
function open() {
  if (document.querySelector("dialog[open]")) return;
  term.value = "";
  cursor.value = 0;
  dialog.value?.showModal();
  input.value?.focus();
  dialog.value?.querySelector(".results")?.scrollTo(0, 0);
}
function pick(i: number) {
  const link = links.value[i];
  if (!link) return;
  dialog.value?.close();
  emit("jump", link.page, link.tab);
}
function hotkey(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    if (dialog.value?.open) dialog.value.close();
    else open();
  }
}
onMounted(() => window.addEventListener("keydown", hotkey));
onUnmounted(() => window.removeEventListener("keydown", hotkey));
</script>
<template>
  <button class="jump" @click="open" aria-label="快速跳转">
    <Search /><span>快速跳转</span><kbd>Ctrl K</kbd>
  </button>
  <dialog
    ref="dialog"
    aria-label="快速跳转"
    @click.self="dialog?.close()"
    @keydown.up.prevent="move(-1)"
    @keydown.down.prevent="move(1)"
  >
    <div class="lookup">
      <Search /><input
        ref="input"
        v-model="term"
        aria-label="搜索页面"
        placeholder="搜索页面或功能"
        @keydown.enter.prevent="pick(cursor)"
      /><button @click="dialog?.close()">Esc</button>
    </div>
    <div class="results">
      <button
        v-for="(link, i) in links"
        :key="link.label"
        :class="{ chosen: cursor === i }"
        @click="pick(i)"
      >
        <component :is="icons[link.page]" />{{ link.label
        }}<CornerDownLeft v-if="cursor === i" />
      </button>
      <p v-if="!links.length">没有匹配项，试试“日志”或“工坊”。</p>
    </div>
  </dialog>
</template>
<style scoped>
.jump {
  height: 36px;
  font-size: 12px;
  color: var(--muted);
  border: 1px solid var(--edge);
  background: var(--surface);
  letter-spacing: 0.04em;
  text-transform: none;
  border-radius: 4px;
}
.jump svg {
  width: 15px;
}
kbd {
  border-radius: 2px;
  border: 1px solid var(--edge-strong);
  padding: 0 5px;
  font-size: 11px;
  background: var(--overlay);
}
dialog {
  width: min(460px, 92vw);
  margin: 12vh auto auto;
  color: var(--fg);
  background: var(--surface);
  border: none;
  border-radius: 4px;
  padding: 0;
  box-shadow: var(--elev-8);
}
dialog[open] {
  animation: rise 0.2s cubic-bezier(0.4,0,0.2,1);
}
dialog::backdrop {
  background: rgba(0,0,0,0.5);
  backdrop-filter: blur(4px);
}
.lookup {
  display: flex;
  align-items: center;
  padding: 12px 16px;
  gap: 10px;
  border-bottom: 1px solid var(--edge);
}
.lookup input {
  flex: 1;
  background: none;
  border: 0;
  box-shadow: none;
  padding: 6px;
  text-transform: none;
  letter-spacing: 0;
}
.lookup button {
  padding: 4px 8px;
  font-size: 12px;
  text-transform: none;
  letter-spacing: 0;
  color: var(--muted);
}
.results {
  padding: 8px;
  max-height: 55dvh;
  overflow: auto;
}
.results button {
  justify-content: flex-start;
  background: none;
  border: 0;
  width: 100%;
  padding: 11px 12px;
  border-radius: 2px;
  text-transform: none;
  letter-spacing: 0;
  font-weight: 400;
  color: var(--fg);
}
.results button:hover {
  background: var(--overlay-hover);
  color: var(--primary);
}
.results .chosen {
  color: var(--primary);
  background: var(--overlay-hover);
}
.chosen svg:last-child {
  margin-left: auto;
}
@media (max-width: 990px) {
  .jump span,
  .jump kbd {
    display: none;
  }
  .jump {
    padding: 6px;
    background: none;
    border-color: transparent;
  }
}
</style>
