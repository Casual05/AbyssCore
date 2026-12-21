<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Download, RefreshCw, Undo2, ExternalLink } from "lucide-vue-next";
import { api } from "./api";
type Status = {
  Root: string;
  Local: string;
  Remote: string;
  Hash: string;
  Phase: string;
  Message: string;
  Backup: string;
  Failed: boolean;
  Pending: boolean;
  Installed: boolean;
  Running: boolean;
};
const props = defineProps<{
  platform: string;
  root: string;
  demo: boolean;
  unapplied?: boolean;
  connected: boolean;
  live: { pid?: number; retry?: number; busy?: string; ep?: Status };
}>();
const emit = defineEmits<{
  action: [op: string, data: Record<string, string>, question: string];
}>();
const local = ref<Status>();
const error = ref("");
const state = computed(() =>
  props.root && props.live.ep?.Root === props.root
    ? props.live.ep
    : local.value?.Root === props.root
      ? local.value
      : undefined,
);
const busy = computed(
  () =>
    !props.connected ||
    props.demo ||
    props.unapplied ||
    !props.root ||
    !!props.live.busy ||
    state.value?.Running,
);
const stopped = computed(() => !props.live.pid && !props.live.retry);
const mismatch = computed(
  () => !!state.value?.Remote && state.value.Remote !== state.value.Local,
);
let request = 0;
watch(
  [() => props.root, () => props.live.busy],
  async () => {
    const ticket = ++request;
    if (props.demo || !props.root || props.live.busy) return;
    error.value = "";
    try {
      const data = await api("ep.status");
      if (ticket === request && data.Root === props.root) local.value = data;
    } catch (e: any) {
      if (ticket === request) error.value = e.message;
    }
  },
  { immediate: true },
);
function install() {
  const s = state.value;
  emit(
    "action",
    "ep.install",
    { Value: props.root, Hash: s?.Remote ? s.Hash : "" },
    "安装第三方 BarotraumaEP " +
      props.platform +
      " x64 标准补丁？\n目标目录 " +
      props.root +
      "\n面板会核验 GitHub SHA-256 和游戏版本，备份后覆盖同名文件。已有的自定义 DLL 或 LuaCs 补丁可能被替换。安装后不会自动开服。",
  );
}
</script>
<template>
  <section class="pad ep">
    <div class="bar">
      <h3><Download />BarotraumaEP</h3>
      <a
        href="https://github.com/NotAlwaysTrue/BarotraumaEP/releases/tag/Release"
        target="_blank"
        rel="noopener noreferrer"
        >GitHub Release <ExternalLink
      /></a>
    </div>
    <p>
      {{ platform }} Server x64 · 第三方性能补丁。保留原启动器和 .NET
      运行时，安装前自动检查版本。
    </p>
    <div class="versions">
      <div>
        <small>本地服务端</small><strong>{{ state?.Local || "—" }}</strong>
      </div>
      <div>
        <small>EP 所需版本</small
        ><strong :class="{ bad: mismatch }">{{
          state?.Remote || "待检查"
        }}</strong>
      </div>
      <div>
        <small>发布包 SHA-256</small
        ><code :title="state?.Hash">{{
          state?.Hash ? state.Hash.slice(0, 12) + "…" : "—"
        }}</code>
      </div>
    </div>
    <p v-if="demo">模拟环境仅展示安装入口，不会下载或写入补丁。</p>
    <p v-else-if="!root || unapplied" class="warn">
      请先保存服务端路径，等待路径生效。
    </p>
    <template v-else>
      <div v-if="state?.Running" role="status">
        <progress class="wide" aria-label="EP 安装进度" />{{ state.Phase }}
      </div>
      <p
        v-else-if="error || state?.Message"
        role="status"
        :class="{ warn: error || state?.Failed }"
      >
        {{ error || state?.Message }}
      </p>
      <p v-if="state?.Pending" class="warn">上次操作未完成，请先恢复备份。</p>
      <small v-if="!stopped">开服期间可以检查版本，安装或回滚请先停服。</small>
      <small v-if="state?.Backup"
        >备份 · .abyss-ep-backups/{{ state.Backup }}</small
      >
    </template>
    <div class="row">
      <button
        :disabled="busy || state?.Pending"
        @click="emit('action', 'ep.check', { Value: root }, '')"
      >
        <RefreshCw />检查 EP 版本
      </button>
      <button
        class="primary"
        :disabled="
          busy ||
          !stopped ||
          (state && !state.Local) ||
          state?.Pending ||
          state?.Installed ||
          mismatch
        "
        @click="install"
      >
        <Download />{{ state?.Installed ? "已安装当前版本" : "一键安装 EP" }}
      </button>
      <button
        v-if="state?.Backup"
        :disabled="busy || !stopped"
        @click="
          emit(
            'action',
            'ep.rollback',
            { Value: root, Name: state.Backup },
            '恢复上一次安装 EP 前的文件？将移除该次安装新增的补丁文件，并恢复被替换的原件。\n' +
              root,
          )
        "
      >
        <Undo2 />恢复 EP 备份
      </button>
    </div>
  </section>
</template>
<style scoped>
.ep {
  overflow-wrap: anywhere;
}
.versions {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(135px, 100%), 1fr));
  gap: 14px;
  background: var(--base);
  border-radius: var(--radius-card);
  padding: 16px;
}
.versions small {
  display: block;
  margin-bottom: 6px;
}
.versions strong,
code {
  font:
    600 16px Consolas,
    monospace;
}
a {
  font-size: 13px;
  text-transform: none;
}
@media (max-width: 520px) {
  .versions {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .versions div:last-child {
    grid-column: 1 / -1;
  }
  .ep .row button {
    flex: 1 1 auto;
  }
}
progress {
  accent-color: var(--mint);
}
</style>
