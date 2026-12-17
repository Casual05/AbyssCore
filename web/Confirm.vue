<script setup lang="ts">
import { ref, nextTick } from "vue";
import { ShieldQuestion, TriangleAlert, X } from "lucide-vue-next";
const el = ref<HTMLDialogElement>(),
  text = ref(""),
  label = ref(""),
  danger = ref(false);
let resolve: ((answer: boolean) => void) | undefined;
async function ask(message: string, action = "确认") {
  if (resolve) return false;
  text.value = message;
  label.value = action;
  danger.value =
    /丢弃|强制|停服|停止|封禁|覆盖|恢复|回滚|注销|删除|替换|重启/.test(message);
  return new Promise<boolean>((done) => {
    resolve = done;
    nextTick(() => el.value?.showModal());
  });
}
function finish(ok: boolean) {
  el.value?.close();
  resolve?.(ok);
  resolve = undefined;
}
defineExpose({ ask });
</script>
<template>
  <dialog
    ref="el"
    @cancel.prevent="finish(false)"
    aria-labelledby="dialog-title"
    :class="{ risk: danger }"
  >
    <div class="bar">
      <h3 id="dialog-title">
        <component :is="danger ? TriangleAlert : ShieldQuestion" />操作确认
      </h3>
      <button aria-label="关闭" @click="finish(false)"><X /></button>
    </div>
    <p>{{ text }}</p>
    <div class="row">
      <button autofocus @click="finish(false)">取消</button
      ><button class="primary" @click="finish(true)">{{ label }}</button>
    </div>
  </dialog>
</template>
<style scoped>
dialog {
  background: var(--surface);
  color: var(--fg);
  width: min(434px, 92vw);
  border: none;
  box-shadow: var(--elev-8);
  border-radius: 4px;
  padding: 24px;
}
dialog[open] {
  animation: rise 0.22s cubic-bezier(0.4,0,0.2,1);
}
dialog::backdrop {
  background: rgba(0,0,0,0.5);
  backdrop-filter: blur(4px);
}
p {
  white-space: pre-wrap;
  max-height: 48dvh;
  overflow: auto;
  color: var(--fg-medium);
  margin: 20px 0 28px;
  line-height: 1.6;
}
.row {
  justify-content: flex-end;
  gap: 8px;
}
.row button {
  min-width: 86px;
}
.bar button {
  background: none;
  border: 0;
  padding: 4px;
  text-transform: none;
  letter-spacing: 0;
  color: var(--muted);
}
.risk h3 svg {
  color: var(--color-rust);
}
.risk .primary {
  background: var(--color-rust);
  color: #ffffff;
  border-color: transparent;
}
.risk .primary:hover:not(:disabled) {
  background: #d42c00;
}
</style>
