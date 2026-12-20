<script setup lang="ts">
import { ref, computed, watch } from "vue";
import {
  Archive,
  Download,
  FolderOpen,
  History,
  Save,
  Trash2,
  Undo2,
} from "lucide-vue-next";
import { api, time } from "./api";
type FileRow = {
  name: string;
  xml: string;
  fingerprint: string;
  size: number;
  xmlSize: number;
  time: number;
};
type RecordRow = {
  Name: string;
  Campaign: string;
  Kind: string;
  Fingerprint: string;
  Size: number;
  Time: number;
};
type Status = {
  Revision: number;
  Busy: boolean;
  Pending: number;
  Error: string;
  Last: number;
};
type Campaigns = {
  files: FileRow[];
  records: RecordRow[] | null;
  archiveError: string;
  root: string;
  custom: string;
  directory: string;
  auto: boolean;
  keep: number;
  watch: Status;
};
const props = defineProps<{
  data: Campaigns;
  demo: boolean;
  connected: boolean;
  running: boolean;
  busy: boolean;
  status?: Status;
  ask: (text: string, action?: string) => Promise<boolean | undefined>;
}>();
const emit = defineEmits<{
  loaded: [data: Campaigns];
  message: [msg: string, error?: boolean];
  dirty: [value: boolean];
}>();
const folder = ref(props.data.custom);
const auto = ref(props.data.auto);
const keep = ref(props.data.keep);
const validKeep = computed(
  () => Number.isInteger(keep.value) && keep.value >= 1 && keep.value <= 10000,
);
const selection = ref("");
const count = ref(10);
const pending = ref(false);
const list = ref<HTMLElement>();
const watcher = computed(() =>
  props.status?.Revision && props.status.Revision >= props.data.watch.Revision
    ? props.status
    : props.data.watch,
);
const records = computed(() => props.data.records || []);
const history = computed(() =>
  records.value.filter(
    (r) => !selection.value || (r.Campaign || "*") === selection.value,
  ),
);
const dirty = computed(
  () =>
    keep.value !== props.data.keep ||
    folder.value !== props.data.custom ||
    auto.value !== props.data.auto,
);
const disabled = computed(
  () => pending.value || !props.connected || props.busy || watcher.value?.Busy,
);
const locked = computed(
  () =>
    disabled.value || props.running || dirty.value || !!props.data.archiveError,
);
const groups = computed(() =>
  Array.from(
    new Set([
      ...props.data.files.map((f) => f.name),
      ...records.value.map((r) => r.Campaign).filter(Boolean),
    ]),
  ),
);
const totals = computed(() => {
  const m = new Map<string, number>();
  for (const r of records.value)
    if (r.Campaign) m.set(r.Campaign, (m.get(r.Campaign) || 0) + 1);
  return m;
});
watch(dirty, (v) => emit("dirty", v), { immediate: true });
watch(selection, () => (count.value = 10));
const bytes = (n: number) =>
  n >= 1048576 ? (n / 1048576).toFixed(2) + " MB" : Math.ceil(n / 1024) + " KB";
const link = (name: string) => "/api/download?name=" + encodeURIComponent(name);
function showHistory(name: string) {
  selection.value = name;
  list.value?.scrollIntoView({ block: "start", behavior: "smooth" });
}
let request = 0;
async function refresh() {
  const ticket = ++request;
  const results = await api("saves");
  if (ticket === request) emit("loaded", results);
}
watch(
  () => props.status?.Revision,
  async (revision) => {
    if (!revision || pending.value || revision === props.data.watch.Revision)
      return;
    try {
      await refresh();
    } catch (e: any) {
      emit("message", e.message, true);
    }
  },
);
async function run(
  op: string,
  args: Record<string, unknown>,
  ok: string,
  confirm?: string,
  label?: string,
) {
  if (pending.value) return;
  const root = props.data.root;
  if (confirm && !(await props.ask(confirm, label))) return;
  pending.value = true;
  try {
    await api(op, { Value: root, ...args });
    if (op === "saves.settings") {
      folder.value = folder.value.trim().replace(/^"|"$/g, "");
      emit("dirty", false);
    }
    emit("message", ok);
    const updated = await api("saves");
    ++request;
    if (op === "saves.settings") {
      folder.value = updated.custom;
      auto.value = updated.auto;
      keep.value = updated.keep;
      selection.value = "";
    }
    emit("loaded", updated);
  } catch (e: any) {
    emit("message", e.message, true);
  } finally {
    pending.value = false;
  }
}
function saveOptions() {
  if (!validKeep.value) return;
  const lower =
    folder.value === props.data.custom && keep.value < props.data.keep;
  return run(
    "saves.settings",
    {
      Config: {
        Backups: folder.value,
        AutoBackup: auto.value,
        AutoBackupKeep: keep.value,
      },
    },
    "已保存备份设置",
    lower && records.value.some((r) => r.Kind === "自动备份")
      ? "每个战役只保留最近 " +
          keep.value +
          " 份自动备份。保存后立即删除当前目录中超出上限的最早自动备份。手动备份、删除前和恢复前备份均保留。"
      : undefined,
    "保存并清理",
  );
}
function one(f: FileRow) {
  return run(
    "backup",
    { Name: f.name, Hash: f.fingerprint },
    "已创建 " + f.name + " 的专属备份",
  );
}
function remove(f: FileRow) {
  const files = f.name + (f.xml ? "\n" + f.xml : "");
  return run(
    "saves.delete",
    { Name: f.name, Hash: f.fingerprint },
    "已创建删除前备份并删除 " + f.name,
    "确认删除这个战役存档？\n\n" +
      files +
      "\n\n先生成并校验专属备份，成功后才移除以上文件。游戏自己的 .bk0、.bk1、.bk2 和其他战役不受影响。",
    "确认删除存档",
  );
}
function restore(r: RecordRow) {
  return run(
    "restore",
    { Name: r.Name, Hash: r.Fingerprint },
    "恢复完成",
    "恢复 " +
      (r.Campaign || "备份中的战役") +
      "？\n" +
      r.Name +
      "\n\n先备份即将覆盖的存档，再恢复压缩包中的同名文件。旧备份缺少角色 XML 时，会保留已有角色文件。",
    "确认恢复",
  );
}
</script>
<template>
  <section class="pad campaigns">
    <div class="bar">
      <h3><FolderOpen />战役文件 · {{ data.files.length }}</h3>
      <button
        class="primary"
        :disabled="locked || !data.files.length"
        @click="run('backup', {}, '已备份全部战役')"
      >
        <Archive />全部备份
      </button>
    </div>
    <small
      >按名称配对 .save 和 _CharacterData.xml，忽略游戏的 .bk0、.bk1、.bk2
      等轮换备份。</small
    >
    <div v-if="running" class="notice">
      停服后可手动备份、删除或恢复。{{
        data.auto ? "变更监测会继续运行。" : ""
      }}
    </div>
    <div v-if="dirty" class="notice warn">
      备份设置有改动，请保存或撤销后继续。
    </div>
    <div v-if="data.archiveError" class="notice warn">
      备份目录不可用 · {{ data.archiveError }}
    </div>
    <div class="empty" v-if="!data.files.length">
      当前目录没有战役存档，可从下方备份记录恢复。
    </div>
    <div v-for="f in data.files" class="line campaign" :key="f.name">
      <div class="push">
        <strong>{{ f.name }}</strong><small
          >{{ bytes(f.size) }} · {{ time(f.time) }}</small
        >
        <small v-if="f.xml">{{ f.xml }} · {{ bytes(f.xmlSize) }}</small>
        <small v-else class="warn"
          >没有配对的角色 XML，备份将只包含 .save</small
        >
      </div>
      <div class="row tools">
        <a
          :href="link(f.name)"
          :download="f.name"
          :aria-label="'下载 ' + f.name"
          title="只下载 .save 文件"
          ><Download
        /></a>
        <button :disabled="locked" @click="one(f)">单独备份</button>
        <button @click="showHistory(f.name)">
          专属记录 · {{ totals.get(f.name) || 0 }}
        </button>
        <button class="danger" :disabled="locked" @click="remove(f)">
          <Trash2 />删除
        </button>
      </div>
    </div>
  </section>
  <section class="pad campaigns options">
    <div class="bar">
      <h3><Save />备份设置</h3>
      <span class="signal" :class="{ on: data.auto && !watcher.Error }"
        ><i />{{
          !data.auto
            ? "监测关闭"
            : watcher.Busy
              ? "正在备份"
              : watcher.Error
                ? "等待重试"
                : watcher.Pending
                  ? "等待写入完成"
                  : "监测中"
        }}</span
      >
    </div>
    <label class="check"
      ><input type="checkbox" v-model="auto" />存档变更时自动备份</label
    >
    <small
      >面板运行时每 2 秒检查一次，文件稳定 6
      秒后备份发生变化的战役。关闭网页不影响监测。</small
    >
    <label
      >每个战役保留的自动备份份数<input
        type="number"
        min="1"
        max="10000"
        step="1"
        v-model.number="keep"
    /></label>
    <small v-if="!validKeep" class="warn">请输入 1 到 10000 之间的整数。</small>
    <small
      >按战役独立计数，超过上限先删除最早的自动备份。手动备份、删除前和恢复前备份永久保留。</small
    >
    <small v-if="data.auto && watcher.Last"
      >上次自动备份 · {{ time(watcher.Last) }}</small
    >
    <div class="warn" v-if="data.auto && watcher.Error">
      {{ watcher.Error }}
    </div>
    <label
      >备份目录（可选）<input
        v-model="folder"
        aria-label="备份目录"
        :disabled="demo"
        placeholder="留空使用面板目录下的 data\backups"
    /></label>
    <small
      >当前目录 ·
      {{
        demo ? "模拟环境 / data / backups" : data.directory
      }}。切换目录后原备份保留在原位置。</small
    >
    <div class="row">
      <button
        class="primary"
        :disabled="disabled || !dirty || !validKeep"
        @click="saveOptions"
      >
        保存备份设置
      </button>
      <button
        v-if="dirty"
        @click="
          folder = data.custom;
          auto = data.auto;
          keep = data.keep;
        "
      >
        撤销改动
      </button>
      <button v-if="folder" @click="folder = ''">恢复默认目录</button>
    </div>
  </section>
  <section class="pad campaigns history" ref="list">
    <div class="bar">
      <h3><History />备份记录 · {{ history.length }}</h3>
      <select v-model="selection" aria-label="按战役筛选备份">
        <option value="">所有备份</option>
        <option value="*">全服与旧版备份</option>
        <option v-for="n in groups" :key="n" :value="n">
          {{ n }} · 专属备份
        </option>
      </select>
    </div>
    <div v-if="!history.length" class="empty">暂无匹配的备份记录</div>
    <div
      class="line archive"
      v-for="r in history.slice(0, count)"
      :key="r.Name"
    >
      <div class="push">
        <strong>{{ r.Campaign || "全服与旧版备份" }}</strong><span
          class="kind"
          >{{ r.Kind }}</span
        >
        <small :title="r.Name"
          >{{ time(r.Time) }} · {{ bytes(r.Size) }} ·
          {{ r.Name.split("/").at(-1) }}</small
        >
      </div>
      <div class="row tools">
        <a
          :href="link(r.Name)"
          :download="r.Name.split('/').at(-1)"
          :aria-label="'下载备份 ' + r.Name"
          title="下载 ZIP"
          ><Download
        /></a>
        <button :disabled="locked" @click="restore(r)"><Undo2 />恢复</button>
      </div>
    </div>
    <button v-if="history.length > count" @click="count += 20">
      加载更多（剩余 {{ history.length - count }}）
    </button>
  </section>
</template>
<style scoped>
.campaigns {
  overflow-wrap: anywhere;
}
.campaigns small {
  display: block;
  line-height: 1.6;
}
.campaigns .push small {
  margin-top: 5px;
}
.campaigns .tools {
  gap: 8px;
}
.tools a {
  padding: 10px;
  display: inline-flex;
}
.options .row {
  justify-content: flex-start;
}
.history {
  scroll-margin-top: 88px;
}
.history select {
  max-width: 100%;
  min-width: 0;
  flex: 0 1 285px;
}
.kind {
  margin-left: 10px;
  display: inline-block;
  font-size: 12px;
  color: var(--primary);
  background: var(--overlay);
  padding: 4px 7px;
  border-radius: 4px;
}
@media (max-width: 760px) {
  .campaigns .line {
    align-items: stretch;
    flex-direction: column;
    gap: 12px;
  }
  .campaigns .tools {
    gap: 6px;
  }
  .campaigns .bar {
    flex-wrap: wrap;
  }
  .tools a {
    padding: 6px;
  }
  .tools button {
    flex: 1 1 auto;
  }
  .history select {
    flex: 1 1 100%;
  }
}
</style>
