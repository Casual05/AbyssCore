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
  background: linear-gradient(135deg, #162535, #101c2b);
  color: var(--fg);
  width: min(434px, 92vw);
  border: 1px solid #344c60;
  box-shadow: 0 26px 90px #000a;
  border-radius: 20px;
  padding: 24px;
}
dialog[open] {
  animation: rise 0.22s ease-out;
}
dialog::backdrop {
  background: #040912b8;
  backdrop-filter: blur(6px);
}
p {
  white-space: pre-wrap;
  max-height: 48dvh;
  overflow: auto;
  color: #c3d6df;
  margin: 20px 0 28px;
}
.row {
  justify-content: flex-end;
}
.row button {
  min-width: 86px;
}
.bar button {
  background: none;
  border: 0;
  padding: 4px;
}
.risk h3 svg {
  color: #fbb991;
}
.risk .primary {
  background: #ffac8a;
  color: #431803;
}
</style>
