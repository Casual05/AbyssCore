<script setup lang="ts">
import { version } from "../package.json";
import { ref, computed, onMounted, nextTick, watch } from "vue";
import {
  CheckCircle2,
  CircleAlert,
  Waves,
  Settings2,
  FolderOpen,
  WifiOff,
  Layers3,
  GripVertical,
  ScrollText,
  Network,
  LayoutDashboard,
  Terminal,
  SlidersHorizontal,
  Users,
  Boxes,
  Archive,
  ChartNoAxesCombined,
  CalendarClock,
  Settings,
  LogOut,
  Menu,
  Play,
  RotateCw,
  Square,
  ArrowUpRight,
  Cpu,
  MemoryStick,
  Clock3,
  X,
  ChevronRight,
  ShieldCheck,
  RefreshCw,
  Radio,
  ArrowUp,
  ArrowDown,
  Download,
} from "lucide-vue-next";
import ServerEditor from "./ServerEditor.vue";
import CommandInput from "./CommandInput.vue";
import { permissions, playerArg } from "./commands";
import TerminalText from "./TerminalText.vue";
import metadata from "./serverFields.json";
import Jump from "./Jump.vue";
import Confirm from "./Confirm.vue";
import Spark from "./Spark.vue";
import Sea from "./Sea.vue";
import { api, request, labels, time, duration, exportFile } from "./api";
const wideLogin = window.innerWidth > 850;
const titles = [
  "总览",
  "实时控制台",
  "服务器设置",
  "玩家管理",
  "模组管理",
  "战役与存档",
  "日志中心",
  "定时任务",
  "面板设置",
];
const icons = [
  LayoutDashboard,
  Terminal,
  SlidersHorizontal,
  Users,
  Boxes,
  Archive,
  ChartNoAxesCombined,
  CalendarClock,
  Settings,
];
const page = ref(0),
  drawer = ref(false),
  session = ref<any>({}),
  pass = ref(""),
  again = ref(""),
  message = ref(""),
  bad = ref(false),
  connected = ref(false);
const live = ref<any>({}),
  logs = ref<any[]>([]),
  points = ref<any[]>([]),
  conf = ref<any>({}),
  c = computed(() => conf.value.config || {}),
  running = computed(() => !!live.value.pid);
const follow = ref(true);
function trackScroll() {
  if (box.value)
    follow.value =
      box.value.scrollHeight - box.value.clientHeight - box.value.scrollTop <
      26;
}
const box = ref<HTMLElement>(),
  cmd = ref(""),
  filter = ref(""),
  paused = ref(false),
  frozen = ref<any[]>([]),
  history = ref<string[]>([]),
  index = ref(0);
const form = ref<any>({}),
  draft = ref<any>({}),
  models = ref<string[]>([]),
  aiStatus = ref(""),
  pathForm = ref<Record<string, string>>({}),
  newKey = ref(""),
  old = ref(""),
  newPass = ref(""),
  clearKey = ref(false);
const mods = ref<any>({}),
  id = ref(""),
  modSearch = ref(""),
  modFolder = ref(""),
  zip = ref<File>(),
  details = ref<any[]>([]),
  saves = ref<any>({}),
  results = ref<any[]>([]),
  report = ref<any>({}),
  kind = ref(""),
  query = ref(""),
  loading = ref(false),
  player = ref(""),
  perm = ref("Kick");
const dialog = ref<InstanceType<typeof Confirm>>();
const ask = async (text: string, action?: string) =>
  dialog.value?.ask(text, action);
const anim = ref(localStorage.getItem("abyss-motion") !== "off");
watch(
  anim,
  (val) => {
    document.documentElement.classList.toggle("still", !val);
    localStorage.setItem("abyss-motion", val ? "on" : "off");
  },
  { immediate: true },
);
const theme = ref(localStorage.getItem("abyss-theme") || "system");
watch(
  theme,
  (val) => {
    if (val === "system") document.documentElement.removeAttribute("data-theme");
    else document.documentElement.setAttribute("data-theme", val);
    localStorage.setItem("abyss-theme", val);
  },
  { immediate: true },
);
function cycleTheme() {
  theme.value = theme.value === "system" ? "light" : theme.value === "light" ? "dark" : "system";
}
const overview = ref<any>({}),
  section = ref(0),
  modsSection = ref(0),
  logsSection = ref(0),
  failure = ref(""),
  pending = ref("");
const serverTitle = computed(
  () =>
    overview.value.ServerName ||
    (session.value.demo ? "欧罗巴观测站" : "潜渊症专用服务器"),
);
const mode = computed(
  () =>
    (metadata.GameModeIdentifier.options as Record<string, string>)[
      overview.value.GameModeIdentifier
    ] || overview.value.GameModeIdentifier,
);
const scopes = [
  [],
  ["AutoPanel", "AutoGame", "Recovery", "PlainPipe", "Days"],
  ["Model", "Limit", "RoundAI", "CrashAI", "DailyAI"],
  [],
  ["BackupAt", "RestartAt", "AnnounceAt", "DailyAt", "Announcement"],
];
const savedConfig = ref<any>({}),
  savedOrder = ref(""),
  savedAccess = ref("");
function accessSnapshot() {
  return JSON.stringify([
    conf.value.ip,
    conf.value.port,
    conf.value.plain,
    conf.value.public,
  ]);
}
function changed(i: number) {
  if (i === 0)
    return paths.some((k) => pathForm.value[k] !== conf.value.paths?.[k]);
  if (i === 3)
    return (
      !!old.value || !!newPass.value || savedAccess.value !== accessSnapshot()
    );
  return (
    scopes[i].some((k) => savedConfig.value[k] !== c.value[k]) ||
    (i === 2 && (!!newKey.value || clearKey.value))
  );
}
const dirty = computed(() => {
  if (loading.value) return false;
  if (page.value === 2)
    return Object.keys(draft.value).some(
      (k) => draft.value[k] !== form.value.fields?.[k],
    );
  if (page.value === 4)
    return (
      !!mods.value.hash && JSON.stringify(enabled.value) !== savedOrder.value
    );
  if (page.value === 7) return changed(4);
  return page.value === 8 && [0, 1, 2, 3].some(changed);
});
window.addEventListener("beforeunload", (event) => {
  if (dirty.value) {
    event.preventDefault();
    event.returnValue = true;
  }
});
window.addEventListener("keydown", (e) => {
  if (e.key === "Escape") drawer.value = false;
});
const drag = ref("");
const imported = ref<string[]>([]),
  filterMods = ref("all");
const selectedIDs = computed(() => [
  ...new Set<string>(
    enabled.value.map((k) => items.value[k]?.ID).filter((v) => v && v !== "0"),
  ),
]);
const workshopLogs = computed(() =>
  logs.value.filter((x) => x.Src === "工坊").slice(-10),
);
function findLocal(id: string) {
  return (
    Object.keys(items.value).find(
      (k) =>
        items.value[k].ID === id &&
        items.value[k].Side &&
        /\/LocalMods\//i.test(k),
    ) ||
    Object.keys(items.value).find(
      (k) => items.value[k].ID === id && items.value[k].Side,
    )
  );
}
const missing = computed(() => imported.value.filter((x) => !findLocal(x)));
async function importList(f?: File) {
  if (!f) return;
  if (f.size > 2 * 1024 * 1024) throw Error("清单超过 2 MB");
  const raw = await f.text();
  let ids: string[] = [];
  if (/\.cmd$/i.test(f.name)) {
    ids = Array.from(
      raw.matchAll(/workshop_download_item\s+602960\s+(\d+)/gi),
      (m) => m[1],
    );
  } else {
    const xml = new DOMParser().parseFromString(raw, "application/xml");
    if (xml.querySelector("parsererror")) throw Error("XML 格式错误");
    for (const child of xml.documentElement.children) {
      if (child.tagName.toLowerCase() === "workshop")
        ids.push(child.getAttribute("id") || "");
    }
  }
  imported.value = [...new Set(ids.filter((x) => /^\d{1,20}$/.test(x)))];
  if (!imported.value.length)
    throw Error("未识别 Workshop 清单或 602960 下载项");
}
async function batch(op: string, ids: string[]) {
  if (!ids.length) throw Error("没有可操作的工坊项目");
  await act(
    op,
    { Order: ids },
    (op === "sync" ? "从缓存同步" : "从 SteamCMD 下载并同步") +
      " " +
      ids.length +
      " 项到 LocalMods？已有同 ID 的数字目录或旧版 Workshop-ID 文件夹会先备份再替换。\n" +
      ids.slice(0, 18).join("、") +
      (ids.length > 18 ? " …" : ""),
  );
}
async function applyList() {
  if (missing.value.length || !mods.value.hash)
    throw Error("请先安装缺失项并刷新");
  if (await ask("用导入顺序替换当前勾选？保存后才会生效。")) {
    mods.value.order = imported.value.map(findLocal);
    modsSection.value = 0;
    filterMods.value = "all";
    modSearch.value = "";
  }
}
function toggleMod(p: string) {
  let i = enabled.value.indexOf(p);
  if (i >= 0) enabled.value.splice(i, 1);
  else enabled.value.push(p);
}

function dropAt(p: string) {
  if (
    drag.value &&
    enabled.value.includes(drag.value) &&
    enabled.value.includes(p)
  )
    move(
      drag.value,
      enabled.value.indexOf(p) - enabled.value.indexOf(drag.value),
    );
  drag.value = "";
}
const enabled = computed<string[]>(() => mods.value.order || []),
  items = computed<any>(() => mods.value.items || {});
const modsList = computed(() =>
  [
    ...enabled.value,
    ...Object.keys(items.value).filter((k) => !enabled.value.includes(k)),
  ].filter(
    (k) =>
      (filterMods.value === "all" ||
        (filterMods.value === "enabled") === enabled.value.includes(k)) &&
      (items.value[k].Name + k + items.value[k].ID)
        .toLowerCase()
        .includes(modSearch.value.toLowerCase()),
  ),
);
let timer: any, socket: WebSocket | undefined;
function notify(s: string, error = false) {
  message.value = s;
  bad.value = error;
  clearTimeout(timer);
  timer = setTimeout(() => (message.value = ""), error ? 6200 : 3000);
}
async function safe(fn: () => any) {
  try {
    await fn();
  } catch (e: any) {
    notify(e.message, true);
  }
}
async function init() {
  session.value = await request("session");
  if (session.value.ok) {
    overview.value = await api("overview");
    conf.value = await api("config");
    if (!conf.value.port) conf.value.port = 8843;
    connect();
  }
}
onMounted(() => safe(init));
async function login() {
  if (session.value.setup && pass.value !== again.value)
    throw Error("两次密码不一致");
  await request("auth", {
    Op: session.value.setup ? "setup" : "login",
    Password: pass.value,
  });
  pass.value = again.value = "";
  await init();
  if (!c.value.Root) go(8);
}
async function logout() {
  if (dirty.value && !(await ask("退出会丢弃本页未保存的修改。", "退出登录")))
    return;
  loading.value = true;
  await api("logout");
  location.reload();
}
function connect() {
  const ws = (socket = new WebSocket(
    (location.protocol === "https:" ? "wss://" : "ws://") +
      location.host +
      "/api/live",
  ));
  ws.onmessage = (e) => {
    connected.value = true;
    let d = JSON.parse(e.data);
    live.value = d;
    points.value = [...points.value, { cpu: d.cpu, mem: d.mem }].slice(-36);
    if (
      pending.value &&
      (pending.value === "start" ? !!d.pid : !d.pid || d.state === "停止中")
    )
      pending.value = "";

    if (d.logs.length) {
      const lastAI = d.logs.filter((x: any) => x.Src === "AI").at(-1);
      if (lastAI) aiStatus.value = lastAI.Msg;
      logs.value = [
        ...logs.value,
        ...d.logs.filter((l: any) => l.ID > (logs.value.at(-1)?.ID || 0)),
      ].slice(-1000);
      scroll();
      if (
        logs.value.length > d.logs.length &&
        d.logs.some((l: any) => ["AI", "工坊", "任务"].includes(l.Src))
      ) {
        const notice = d.logs
          .filter(
            (l: any) =>
              l.Src === "AI" ||
              l.Src === "任务" ||
              l.Msg.includes("模组任务结束"),
          )
          .at(-1);
        if (notice) notify(notice.Msg, /失败|错误|未执行/.test(notice.Msg));
        if (page.value === 6) safe(refresh);
      }
    }
  };
  ws.onclose = () => {
    connected.value = false;
    setTimeout(async () => {
      try {
        if (!(await request("session")).ok) {
          location.reload();
          return;
        }
      } catch {}
      connect();
    }, 3000);
  };
}
function scroll() {
  nextTick(() => {
    if (box.value && !paused.value && follow.value)
      box.value.scrollTop = box.value.scrollHeight;
  });
}
async function go(n: number, tab = 0) {
  drawer.value = false;
  if (n === 8) section.value = tab;
  if (n === 4) modsSection.value = tab;
  if (n === 6) logsSection.value = tab;
  if (n === page.value) {
    window.scrollTo(0, 0);
    return;
  }
  if (
    dirty.value &&
    !(await ask("离开会丢弃本页尚未保存的修改。", "丢弃并离开"))
  )
    return;
  page.value = n;
  window.scrollTo(0, 0);
  safe(refresh);
  scroll();
}
async function reloadPage() {
  if (!dirty.value || (await ask("刷新会丢弃本页尚未保存的修改。", "重新加载")))
    await refresh();
}
let loadID = 0;
async function refresh() {
  const ticket = ++loadID;
  failure.value = "";

  let p = page.value;
  loading.value = true;
  try {
    if (p === 0) {
      const [view, cfg] = await Promise.all([api("overview"), api("config")]);
      if (ticket !== loadID) return;
      overview.value = view;
      conf.value = cfg;
    }
    if (p === 2) {
      draft.value = {};
      form.value = {};
      form.value = await api("settings");
      draft.value = { ...form.value.fields };
    }
    if (p === 4) {
      mods.value = {};
      mods.value = await api("mods");
      savedOrder.value = JSON.stringify(mods.value.order);
      details.value = [];
    }
    if (p === 5) saves.value = await api("saves");
    if (p === 6) {
      report.value = await api("report");
      results.value = (
        await api("logs", { Name: kind.value, Value: query.value })
      ).reverse();
    }
    if (p >= 7) {
      const cfg = await api("config");
      if (ticket !== loadID) return;
      conf.value = cfg;
      pathForm.value = { ...conf.value.paths };
      conf.value.port ||= session.value.demo ? 8844 : 8843;
      savedConfig.value = { ...c.value };
      savedAccess.value = accessSnapshot();
    }
  } catch (err: any) {
    if (ticket === loadID) failure.value = err.message;
  } finally {
    if (ticket === loadID) loading.value = false;
  }
}
async function act(op: string, data: any = {}, question = "") {
  const actions: Record<string, string> = {
    start: "开服",
    stop: "停服",
    restart: "重启",
    kill: "强制停止",
    backup: "备份",
    restore: "恢复存档",
    update: "更新服务端",
    test: "测试连接",
    ai: "发送分析",
    workshop: "下载并同步",
    rollback: "回滚",
    sync: "同步缓存",
  };
  if (question && !(await ask(question, actions[op]))) return;
  const lifecycle = ["start", "stop", "restart", "kill"].includes(op);
  if (lifecycle) {
    if (pending.value) return;
    pending.value = op;
  }
  try {
    await api(op, data);
    notify(
      op === "backup" || op === "restore"
        ? actions[op] + "完成"
        : (actions[op] || op) + "请求已发送",
    );
  } catch (err) {
    pending.value = "";
    throw err;
  }
  if (lifecycle)
    setTimeout(() => {
      if (pending.value === op) pending.value = "";
    }, 3500);
}
async function send(value = cmd.value) {
  if (!connected.value || !running.value || live.value.inputFailed)
    throw Error("控制台当前不可写");
  if (!value.trim()) return;
  if (/^giveprem(?:\s|$)/i.test(value.trim()))
    throw Error("授予权限请用 giveperm，按 Tab 可修正拼写");
  await api("send", { Value: value.trimEnd() });
  if (!/password|secret|token|api.?key|密码/i.test(value))
    history.value.push(value);
  index.value = history.value.length;
  if (cmd.value === value) cmd.value = "";
  follow.value = true;
  paused.value = false;
  scroll();
}
function recall(delta: number) {
  index.value = Math.max(
    0,
    Math.min(history.value.length, index.value + delta),
  );
  cmd.value = history.value[index.value] || "";
}
function pause() {
  frozen.value = logs.value;
  paused.value = !paused.value;
  follow.value = true;
  scroll();
}
const visible = computed(() =>
  (paused.value ? frozen.value : logs.value)
    .filter((l) => l.Msg.toLowerCase().includes(filter.value.toLowerCase()))
    .slice(page.value === 0 ? -7 : -1000),
);
const metrics = computed(() =>
  !running.value
    ? [
        {
          label: "游戏端口",
          v: overview.value.port || "—",
          unit: "",
          icon: Network,
          key: "",
        },
        {
          label: "玩家上限",
          v: overview.value.MaxPlayers || "—",
          unit: "人",
          icon: Users,
          key: "",
        },
        {
          label: "启用模组",
          v: overview.value.mods ?? "—",
          unit: "个",
          icon: Boxes,
          key: "",
        },
        {
          label: "崩溃恢复",
          v: c.value.Recovery ? "已开启" : "已关闭",
          unit: "",
          icon: RotateCw,
          key: "",
        },
      ]
    : [
        {
          label: "进程 CPU",
          v: (live.value.cpu || 0).toFixed(1),
          unit: "%",
          icon: Cpu,
          key: "cpu",
        },
        {
          label: "内存占用",
          v: live.value.mem || 0,
          unit: "MB",
          icon: MemoryStick,
          key: "mem",
        },
        {
          label: "在线观测",
          v: Object.keys(live.value.players || {}).length || "—",
          unit: overview.value.MaxPlayers
            ? "/ " + overview.value.MaxPlayers + " 人"
            : "人",
          icon: Users,
          key: "",
        },
        {
          label: "运行时间",
          v: duration(live.value.up),
          unit: "",
          icon: Clock3,
          key: "",
        },
      ],
);
const chips = computed(() => [
  {
    icon: SlidersHorizontal,
    label: "服务器设置",
    hint: mode.value || "房间与规则",
    page: 2,
  },
  {
    icon: Boxes,
    label: "模组管理",
    hint:
      overview.value.mods == null
        ? "加载顺序"
        : overview.value.mods + " 个已启用",
    page: 4,
  },
  {
    icon: Archive,
    label: "战役与存档",
    hint: c.value.Saves ? "备份与恢复" : "未配置目录",
    page: 5,
  },
  { icon: ScrollText, label: "日志中心", hint: "事件与报告", page: 6 },
]);
async function savePaths() {
  const msg = await api("paths.save", { Config: pathForm.value });
  const updated = await api("config");
  conf.value.pending = updated.pending;
  conf.value.paths = updated.paths;
  pathForm.value = { ...updated.paths };
  Object.assign(
    c.value,
    Object.fromEntries(paths.map((k) => [k, updated.config[k]])),
  );
  notify(msg);
}
async function detectPaths() {
  pathForm.value = await api("paths.detect", { Config: pathForm.value });
  notify("已补全可推断的空白路径，核对后保存");
}
async function saveConfig() {
  const i = page.value === 7 ? 4 : section.value;
  const payload = { ...savedConfig.value };
  for (const k of scopes[i]) payload[k] = c.value[k];
  await api("config.save", {
    Config: payload,
    Value: i === 2 ? newKey.value : "",
    Name: i === 2 && clearKey.value ? "clear" : "",
  });
  savedConfig.value = payload;
  if (i === 2) {
    if (newKey.value || clearKey.value) conf.value.key = !!newKey.value;
    newKey.value = "";
    clearKey.value = false;
  }
  notify("已保存" + (i === 4 ? "定时计划" : i === 2 ? " AI 设置" : "运行策略"));
}
async function change() {
  if ([0, 1, 2].some(changed))
    throw Error("其他分区还有未保存的修改，请先保存再注销");
  if (
    !(await ask("保存后会注销所有会话。更改监听方式需要重启面板，建议先停服。"))
  )
    return;
  await api("access", {
    Old: old.value,
    Password: newPass.value,
    Public: conf.value.public,
    Plain: conf.value.plain,
    IP: conf.value.ip,
    Port: Number(conf.value.port),
  });
  loading.value = true;
  location.reload();
}
async function saveXml() {
  const fields = Object.fromEntries(
    Object.entries(draft.value).filter(([k, v]) => v !== form.value.fields[k]),
  );
  const names = Object.keys(fields);
  if (!names.length) throw Error("没有变更");
  if (
    !(await ask(
      "停服保存下列字段并自动备份原件？\n" +
        names
          .map((k) => {
            const title = (metadata as any)[k]?.title || k;
            if (k.toLowerCase() === "password") return title + " · 已修改";
            if (
              fields[k] === "" &&
              ["number", "percentage", "float"].includes(
                (metadata as any)[k]?.type,
              )
            )
              throw Error(title + " 不能为空");
            return title + "  " + form.value.fields[k] + " → " + fields[k];
          })
          .join("\n"),
    ))
  )
    return;
  await api("settings.save", { Fields: fields, Hash: form.value.hash });
  await refresh();
  notify("已保存，下次开服生效");
}
function move(p: string, by: number) {
  let a = enabled.value,
    i = a.indexOf(p);
  if (i + by >= 0 && i + by < a.length) {
    a.splice(i, 1);
    a.splice(i + by, 0, p);
  }
}
async function saveMods() {
  if (!(await ask("确认替换启用列表与加载顺序？仅启用可信来源的代码。")))
    return;
  await api("mods.save", { Order: enabled.value, Hash: mods.value.hash });
  await refresh();
  notify("顺序已保存");
}
async function preset(e: Event) {
  let input = e.target as HTMLInputElement,
    f = input.files?.[0];
  if (!f) return;
  input.value = "";
  let data = JSON.parse(await f.text());
  let order = data.map((m: any) =>
    Object.keys(items.value).find((k) =>
      m.ID && m.ID !== "0"
        ? m.ID === items.value[k].ID
        : m.Name === items.value[k].Name,
    ),
  );
  if (order.includes(undefined) || new Set(order).size !== order.length)
    throw Error("缺少模组或存在重复项，请先安装");
  mods.value.order = order;
  notify("已载入预设，核对后保存");
}
async function checkMods() {
  const ids = [
    ...new Set<string>(
      Object.values<any>(items.value)
        .map((m) => m.ID)
        .filter((v) => v && v !== "0"),
    ),
  ];
  details.value = [];
  if (!ids.length) throw Error("未识别到工坊 ID");
  for (let i = 0; i < ids.length; i += 100) {
    let part = await api("check", { Order: ids.slice(i, i + 100) });
    for (let m of part || []) {
      const local = Object.values<any>(items.value).find(
        (x) => x.ID === m.Publishedfileid,
      );
      details.value.push({
        ...m,
        newer: local?.Modified && m.Time_updated > local.Modified,
      });
    }
  }
}
async function steam(collection = false) {
  let s = id.value.match(/(?:id=|^)(\d+)/)?.[1];
  if (!s) throw Error("请填写 ID 或工坊链接");
  let order = collection ? await api("collection", { Value: s }) : [s];
  await act(
    "workshop",
    { Order: order },
    "确认下载并替换 LocalMods 中同 ID 的数值或 Workshop-ID 目录？\n" +
      order.join("、"),
  );
}
async function pack() {
  if (
    !(await ask(
      "导出已保存的启用包与加载顺序？模组目录可能含私有配置，请仅保存在可信位置。",
    ))
  )
    return;
  const response = await fetch("/api/pack");
  if (!response.ok) throw Error(await response.text());
  const u = URL.createObjectURL(await response.blob());
  const link = document.createElement("a");
  link.href = u;
  link.download = "abyss-pack.zip";
  link.click();
  setTimeout(() => URL.revokeObjectURL(u), 60000);
}
async function upload() {
  if (!zip.value) throw Error("请选择 ZIP");
  if (dirty.value) throw Error("请先在本地模组中保存加载顺序，再上传");
  if (!(await ask("确认上传可信模组？"))) return;
  await request(
    "upload?name=" + encodeURIComponent(modFolder.value),
    zip.value,
  );
  await refresh();
  const added = Object.keys(items.value)
    .filter((k) => k.includes("/" + modFolder.value + "-mod-"))
    .sort();
  if (
    added.length &&
    (await ask("将导入整合包的顺序载入编辑区？保存后才会生效。"))
  )
    mods.value.order = added;
  notify("上传完成");
}
const afterAction = ref<number>();
watch(
  () => live.value.pid,
  () => {
    player.value = "";
    afterAction.value = undefined;
  },
);
async function playerAction(op: string) {
  const name = player.value.trim(),
    target = playerArg(name);
  if (!target) throw Error("请输入昵称或玩家编号，特殊字符昵称请改用编号");
  const numeric = /^\d+$/.test(name),
    permission = op.endsWith("perm");
  const line =
    (numeric || permission ? op : op.replace(/id$/, "")) +
    " " +
    target +
    (permission ? " " + perm.value : "");
  const { pid, players } = live.value,
    joined = players?.[name];
  if (
    await ask(
      "请核对" + (numeric ? "玩家编号" : "昵称") + "并确认发送 " + line + "？",
    )
  ) {
    if (
      pid !== live.value.pid ||
      (joined && joined !== live.value.players?.[name])
    )
      throw Error("在线状态已变化，请重新核对玩家");
    const last = live.value.last;
    await send(line);
    if (permission) afterAction.value = last;
    else go(1);
  }
}
const paths = ["Root", "Exe", "Steam", "Workshop", "Mods", "Saves", "Logs"];
watch(page, () => {
  pass.value = old.value = newPass.value = newKey.value = "";
  clearKey.value = false;
  paused.value = false;
  follow.value = true;
  filter.value = "";
});
</script>
<template>
  <Confirm ref="dialog" />
  <Transition name="pop"
    ><div
      v-if="message"
      class="toast"
      :class="{ bad }"
      role="status"
      @click="message = ''"
    >
      <component :is="bad ? CircleAlert : CheckCircle2" />{{ message
      }}<X /></div
  ></Transition>
  <div v-if="session.ok == null" class="splash">
    <img src="./abyss.svg" width="40" height="40" alt="" />深渊中枢<button v-if="bad" @click="safe(init)">
      重新连接
    </button>
  </div>
  <main v-if="session.ok === false" class="auth">
    <section class="login">
      <Sea :login="wideLogin" class="scene" />
      <div class="loginArt"><Waves /> EUROPA &nbsp; / &nbsp; ABYSS CORE</div>
      <div class="loginbox">
        <div class="brand">
          <img src="./abyss.svg" width="40" height="40" alt="" />深渊中枢 <small>ABYSS CORE</small>
        </div>
        <form @submit.prevent="safe(login)">
          <span v-if="!session.fingerprint" class="warn"
            >HTTP 明文连接，请勿在不可信网络中登录</span
          >
          <div class="tag">
            {{ session.demo ? "隔离模拟环境" : "SERVER MANAGEMENT" }}
          </div>
          <h1>{{ session.setup ? "创建管理员密码" : "管理员登录" }}</h1>
          <p>
            {{
              session.setup
                ? "首次初始化仅限云服务器本机，请设置至少 12 位密码。"
                : "使用管理员密码访问服务器控制台。"
            }}
          </p>
          <label
            >管理员密码<input
              type="password"
              required
              v-model="pass"
              :autocomplete="
                session.setup ? 'new-password' : 'current-password'
              "
              placeholder="输入密码"
          /></label>
          <label v-if="session.setup"
            >确认密码<input
              type="password"
              required
              v-model="again"
              autocomplete="new-password"
          /></label>
          <button class="primary wide">
            {{ session.setup ? "初始化面板" : "进入面板" }}<ChevronRight />
          </button>
        </form>
        <small
          >{{ session.address }} ·
          {{ session.fingerprint ? "HTTPS" : "HTTP 明文" }}</small
        >
      </div>
    </section>
  </main>
  <div v-else-if="session.ok" class="shell">
    <div v-if="drawer" class="shade" @click="drawer = false"></div>
    <aside :class="{ open: drawer }">
      <div class="brand">
        <img src="./abyss.svg" width="40" height="40" alt="" />
        <div>深渊中枢<small>ABYSS CORE</small></div>
      </div>
      <nav>
        <template v-for="(title, i) in titles" :key="title"
          ><small v-if="[0, 2, 6].includes(i)">{{
            i === 0 ? "监控" : i === 2 ? "服务器" : "管理"
          }}</small>
          <button
            :aria-current="page === i ? 'page' : undefined"
            :class="{ active: i === page }"
            @click="go(i)"
          >
            <component :is="icons[i]" />{{ title }}
          </button></template
        >
      </nav>
      <div class="railfoot">
        <span><Waves /> ABYSS CORE</span><small>v{{ version }}</small>
      </div>
      <button class="logout" @click="safe(logout)"><LogOut />退出登录</button>
    </aside>
    <div class="body">
      <header>
        <button class="mobile" aria-label="打开导航" @click="drawer = true">
          <Menu /></button
        ><strong class="crumb">{{
          page > 1 ? serverTitle : titles[page]
        }}</strong
        ><span v-if="page > 1" class="smallTitle">{{ titles[page] }}</span
        ><span v-if="dirty" class="dirty">未保存</span>
        <div class="push"></div>
        <Jump :titles="titles" :icons="icons" @jump="go" />
        <span class="warn demo" v-if="session.demo">模拟环境</span
        ><span class="warn" v-if="!session.fingerprint">HTTP 明文</span
        ><span class="signal" :class="{ on: connected }"
          ><i />{{ connected ? "实时连接" : "连接中断" }}</span
        ><button class="theme-toggle" @click="cycleTheme" :title="'主题：' + theme">
          <component :is="theme === 'dark' ? 'span' : theme === 'light' ? 'span' : 'span'">{{ theme === 'dark' ? '🌙' : theme === 'light' ? '☀️' : '🖥️' }}</component>
        </button
        ><button class="account" @click="go(8, 3)" title="访问与密码">
          <ShieldCheck /> <span class="desktop">管理员</span>
        </button>
      </header>
      <main class="content" :key="page" :data-page="page">
        <div v-if="!connected" class="notice warn">
          <WifiOff />连接中断，正在重连。运行数据可能已过期。
        </div>
        <div class="notice busy" v-if="live.busy || live.retry">
          <RefreshCw />{{ live.busy || live.retry + " 秒后尝试恢复" }}
        </div>
        <div v-if="!c.Root && page !== 8 && page !== 0" class="notice">
          <span>尚未指定游戏目录</span
          ><button @click="go(8)">配置服务端 <ArrowUpRight /></button>
        </div>
        <template v-if="page === 0">
          <section class="hero">
            <Sea class="scene" />
            <div class="heroText">
              <div class="tag"><Radio /> EUROPA <span>/</span> SERVER 01</div>
              <h1 :title="serverTitle">{{ serverTitle }}</h1>
              <div class="row statusrow">
                <span
                  class="signal"
                  :class="{
                    on: running && connected && live.state === '运行中',
                    bad: live.state === '异常退出',
                  }"
                  ><i />{{ connected ? live.state : "状态未知" }}</span
                >
                <small v-if="mode">{{ mode }}</small><small
                  v-if="overview.port && running"
                  >端口 {{ overview.port }}</small
                ><small v-if="running">PID {{ live.pid }}</small>
              </div>
              <div class="row controls">
                <button v-if="!c.Root" class="primary" @click="go(8)">
                  <FolderOpen />配置服务端
                </button>
                <button
                  v-else-if="!running && !live.retry"
                  class="primary"
                  :disabled="!connected || !!live.busy || !!pending"
                  @click="safe(() => act('start'))"
                >
                  <Play />{{ pending ? "正在启动" : "开服" }}
                </button>
                <button
                  v-if="running && live.state !== '停止中'"
                  :disabled="!connected || !!pending"
                  @click="
                    safe(() =>
                      act(
                        'restart',
                        {},
                        '重启会断开当前玩家连接。确认重启服务器？',
                      ),
                    )
                  "
                >
                  <RotateCw />重启
                </button>
                <button
                  v-if="(running || live.retry) && live.state !== '停止中'"
                  class="stop"
                  :disabled="!connected || !!pending"
                  @click="
                    safe(() =>
                      act(
                        'stop',
                        {},
                        live.retry
                          ? '取消自动恢复？'
                          : '停服将断开当前玩家连接，并取消自动重试。',
                      ),
                    )
                  "
                >
                  <Square />{{ live.retry ? "取消恢复" : "停服" }}
                </button>
                <button
                  v-if="live.state === '停止中'"
                  class="stop"
                  :disabled="!connected || !!pending"
                  @click="
                    safe(() => act('kill', {}, '强制结束可能损坏存档，确认？'))
                  "
                >
                  强制停止
                </button>
                <button v-if="c.Root && !running && !live.retry" @click="go(2)">
                  <Settings2 />调整设置
                </button>
              </div>
            </div>
            <div class="depth" aria-hidden="true"><i></i><i></i><i></i></div>
          </section>
          <div class="metrics">
            <section v-for="m in metrics" :key="m.label">
              <div class="row">
                <span class="meterIcon"><component :is="m.icon" /></span
                >{{ m.label }}
              </div>
              <div class="readout">
                <strong>{{ connected ? m.v : "—" }}</strong><small
                  v-if="connected && m.v !== '—'"
                  >{{ m.unit }}</small
                >
              </div>
              <Spark
                class="chart"
                v-if="m.key"
                :field="m.key"
                :active="running && connected"
                :points="points"
              />
            </section>
          </div>
        </template>
        <div v-if="[0, 1].includes(page)" :class="{ bridge: !page }">
          <section class="console">
            <div class="bar">
              <h3>
                <Terminal />实时控制台
                <i v-if="connected && running" class="liveDot" />
              </h3>
              <button class="quiet" v-if="!page" @click="go(1)">
                展开 <ArrowUpRight /></button
              ><template v-else
                ><input v-model="filter" placeholder="筛选输出" /><button
                  @click="pause"
                >
                  {{ paused ? "继续" : "暂停" }}
                </button></template
              >
            </div>
            <div
              class="output"
              ref="box"
              @scroll="trackScroll"
              :class="{ tall: page }"
            >
              <div v-for="l in visible" :key="l.ID" :class="l.Kind">
                <time>{{ time(l.T).split(" ").pop() }}</time><em>{{
                  l.Src === "输入" ? "已写入" : l.Src
                }}</em
                ><TerminalText :entry="l" />
              </div>
              <p v-if="!visible.length">等待服务器输出…</p>
            </div>
            <button
              v-if="!follow && !paused"
              class="resume"
              @click="
                follow = true;
                scroll();
              "
            >
              返回最新输出 <ArrowDown />
            </button>
            <p v-if="running && live.inputFailed">
              游戏输入通道不可用。请检查启动日志和面板设置中的兼容输入模式。
            </p>
            <CommandInput
              v-model="cmd"
              :players="Object.keys(live.players || {})"
              :disabled="!!(!connected || !running || live.inputFailed)"
              @send="safe(() => send())"
              @recall="recall"
            />
          </section>
          <section class="shortcuts" v-if="!page">
            <h3><Layers3 />快捷管理</h3>
            <button v-for="link in chips" @click="go(link.page)">
              <component :is="link.icon" /><span>{{ link.label }}</span
              ><small>{{ link.hint }}</small
              ><ChevronRight />
            </button>
          </section>
        </div>
        <template v-if="page > 1"
          ><div class="row heading">
            <h2><component :is="icons[page]" />{{ titles[page] }}</h2>
            <div class="push"></div>
            <button @click="safe(reloadPage)" :disabled="loading">
              <RefreshCw />刷新
            </button>
          </div>
          <div class="loading" v-if="loading"></div
        ></template>
        <div class="notice warn" v-if="failure">
          <CircleAlert />{{ failure
          }}<button v-if="page !== 8" @click="go(8)">检查路径</button>
        </div>
        <ServerEditor
          v-if="page === 2"
          :original="form.fields || {}"
          :draft="draft"
          :running="running"
          @save="safe(saveXml)"
          @stop="
            safe(() => act('stop', {}, '确认停止服务？本页的修改会保留。'))
          "
        />
        <template v-if="page === 3"
          ><section class="pad">
            <h3>在线观测</h3>
            <p>
              点击昵称选中玩家。名单来自进出日志，可能不完整。纯数字昵称请查询玩家列表，使用当前编号。
            </p>
            <div class="line" v-for="(t, n) in live.players" :key="n">
              <button
                :disabled="/^\d+$/.test(String(n))"
                :class="{ primary: player === String(n) }"
                @click="player = String(n)"
              >
                {{ n }}
              </button>
              <small>{{ time(Number(t)) }} 加入</small>
            </div>
            <button
              :disabled="!running"
              @click="
                safe(async () => {
                  await send('clientlist');
                  go(1);
                })
              "
            >
              查询玩家列表
            </button>
          </section>
          <section class="pad">
            <p class="empty" v-if="!running">开服后可执行玩家操作。</p>
            <h3>玩家操作</h3>
            <div class="grid">
              <label
                >玩家昵称或编号<input
                  placeholder="例如 Casual. 或 1"
                  v-model="player" /></label
              ><label
                >权限<select v-model="perm">
                  <option v-for="p in permissions">
                    {{ p }}
                  </option>
                </select></label
              >
            </div>
            <div class="row">
              <button
                v-for="(name, op) in {
                  kickid: '踢出',
                  banid: '封禁',
                  giveperm: '授予权限',
                  revokeperm: '撤销权限',
                }"
                :disabled="!running || live.inputFailed || !player.trim()"
                @click="safe(() => playerAction(op))"
              >
                {{ name }}</button><button
                @click="
                  go(1);
                  cmd = 'unban ';
                "
              >
                前往控制台解封
              </button>
            </div>
            <p>
              写入后请核对游戏回执。踢出或封禁时，请在控制台按提示继续输入。
            </p>
            <div v-if="afterAction !== undefined" class="output">
              <p>操作后的近期输出</p>
              <div
                v-for="l in logs.filter((l) => l.ID > afterAction!).slice(-8)"
                :key="l.ID"
              >
                <time>{{ time(l.T).split(" ").pop() }}</time><em>{{
                  l.Src === "输入" ? "已写入" : l.Src
                }}</em
                ><TerminalText :entry="l" />
              </div>
            </div></section
        ></template>
        <template v-if="page === 4"
          ><div class="tabs">
            <button
              v-for="(label, i) in ['本地模组', '创意工坊', '上传与导出']"
              @click="modsSection = i"
              :class="{ active: modsSection === i }"
            >
              {{ label }}
            </button>
          </div>
          <section class="pad" v-show="modsSection === 1">
            <h3>创意工坊</h3>
            <div
              class="row"
              @dragover.prevent
              @drop.prevent="
                safe(() => importList($event.dataTransfer?.files[0]))
              "
            >
              <label class="btn"
                >导入或拖入 ModList.xml / mods.cmd<input
                  type="file"
                  hidden
                  accept=".xml,.cmd"
                  @change="
                    safe(() =>
                      importList(
                        ($event.target as HTMLInputElement).files?.[0],
                      ),
                    )
                  "
              /></label>
              <button
                :disabled="running || !!live.busy"
                @click="safe(async () => batch('sync', await api('cache')))"
              >
                同步全部工坊缓存
              </button>
              <button
                :disabled="running || !!live.busy || !selectedIDs.length"
                @click="safe(() => batch('workshop', selectedIDs))"
              >
                更新已勾选工坊项 · {{ selectedIDs.length }}
              </button>
            </div>
            <div v-if="imported.length" class="row">
              <strong
                >导入 {{ imported.length }} 项 · 缺少
                {{ missing.length }} 项</strong
              >
              <button
                v-if="missing.length"
                @click="safe(() => batch('workshop', missing))"
              >
                下载缺失模组
              </button>
              <button @click="safe(() => batch('workshop', imported))">
                更新整份清单
              </button>
              <button @click="safe(applyList)">载入清单顺序</button>
              <button @click="imported = []">移除清单</button>
            </div>
            <details v-if="imported.length">
              <summary>预览顺序</summary>
              <div v-for="(v, i) in imported">
                {{ i + 1 }} · {{ v }} ·
                {{ items[findLocal(v) || ""]?.Name || "待安装" }}
              </div>
            </details>
            <div
              v-if="workshopLogs.length"
              class="records"
              style="max-height: 170px"
            >
              <div v-for="l in workshopLogs">
                {{ time(l.T) }} · <TerminalText :entry="l" />
              </div>
            </div>
            <div class="row">
              <input v-model="id" placeholder="工坊 ID 或链接" /><button
                @click="safe(() => steam())"
              >
                安装 / 更新</button
              ><button @click="safe(() => steam(true))">预览合集</button>
              <button
                @click="
                  safe(() =>
                    act(
                      'rollback',
                      { Order: [id] },
                      '按纯数字 ID 回滚面板安装的模组？',
                    ),
                  )
                "
              >
                回滚
              </button>
            </div>
            <p>
              安装到 LocalMods/工坊ID，兼容旧版 Workshop-ID
              目录。缓存同步无需重复下载。更新完成后刷新并核对顺序。
            </p>
          </section>
          <section class="pad" v-show="modsSection === 2">
            <h3>上传与导出</h3>
            <p>上传前请核对模组来源。整合包导出使用已经保存的启用顺序。</p>
            <div class="row">
              <input
                v-model="modFolder"
                placeholder="新文件夹名（英文、数字）"
              /><input
                type="file"
                accept=".zip"
                @change="zip = ($event.target as HTMLInputElement).files?.[0]"
              /><button @click="safe(upload)">上传 ZIP / 整合包</button
              ><button @click="safe(pack)">导出整合包</button>
            </div>
          </section>
          <section class="pad" v-show="modsSection === 0">
            <div class="bar">
              <h3>加载顺序 · {{ enabled.length }} 已启用</h3>
              <button
                class="primary"
                :disabled="running || !mods.hash"
                @click="safe(saveMods)"
              >
                保存顺序
              </button>
            </div>
            <div v-if="running" class="notice">
              <span>保存加载顺序需要先停服。</span
              ><button
                :disabled="!connected || !!pending"
                @click="
                  safe(() => act('stop', {}, '停服并保留本页的模组选择？'))
                "
              >
                停服
              </button>
            </div>
            <div class="row">
              <select v-model="filterMods">
                <option value="all">全部模组</option>
                <option value="enabled">已启用</option>
                <option value="off">未启用</option></select
              ><input placeholder="查找模组" v-model="modSearch" /><button
                @click="
                  exportFile(
                    enabled.map((k) => ({
                      Name: items[k].Name,
                      ID: items[k].ID,
                      Version: items[k].Version,
                    })),
                  )
                "
              >
                导出预设</button
              ><label class="btn"
                >导入预设<input
                  hidden
                  type="file"
                  accept=".json"
                  @change="safe(() => preset($event))"
              /></label>
              <button @click="safe(checkMods)">查看工坊更新时间</button>
            </div>
            <p v-if="details.length">
              与本地清单文件时间对比，仅作提示。其他位置的副本需切换为 LocalMods
              中的新包。
            </p>
            <div class="line" v-for="d in details">
              <span class="push"
                >{{ d.Title || d.Publishedfileid }} ·
                {{ d.Time_updated ? time(d.Time_updated) : "不可访问" }}</span
              ><span class="warn" v-if="d.newer">可能有新版本</span
              ><button
                v-if="d.Time_updated"
                @click="
                  id = d.Publishedfileid;
                  safe(() => steam());
                "
              >
                安装 / 更新
              </button>
            </div>
            <button
              v-if="details.some((d) => d.newer)"
              @click="
                safe(() =>
                  batch(
                    'workshop',
                    details
                      .filter((d) => d.newer)
                      .map((d) => d.Publishedfileid),
                  ),
                )
              "
            >
              更新所有可能过期的模组
            </button>
            <div
              v-for="p in modsList"
              class="line modrow"
              :key="p"
              :draggable="enabled.includes(p)"
              @dragstart="drag = p"
              @dragover.prevent
              @drop.prevent="dropAt(p)"
            >
              <GripVertical class="handle" v-if="enabled.includes(p)" /><input
                type="checkbox"
                :aria-label="items[p].Name"
                :checked="enabled.includes(p)"
                @change="toggleMod(p)"
              /><b>{{ enabled.includes(p) ? enabled.indexOf(p) + 1 : "—" }}</b>
              <div class="push">
                {{ items[p].Name }}
                <small
                  >{{ p.split("/").slice(-2, -1)[0] }} ·
                  {{ items[p].Version }} · {{ items[p].Side }}
                  {{ items[p].ID }}</small
                >
                <div class="warn">{{ items[p].Warnings?.join(" / ") }}</div>
              </div>
              <template v-if="enabled.includes(p)"
                ><button
                  title="上移"
                  :disabled="p === enabled[0]"
                  @click="move(p, -1)"
                >
                  <ArrowUp /></button
                ><button
                  title="下移"
                  :disabled="p === enabled.at(-1)"
                  @click="move(p, 1)"
                >
                  <ArrowDown /></button
              ></template>
            </div>
            <p v-if="!modsList.length">
              未发现匹配的模组，请核对 config_player.xml 与模组目录。
            </p>
          </section></template
        >
        <section v-if="page === 5" class="pad">
          <div class="bar">
            <h3>战役文件</h3>
            <button
              class="primary"
              :disabled="running"
              @click="
                safe(async () => {
                  await act('backup');
                  await refresh();
                })
              "
            >
              立即备份
            </button>
          </div>
          <p>
            仅备份指定目录的 .save 文件。恢复会先备份现有存档，再覆盖同名文件。
          </p>
          <div class="line" v-for="f in saves.files">
            <span class="push"
              >{{ f.name }} · {{ Math.ceil(f.size / 1024) }} KB</span
            >{{ time(f.time)
            }}<a :href="'/api/download?name=' + encodeURIComponent(f.name)"
              ><Download
            /></a>
          </div>
          <p v-if="!saves.files?.length" class="empty">
            当前目录没有可用的战役存档
          </p>
          <h3>备份记录</h3>
          <p v-if="!saves.backups?.length" class="empty">
            暂无备份，停服后可创建存档快照。
          </p>
          <div class="line" v-for="n in saves.backups">
            <span class="push">{{ n }}</span><a
              :href="'/api/download?name=' + encodeURIComponent(n)"
              ><Download /></a
            ><button
              :disabled="running"
              @click="
                safe(async () => {
                  await act('restore', { Name: n }, '恢复 ' + n + '？');
                  await refresh();
                })
              "
            >
              恢复
            </button>
          </div>
        </section>
        <template v-if="page === 6"
          ><div class="tabs">
            <button :class="{ active: !logsSection }" @click="logsSection = 0">
              统计与报告</button
            ><button :class="{ active: logsSection }" @click="logsSection = 1">
              历史日志
            </button>
          </div>
          <section v-show="!logsSection" class="pad">
            <div class="bar">
              <h3>过去 24 小时</h3>
              <button
                @click="
                  safe(() =>
                    act(
                      'ai',
                      {},
                      '将近期过滤后的游戏日志发送至 OpenCode Go，可能含玩家标识。继续？',
                    ),
                  )
                "
              >
                AI 分析
              </button>
            </div>
            <div class="row">
              <span class="chip" v-for="(n, k) in report.counts"
                >{{ k }} · {{ n }}</span
              >
            </div>
            <p>
              最近一万条记录中的局次与玩家加入次数。死亡包含生物，来源重复可能影响统计。
            </p>
            <div class="row">
              <span v-for="(v, k) in report.players">{{ k }} × {{ v }}</span>
            </div>
            <details v-for="r in report.rounds?.slice(0, 30)">
              <summary>
                {{ time(r.start) }} ·
                {{ r.end ? duration(r.end - r.start) : "未结束或记录不全" }} ·
                加入 {{ r.joins }} · 死亡 {{ r.death }} · 错误 {{ r.errors }} ·
                观测峰值 {{ r.peak || "—" }}
              </summary>
              <pre>{{ r.notes.join("\n") || "无可用事件" }}</pre>
            </details>
            <details>
              <summary>死因与错误汇总</summary>
              <p v-for="(n, k) in report.causes">{{ k }} × {{ n }}</p>
              <p v-for="(n, k) in report.faults">{{ k }} × {{ n }}</p>
            </details>
            <details v-for="s in report.ai">
              <summary>{{ s.split("\n")[0] }}</summary>
              <pre>{{ s }}</pre>
            </details>
          </section>
          <section v-show="logsSection" class="pad">
            <form class="row" @submit.prevent="safe(refresh)">
              <input v-model="query" placeholder="搜索记录" /><select
                v-model="kind"
              >
                <option value="">全部事件</option>
                <option
                  v-for="k in [
                    '错误',
                    '警告',
                    '死亡',
                    '加入',
                    '离开',
                    '开局',
                    '局末',
                    '信息',
                  ]"
                >
                  {{ k }}
                </option></select
              ><button>查询</button>
            </form>
            <p v-if="!results.length">未找到匹配记录</p>
            <div class="records">
              <div v-for="l in results" class="line" :class="l.Kind">
                <small>{{ time(l.T) }} · {{ l.Src }} / {{ l.Kind }}</small
                ><TerminalText :entry="l" />
              </div>
            </div></section
        ></template>
        <section class="pad" v-if="page === 7">
          <h3>每日计划</h3>
          <p>
            按云服本地时间执行，留空关闭。停机期间不补执行。运行结果见日志中心。
          </p>
          <div class="grid">
            <label
              v-for="k in ['BackupAt', 'RestartAt', 'AnnounceAt', 'DailyAt']"
              >{{ labels[k] }}<input type="time" v-model="c[k]"
            /></label>
          </div>
          <label>公告内容<input v-model="c.Announcement" /></label
          ><button class="primary" @click="safe(saveConfig)">保存计划</button>
        </section>
        <template v-if="page === 8"
          ><div class="tabs settingtabs">
            <button
              v-for="(t, i) in ['路径', '运行策略', 'AI 分析', '访问与密码']"
              :class="{ active: i === section }"
              @click="section = i"
            >
              {{ t }}<i v-if="changed(i)"></i>
            </button>
          </div>
          <section v-show="section === 0" class="pad">
            <h3>服务端路径</h3>
            <p v-if="!c.Root">
              首次使用 ·
              先保存服务端根目录，再回总览开服。公网选项位于“访问与密码”。
            </p>
            <p>
              填写云服务器上的绝对路径。原版只需根目录，自定义启动程序仅用于特殊运行环境。填写服务端根目录或
              SteamCMD
              位置后，可自动补全空白项。切换安装位置时，请清空不再使用的旧路径。
            </p>
            <p v-if="session.demo" class="warn">
              模拟模式只保存路径草稿。请直接运行 AbyssCore.exe 配置真实服务端。
            </p>
            <p v-else-if="running || conf.pending" class="warn">
              路径修改将在停服后、下次开服前应用。当前目录 {{ c.Root }}
            </p>
            <div class="grid">
              <label v-for="k in paths"
                >{{ labels[k]
                }}<input
                  v-model="pathForm[k]"
                  :placeholder="k === 'Root' ? 'D:\\Barotrauma' : '选填'"
              /></label>
            </div>
            <div class="row">
              <button @click="safe(detectPaths)">自动识别路径</button
              ><button class="primary" @click="safe(savePaths)">保存路径</button
              ><button
                :disabled="running || session.demo"
                @click="
                  safe(() =>
                    act(
                      'update',
                      {},
                      '确认用 SteamCMD 更新并校验游戏文件？请先独立备份自定义游戏文件。',
                    ),
                  )
                "
              >
                更新服务端
              </button>
            </div>
          </section>
          <section v-show="section === 1" class="pad">
            <h3>运行策略</h3>
            <label
              v-for="k in ['AutoPanel', 'AutoGame', 'Recovery', 'PlainPipe']"
              class="check"
              ><input
                type="checkbox"
                v-model="c[k]"
                :disabled="session.demo && k === 'AutoPanel'"
              />{{ labels[k] }}</label
            ><label
              >日志保留天数<input
                type="number"
                v-model.number="c.Days" /></label
            ><button @click="safe(saveConfig)">保存策略</button
            ><label class="check"
              ><input
                type="checkbox"
                v-model="anim"
              />界面动效（仅此浏览器，立即生效）</label
            >
          </section>
          <section v-show="section === 2" class="pad">
            <h3>OpenCode Go</h3>
            <p>
              打开自动分析后，日志片段会发送至第三方，可能包含玩家标识。请勿在游戏聊天中发送秘密信息。
            </p>
            <div class="grid">
              <label
                >模型 ID<input
                  list="modelList"
                  v-model.trim="c.Model"
                  placeholder="可填 opencode-go/模型名" /><datalist
                  id="modelList"
                >
                  <option v-for="m in models" :value="m" /></datalist></label
              ><label
                >API Key<input
                  type="password"
                  v-model="newKey"
                  :placeholder="
                    conf.key ? '已配置，留空保留' : '尚未配置'
                  " /></label
              ><label
                >每日调用上限<input type="number" v-model.number="c.Limit"
              /></label>
            </div>
            <label v-for="k in ['RoundAI', 'CrashAI', 'DailyAI']" class="check"
              ><input type="checkbox" v-model="c[k]" />{{ labels[k] }}</label
            ><label class="check"
              ><input type="checkbox" v-model="clearKey" />删除已保存密钥</label
            >
            <div class="row">
              <button
                @click="
                  safe(async () => {
                    models = await api('models');
                    notify('已更新模型选项，请在模型 ID 输入框选择');
                  })
                "
              >
                获取模型列表</button
              ><button @click="safe(saveConfig)">保存 AI 设置</button
              ><button
                @click="
                  safe(() => act('test', {}, '使用已保存配置调用一次模型？'))
                "
              >
                测试已保存连接</button
              ><span class="chip" v-if="aiStatus">{{ aiStatus }}</span>
            </div>
          </section>
          <section v-show="section === 3" class="pad">
            <h3>访问与密码</h3>
            <p>
              {{ session.address }}<br />SHA-256
              {{ session.fingerprint || "未启用加密" }}
            </p>
            <label class="check"
              ><input
                type="checkbox"
                v-model="conf.public"
                :disabled="session.demo"
              />开放公网监听</label
            ><label class="check"
              ><input type="checkbox" v-model="conf.plain" />使用 HTTP
              明文（密码和会话可能被截获）</label
            >
            <div class="grid">
              <label v-if="conf.public"
                >访问用 IPv4<input v-model="conf.ip" /></label
              ><label>面板端口<input type="number" v-model="conf.port" /></label
              ><label>原密码<input type="password" v-model="old" /></label
              ><label
                >新密码（选填）<input type="password" v-model="newPass"
              /></label>
            </div>
            <button @click="safe(change)">保存并注销 · 监听变更需重启</button>
          </section></template
        >
      </main>
    </div>
  </div>
</template>
