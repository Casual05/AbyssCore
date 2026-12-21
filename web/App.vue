<script setup lang="ts">
import { version } from "../package.json";
import { ref, computed, onMounted, nextTick, watch } from "vue";
import {
  Monitor,
  Sun,
  Moon,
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
import Campaigns from "./Campaigns.vue";
import EPInstaller from "./EPInstaller.vue";
import ServerEditor from "./ServerEditor.vue";
import LogReport from "./LogReport.vue";
import LogHistory from "./LogHistory.vue";
import LogKindFilter from "./LogKindFilter.vue";
import CommandInput from "./CommandInput.vue";
import { permissions, playerArg } from "./commands";
import TerminalText from "./TerminalText.vue";
import metadata from "./serverFields.json";
import Jump from "./Jump.vue";
import Confirm from "./Confirm.vue";
import PerformanceChart from "./PerformanceChart.vue";
import Spark from "./Spark.vue";
import Sea from "./Sea.vue";
import {
  api,
  request,
  labels,
  time,
  duration,
  exportFile,
  type LogPage,
  type Report,
} from "./api";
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
const isLinux = computed(() => session.value.platform === "Linux");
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
  consoleKind = ref(""),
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
  saves = ref<any>({}),
  saveOptionsDirty = ref(false),
  logPage = ref<LogPage>({ items: [], dates: [], more: false }),
  logFilter = ref({ Period: "", Name: "", Value: "" }),
  report = ref<Report>(),
  loading = ref(false),
  player = ref(""),
  perm = ref("");
const playerPermissions = permissions.filter(
  (p) => !["Kick", "Ban"].includes(p),
);
const permissionData = ref<any>({}),
  permissionError = ref(""),
  permissionSearch = ref("");
const savedPlayers = computed(() =>
  (permissionData.value.list || []).filter((r: any) =>
    [r.Name, r.Account, r.Permissions, r.Preset, ...(r.Commands || [])]
      .join(" ")
      .toLowerCase()
      .includes(permissionSearch.value.trim().toLowerCase()),
  ),
);
async function loadPermissions() {
  permissionError.value = "";
  try {
    permissionData.value = await api("permissions");
  } catch (e: any) {
    permissionError.value = e.message;
    permissionData.value = {};
  }
}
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
  ["AutoPanel", "AutoGame", "Recovery", "PlainPipe", "Days", "LogMB"],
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
    return paths.value.some((k) => pathForm.value[k] !== conf.value.paths?.[k]);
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
  if (page.value === 5) return saveOptionsDirty.value;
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
        items.value[k].Present &&
        items.value[k].Local,
    ) ||
    Object.keys(items.value).find(
      (k) => items.value[k].ID === id && items.value[k].Present,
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
async function batch(op: string, ids: string[], verifyUnknown = false) {
  if (!ids.length) throw Error("没有可操作的工坊项目");
  await act(
    op,
    { Order: ids, VerifyUnknown: verifyUnknown },
    (verifyUnknown
      ? "核验旧包，可能下载工坊副本并替换有差异的文件。确认处理"
      : op === "sync"
        ? "从缓存同步"
        : "检查版本，按需下载并同步") +
      " " +
      ids.length +
      " 项到 LocalMods？同 ID 的本地目录会先备份再替换，包括自定义名称的目录。额外目录的副本不会改动。\n" +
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
        (filterMods.value === "updates"
          ? modState(items.value[k]).includes("有更新")
          : (filterMods.value === "enabled") === enabled.value.includes(k))) &&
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
function finishedMods(l: any) {
  return l.Src === "工坊" && /^模组(更新|同步|回滚)完成/.test(l.Msg);
}
async function refreshModInfo() {
  // Updating a package does not discard a pending load-order edit.
  const current = mods.value;
  try {
    const view = await api("mods");
    if (
      page.value !== 4 ||
      current !== mods.value ||
      current.hash !== view.hash
    )
      return;
    if (enabled.value.some((k) => !view.items[k])) return;
    current.items = view.items;
    current.workshop = view.workshop;
  } catch (e: any) {
    notify(e.message, true);
  }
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
    if (
      page.value === 4 &&
      !loading.value &&
      !d.busy &&
      d.workshop?.Revision > (mods.value.workshop?.status?.Revision || 0)
    ) {
      void reloadWorkshop();
    }
    if (
      page.value === 4 &&
      !loading.value &&
      logs.value.length &&
      d.logs.some((l: any) => finishedMods(l) && l.ID > logs.value.at(-1).ID)
    ) {
      if (!dirty.value) void refresh();
      else void refreshModInfo();
    }
    points.value = [...points.value, { cpu: d.cpu, mem: d.mem }].slice(-36);
    if (
      pending.value &&
      (pending.value === "start" ? !!d.pid : !d.pid || d.state === "停止中")
    )
      pending.value = "";

    if (d.logs.length) {
      if (page.value !== 8 || section.value !== 0) {
        const epResult = d.logs.find(
          (x: any) =>
            x.Src === "EP" && logs.value.length && x.ID > logs.value.at(-1).ID,
        );
        if (epResult) notify(epResult.Msg, d.ep?.Failed);
      }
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
            (l: any) => l.Src === "AI" || l.Src === "任务" || finishedMods(l),
          )
          .at(-1);
        if (notice)
          notify(
            notice.Msg,
            /失败|错误|未执行/.test(notice.Msg) &&
              !notice.Msg.includes("，0个模组"),
          );
        if (page.value === 6 && !logsSection.value) safe(refresh);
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
  if (n === page.value) {
    if (n === 6 && logsSection.value !== tab) {
      logsSection.value = tab;
      safe(refresh);
    }
    window.scrollTo(0, 0);
    return;
  }
  if (
    dirty.value &&
    !(await ask("离开会丢弃本页尚未保存的修改。", "丢弃并离开"))
  )
    return;
  if (n === 6) logsSection.value = tab;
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
async function refresh(appendLogs = false) {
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
    if (p === 3) await loadPermissions();
    if (p === 4) {
      mods.value = {};
      const view = await api("mods");
      if (ticket !== loadID) return;
      mods.value = view;
      savedOrder.value = JSON.stringify(mods.value.order);
      leaveDeleteMode();
    }
    if (p === 5) {
      saves.value = {};
      saveOptionsDirty.value = false;
      const current = await api("saves");
      if (ticket === loadID) saves.value = current;
    }
    if (p === 6) {
      if (logsSection.value) {
        const current = logPage.value;
        const data = await api("logs.page", {
          ...logFilter.value,
          Before: appendLogs ? current.items.at(-1)?.ID : 0,
        });
        if (ticket !== loadID) return;
        if (appendLogs) {
          current.items.push(...data.items);
          current.more = data.more;
        } else {
          logPage.value = data;
        }
      } else {
        const stats = await api("report");
        if (ticket === loadID) report.value = stats;
      }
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
    "perf.enable": "启用本机 TPS 监测",
    "ep.install": "安装 EP",
    "ep.rollback": "恢复备份",
    "ep.check": "检查 EP 版本",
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
    if (op.startsWith("ep.")) {
      message.value = "";
      return;
    }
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
  filter.value = "";
  consoleKind.value = "";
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
const visible = computed(() => {
  // DedicatedServer wraps lists in a pair of asterisk-only lines.
  const raw = paused.value ? frozen.value : logs.value;
  const entries = raw.flatMap((l, i) => {
    if (l.Src !== "终端" || !/^(?:\*{15}|\*{17})$/.test(l.Msg)) return [l];
    const prev = raw[i - 1];
    if (prev?.Src === "终端" && prev.Msg === l.Msg)
      return [{ ...l, Msg: "查询结果为空", ANSI: "" }];
    return [];
  });
  if (page.value === 0) return entries.slice(-7);
  const text = filter.value.toLowerCase();
  return entries.filter(
    (l) =>
      (!consoleKind.value || l.Kind === consoleKind.value) &&
      (!text || l.Msg.toLowerCase().includes(text)),
  );
});
watch([consoleKind, filter], () => {
  follow.value = true;
  scroll();
});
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
    Object.fromEntries(paths.value.map((k) => [k, updated.config[k]])),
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
  if (i === 1) {
    if (
      !Number.isInteger(payload.LogMB) ||
      payload.LogMB < 1 ||
      payload.LogMB > 1024
    )
      throw Error("日志容量应为 1–1024 MB 的整数");
    if (
      payload.LogMB < savedConfig.value.LogMB &&
      !(await ask(
        "缩小容量将滚动删除超出上限的旧日志，请先下载需要保留的记录。",
        "缩小容量",
      ))
    )
      return;
  }
  await api("config.save", {
    Config: payload,
    Value: i === 2 ? newKey.value : "",
    Name: i === 2 && clearKey.value ? "clear" : "",
  });
  savedConfig.value = payload;
  if (i === 2) {
    if (newKey.value || clearKey.value) {
      conf.value.key = !!newKey.value;
      conf.value.keyInvalid = false;
    }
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
const workshopIDs = computed(() => [
  ...new Set<string>(
    Object.values<any>(items.value)
      .filter((m) => m.Present && /^[1-9]\d{0,19}$/.test(m.ID))
      .map((m) => m.ID),
  ),
]);
const workshop = computed(() => mods.value.workshop || {});
const details = computed<Record<string, number>>(
  () => workshop.value.details || {},
);
const checkStatus = computed(() => {
  const server = live.value.workshop;
  const local = workshop.value.status;
  if (
    local?.Checking &&
    !server?.Checking &&
    local?.Revision === server?.Revision
  )
    return local;
  return server?.Revision >= (local?.Revision || 0) ? server : local || {};
});
const startingCheck = ref(false);
const checking = computed(
  () => startingCheck.value || checkStatus.value.Checking,
);
const checkError = computed(() => workshop.value.error);
let gettingWorkshop = false;
async function reloadWorkshop() {
  if (gettingWorkshop) return;
  const current = mods.value;
  gettingWorkshop = true;
  try {
    const view = await api("workshop.status");
    if (
      current === mods.value &&
      view.status.Revision >= (workshop.value.status?.Revision || 0)
    )
      current.workshop = view;
  } catch (e: any) {
    if (page.value === 4) notify(e.message, true);
  } finally {
    gettingWorkshop = false;
  }
}
async function checkMods() {
  if (checking.value) return;
  const current = mods.value;
  startingCheck.value = true;
  try {
    const data = await api("check");
    if (current === mods.value) current.workshop = data;
  } finally {
    startingCheck.value = false;
  }
}
function modState(m: any) {
  if (!m.Present || !m.ID) return "";
  const ts = details.value[m.ID];
  if (!ts)
    return checking.value
      ? "检查中"
      : checkError.value
        ? "暂未查到版本"
        : "尚未检查";
  if (ts < 0) return "工坊不可用";
  if (m.Installed) return ts > m.Installed ? "有更新" : "已是最新";
  return m.Modified && ts > m.Modified ? "可能有更新" : "版本未知";
}
const uncertain = computed(() =>
  Object.values<any>(items.value)
    .filter((m) => m.Local && modState(m) === "版本未知")
    .map((m) => m.ID),
);
const outdated = computed(() => [
  ...new Set<string>(
    Object.values<any>(items.value)
      .filter((m) => m.Local && modState(m).includes("有更新"))
      .map((m) => m.ID),
  ),
]);
const savedEnabled = computed<string[]>(() =>
  JSON.parse(savedOrder.value || "[]"),
);
const deletingMods = ref(false);
const selectedForDelete = ref<string[]>([]);
const removingMods = ref(false);
const deletable = computed(() =>
  modsList.value.filter(
    (p) =>
      items.value[p]?.Present &&
      !enabled.value.includes(p) &&
      !savedEnabled.value.includes(p),
  ),
);
const toDelete = computed(() =>
  deletable.value.filter((p) => selectedForDelete.value.includes(p)),
);
function leaveDeleteMode() {
  deletingMods.value = false;
  selectedForDelete.value = [];
}
watch(modsSection, leaveDeleteMode);
watch([filterMods, modSearch], () => {
  selectedForDelete.value = [];
});
async function deleteMods(list: string[]) {
  if (
    removingMods.value ||
    !list.length ||
    list.some((p) => !deletable.value.includes(p))
  )
    return;
  const fields = Object.fromEntries(
    list.map((p) => [p, items.value[p].Fingerprint]),
  );
  const hash = mods.value.hash;
  const names = list.map(
    (p) => items.value[p].Name + " · " + p.slice(0, p.lastIndexOf("/")),
  );
  const extra = list.some((p) => !items.value[p].Local)
    ? "其中包含额外模组目录的副本，可能影响其他实例。\n"
    : "";
  if (
    !(await ask(
      "删除选中的 " +
        list.length +
        " 个未启用模组？\n" +
        extra +
        "整个模组文件夹将移至对应的 .abyss-trash，可手动恢复。\n\n" +
        names.join("\n"),
      "确认删除",
    ))
  )
    return;
  removingMods.value = true;
  try {
    await api("mods.delete", { Fields: fields, Hash: hash });
    for (const p of list) delete items.value[p];
    leaveDeleteMode();
    notify(list.length + " 个模组已移至 .abyss-trash");
  } finally {
    removingMods.value = false;
  }
}
async function steam(collection = false) {
  let s = id.value.match(/(?:id=|^)(\d+)/)?.[1];
  if (!s) throw Error("请填写 ID 或工坊链接");
  let order = collection ? await api("collection", { Value: s }) : [s];
  await act(
    "workshop",
    { Order: order, VerifyUnknown: !collection },
    "确认检查更新并按需替换 LocalMods 中同 ID 的目录（含自定义名称）？会先备份。\n" +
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
    perm.value = "";
    afterAction.value = undefined;
  },
);
async function playerAction(op: string) {
  const name = player.value.trim(),
    target = playerArg(name);
  if (!target) throw Error("请输入昵称或玩家编号，特殊字符昵称请改用编号");
  const numeric = /^\d+$/.test(name),
    permission = op.endsWith("perm");
  if (permission && !playerPermissions.includes(perm.value))
    throw Error("请先选择权限");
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
    if (permission) {
      afterAction.value = last;
      setTimeout(() => {
        if (page.value === 3) loadPermissions();
      }, 1800);
    } else go(1);
  }
}
const pathGroups = computed(() =>
  isLinux.value
    ? [
        { title: "", fields: ["Root", "Exe"] },
        {
          title: "游戏数据",
          fields: ["DataHome", "ConfigDir", "Saves", "Logs", "Mods"],
        },
        {
          title: "Steam 与创意工坊",
          fields: ["Steam", "SteamLibrary", "Workshop"],
        },
      ]
    : [
        {
          title: "",
          fields: ["Root", "Exe", "Steam", "Workshop", "Mods", "Saves", "Logs"],
        },
      ],
);
const paths = computed(() => pathGroups.value.flatMap((g) => g.fields));
const pathLabels = computed<Record<string, string>>(() =>
  isLinux.value
    ? {
        ...labels,
        Exe: "自定义 DedicatedServer（LuaCs 等）",
        Steam: "SteamCMD 程序（steamcmd.sh 或 steamcmd）",
        SteamLibrary: "Steam 库根目录（含 steamapps）",
        DataHome: "数据根目录（XDG_DATA_HOME）",
        ConfigDir: "配置文件目录（默认服务端根目录）",
      }
    : labels,
);
const linuxExamples: Record<string, string> = {
  Root: "/srv/barotrauma",
  Exe: "默认使用根目录下的 DedicatedServer",
  Steam: "/srv/steamcmd/steamcmd.sh",
  SteamLibrary: "/srv/steamcmd",
  Workshop: "默认使用 Steam 库内的工坊目录",
  DataHome: "默认使用运行账户的 XDG 数据目录",
  Saves: "自动识别 Multiplayer 目录",
  ConfigDir: "含 serversettings.xml 和 config_player.xml",
};
const policies = computed(() =>
  scopes[1].filter(
    (key) =>
      !["Days", "LogMB"].includes(key) &&
      !(isLinux.value && key === "AutoPanel"),
  ),
);
watch(page, () => {
  pass.value = old.value = newPass.value = newKey.value = "";
  clearKey.value = false;
  paused.value = false;
  follow.value = true;
  filter.value = "";
  consoleKind.value = "";
});

const themes = {
  system: { label: "跟随系统", icon: Monitor },
  light: { label: "浅色", icon: Sun },
  dark: { label: "深色", icon: Moon },
};
const savedTheme = localStorage.getItem("abyss-theme");
const theme = ref<keyof typeof themes>(
  savedTheme === "light" || savedTheme === "dark" ? savedTheme : "system",
);
watch(
  theme,
  (value) => {
    if (value === "system") delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = value;
  },
  { immediate: true },
);
function cycleTheme() {
  theme.value =
    theme.value === "system"
      ? "light"
      : theme.value === "light"
        ? "dark"
        : "system";
  localStorage.setItem("abyss-theme", theme.value);
}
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
    <img src="./abyss.svg" width="40" height="40" alt="" />深渊中枢<button
      v-if="bad"
      @click="safe(init)"
    >
      重新连接
    </button>
  </div>
  <main v-if="session.ok === false" class="auth">
    <section class="login">
      <Sea :login="wideLogin" class="scene" />
      <div class="loginArt"><Waves /> EUROPA &nbsp; / &nbsp; ABYSS CORE</div>
      <div class="loginbox">
        <div class="brand">
          <img src="./abyss.svg" width="40" height="40" alt="" />深渊中枢
          <small>ABYSS CORE</small>
        </div>
        <form @submit.prevent="safe(login)">
          <span v-if="!session.fingerprint" class="warn"
            >HTTP 明文连接，请勿在不可信网络中登录</span
          >
          <div class="tag">
            {{ session.demo ? "隔离模拟环境" : "SERVER MANAGEMENT" }}
            {{ isLinux ? " · Linux x64" : "" }}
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
        <span><Waves /> {{ isLinux ? "LINUX X64" : "ABYSS CORE" }}</span
        ><small>v{{ version }}</small>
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
        ><button
          class="theme-toggle"
          @click="cycleTheme"
          :title="'切换主题，当前为' + themes[theme].label"
          :aria-label="'切换主题，当前为' + themes[theme].label"
        >
          <component :is="themes[theme].icon" /></button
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
          <PerformanceChart
            v-if="running"
            :perf="live.perf"
            :connected="connected"
          />
          <div class="notice" v-else-if="overview.perfDisabled">
            <span class="push">游戏性能接口已关闭</span>
            <button
              @click="
                safe(async () => {
                  await act(
                    'perf.enable',
                    {},
                    '备份并修改 HTTPPanelSettings.xml？仅在 127.0.0.1 端口 ' +
                      overview.perfPort +
                      ' 启用令牌验证的性能查询，关闭游戏 HTTP 管理功能。下次开服生效。',
                  );
                  await refresh();
                })
              "
            >
              启用本机 TPS 监测
            </button>
          </div>
        </template>
        <div v-if="[0, 1].includes(page)" :class="{ bridge: !page }">
          <section class="console">
            <div class="bar" :class="{ 'console-filters': page }">
              <h3>
                <Terminal />实时控制台
                <i v-if="connected && running" class="liveDot" />
              </h3>
              <button class="quiet" v-if="!page" @click="go(1)">
                展开 <ArrowUpRight /></button
              ><template v-else>
                <LogKindFilter v-model="consoleKind" />
                <input
                  v-model="filter"
                  type="search"
                  aria-label="筛选输出"
                  placeholder="筛选输出"
                />
                <button @click="pause">
                  {{ paused ? "继续" : "暂停" }}
                </button>
              </template>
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
              <p v-if="!visible.length">
                {{
                  consoleKind || filter
                    ? "没有符合筛选条件的输出"
                    : "等待服务器输出…"
                }}
              </p>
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
                  <option value="" disabled>请选择权限</option>
                  <option v-for="p in playerPermissions" :key="p" :value="p">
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
                :class="{ danger: !op.endsWith('perm') }"
                :disabled="
                  !running ||
                  live.inputFailed ||
                  !player.trim() ||
                  (op.endsWith('perm') && !perm)
                "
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
            <p class="warn" v-if="perm === 'All'">
              All 包含踢出、封禁及管理其他玩家权限的能力。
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
            </div>
          </section>
          <section class="pad">
            <div class="bar">
              <h3>已保存权限 · {{ permissionData.list?.length || 0 }}</h3>
              <button @click="loadPermissions">刷新权限</button>
            </div>
            <p>
              读取 Data/clientpermissions.xml，游戏写盘后可刷新查看。账号 ID
              与在线编号不同。
            </p>
            <p v-if="permissionError" class="warn">{{ permissionError }}</p>
            <p v-else-if="permissionData.missing">
              未找到权限文件，首次保存玩家权限后再试。
            </p>
            <template v-else>
              <input
                class="wide"
                placeholder="搜索玩家、账号、权限或命令"
                v-model="permissionSearch"
              />
              <p v-if="!savedPlayers.length">暂无匹配的权限记录</p>
              <div class="line" v-for="(r, i) in savedPlayers" :key="i">
                <div class="push">
                  <strong>{{ r.Name }}</strong> <small>{{ r.Account }}</small>
                  <div>
                    {{
                      r.Preset
                        ? "预设 · " + r.Preset
                        : r.Permissions || "无单独权限"
                    }}
                  </div>
                  <details v-if="r.Commands?.length">
                    <summary>允许的命令 · {{ r.Commands.length }}</summary>
                    {{ r.Commands.join("、") }}
                  </details>
                </div>
              </div>
            </template>
          </section>
        </template>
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
          <section class="pad mod-progress" v-if="live.progress">
            <div class="bar">
              <h3>模组维护 · {{ live.progress.Phase }}</h3>
              <strong
                >{{ live.progress.Done }} / {{ live.progress.Total }}</strong
              >
            </div>
            <progress
              class="wide"
              aria-label="模组进度"
              :value="
                live.progress.Done + (live.progress.PendingInstall || 0) / 2
              "
              :max="live.progress.Total"
            />
            <small
              >已安装或回滚 {{ live.progress.Updated }} · 已跳过
              {{ live.progress.Skipped }} · 失败
              {{ live.progress.Failed?.length || 0 }}</small
            >
            <div v-if="live.progress.Unverified?.length" class="row">
              <span class="warn"
                >已跳过
                {{ live.progress.Unverified.length }} 个缺少安装记录的旧包</span
              >
              <button
                :disabled="running || !!live.busy"
                @click="
                  safe(() => batch('workshop', live.progress.Unverified, true))
                "
              >
                单独核验旧包
              </button>
            </div>
            <details v-if="live.progress.Failed?.length">
              <summary class="warn">查看失败原因</summary>
              <div class="records">
                <div v-for="failure in live.progress.Failed">{{ failure }}</div>
              </div>
            </details>
          </section>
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
              新包安装到
              LocalMods/工坊ID，已有包沿用原目录。更新会跳过最新版本。同步缓存仅使用磁盘上的文件，可能覆盖新版。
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
              <h3 v-if="deletingMods">清理未启用模组</h3>
              <h3 v-else>加载顺序 · {{ enabled.length }} 已启用</h3>
              <button v-if="deletingMods" @click="leaveDeleteMode">
                退出批量删除
              </button>
              <button
                v-else
                class="primary"
                :disabled="running || !!live.busy || !mods.hash"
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
              <select v-if="!deletingMods" v-model="filterMods">
                <option value="all">全部模组</option>
                <option value="enabled">已启用</option>
                <option value="off">未启用</option>
                <option value="updates">有更新</option></select
              ><input placeholder="查找模组" v-model="modSearch" /><button
                v-if="!deletingMods"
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
              ><label v-if="!deletingMods" class="btn"
                >导入预设<input
                  hidden
                  type="file"
                  accept=".json"
                  @change="safe(() => preset($event))"
              /></label>
              <button
                v-if="!deletingMods"
                :disabled="running || !!live.busy || !deletable.length"
                @click="deletingMods = true"
              >
                批量删除
              </button>
              <button
                v-if="!deletingMods"
                :disabled="
                  checking || !!live.busy || !workshopIDs.length || !connected
                "
                @click="safe(checkMods)"
                :title="
                  workshopIDs.length
                    ? '跳过缓存，立即逐个查询工坊版本'
                    : '没有带有效工坊 ID 的本地模组'
                "
              >
                <RefreshCw />{{ checking ? "检查中…" : "立即检查更新" }}
              </button>
            </div>
            <div
              v-if="workshopIDs.length && !deletingMods"
              class="notice workshop-notice"
            >
              <div class="push">
                <strong>{{
                  checking
                    ? "正在逐个检查工坊 · " +
                      (checkStatus.Done || 0) +
                      " / " +
                      (checkStatus.Total || workshopIDs.length)
                    : "本地可更新 · " + outdated.length
                }}</strong>
                <small>后台每 30 分钟自动复查，关闭网页后仍会运行。</small>
                <small v-if="workshop.checkedAt || workshop.nextAt">
                  {{
                    workshop.checkedAt
                      ? "上次完成 " + time(workshop.checkedAt)
                      : "尚无完整检查结果"
                  }}
                  {{
                    workshop.nextAt && !checking
                      ? " · 下次 " + time(workshop.nextAt)
                      : ""
                  }}
                </small>
                <div v-if="checkError" class="warn">{{ checkError }}</div>
                <small v-else
                  >更新时复用有效缓存，过期后逐个核验。旧包缺少安装记录时，文件时间仅用于提示。</small
                >
              </div>
              <button
                v-if="uncertain.length"
                :disabled="running || !!live.busy || checking"
                @click="safe(() => batch('workshop', uncertain, true))"
              >
                核验未知版本 · {{ uncertain.length }}
              </button>
              <button
                v-if="outdated.length"
                :disabled="running || !!live.busy || checking"
                @click="safe(() => batch('workshop', outdated))"
              >
                更新这些模组
              </button>
            </div>
            <div v-if="deletingMods" class="notice warn delete-bar">
              <div class="push">
                <strong
                  >批量删除 · 已选 {{ toDelete.length }} /
                  {{ deletable.length }}</strong
                ><small
                  >只列出当前筛选中已保存为未启用的模组。勾选不会改变加载顺序。</small
                >
              </div>
              <button
                @click="
                  selectedForDelete =
                    toDelete.length === deletable.length ? [] : [...deletable]
                "
              >
                {{
                  toDelete.length === deletable.length && deletable.length
                    ? "取消全选"
                    : "全选当前结果"
                }}
              </button>
              <button
                class="danger"
                :disabled="
                  !toDelete.length || removingMods || running || !!live.busy
                "
                @click="safe(() => deleteMods(toDelete))"
              >
                删除所选（{{ toDelete.length }}）
              </button>
            </div>
            <div
              v-for="p in deletingMods ? deletable : modsList"
              class="line modrow"
              :key="p"
              :draggable="enabled.includes(p)"
              @dragstart="drag = p"
              @dragover.prevent
              @drop.prevent="dropAt(p)"
            >
              <GripVertical class="handle" v-if="enabled.includes(p)" />
              <input
                v-if="deletingMods"
                type="checkbox"
                v-model="selectedForDelete"
                :value="p"
                :aria-label="'选择删除 ' + items[p].Name"
              />
              <input
                v-else
                type="checkbox"
                :aria-label="items[p].Name"
                :checked="enabled.includes(p)"
                @change="toggleMod(p)"
              /><b>{{ enabled.includes(p) ? enabled.indexOf(p) + 1 : "—" }}</b>
              <div class="push">
                <strong :title="p">{{ items[p].Name }}</strong>
                <small class="modmeta">{{
                  [
                    items[p].ID && "ID " + items[p].ID,
                    items[p].Version && "版本 " + items[p].Version,
                    items[p].Side,
                    items[p].Present && !items[p].Local && "额外目录",
                  ]
                    .filter(Boolean)
                    .join(" · ")
                }}</small>
                <small
                  v-if="items[p].ID && items[p].Present"
                  :class="{ warn: modState(items[p]).includes('有更新') }"
                >
                  {{ checkError && details[items[p].ID] ? "缓存 · " : ""
                  }}{{ modState(items[p])
                  }}{{
                    details[items[p].ID] > 0
                      ? " · 工坊 " + time(details[items[p].ID])
                      : ""
                  }}
                </small>
                <div class="warn">{{ items[p].Warnings?.join(" / ") }}</div>
              </div>
              <button
                v-if="
                  !deletingMods &&
                  items[p].Local &&
                  details[items[p].ID] > 0 &&
                  modState(items[p]) !== '已是最新'
                "
                :disabled="running || !!live.busy || checking"
                @click="
                  safe(() =>
                    batch('workshop', [items[p].ID], !items[p].Installed),
                  )
                "
              >
                {{ items[p].Installed ? "更新" : "核验" }}
              </button>
              <button
                v-if="!deletingMods && items[p].Present && !enabled.includes(p)"
                class="danger"
                :disabled="running || !!live.busy || savedEnabled.includes(p)"
                :title="
                  savedEnabled.includes(p)
                    ? '请先保存取消启用的修改'
                    : '删除本地副本'
                "
                @click="safe(() => deleteMods([p]))"
              >
                删除
              </button>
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
            <p v-if="deletingMods && !deletable.length">
              当前筛选中没有可删除的模组。请先取消启用并保存顺序。
            </p>
            <p v-else-if="!modsList.length">
              未发现匹配的模组，请核对 config_player.xml 与模组目录。
            </p>
          </section></template
        >
        <Campaigns
          v-if="page === 5 && saves.root && !failure"
          :data="saves"
          :demo="session.demo"
          :connected="connected"
          :busy="!!live.busy"
          :running="!!running || !!live.retry"
          :status="live.saveWatch"
          :ask="ask"
          @loaded="saves = $event"
          @message="notify"
          @dirty="saveOptionsDirty = $event"
        />
        <template v-if="page === 6"
          ><div class="tabs">
            <button :class="{ active: !logsSection }" @click="go(6)">
              统计与报告</button
            ><button :class="{ active: logsSection }" @click="go(6, 1)">
              历史日志
            </button>
          </div>
          <section class="pad">
            <div class="bar">
              <h3>日志下载</h3>
              <small
                >{{ ((live.logBytes || 0) / 1048576).toFixed(2) }} /
                {{ c.LogMB || 50 }} MB · 最多 {{ c.Days }} 天</small
              >
            </div>
            <div class="row">
              <a class="btn" href="/api/logs.txt" download
                ><Download />下载全部原文</a
              >
              <a class="btn" href="/api/logs.txt?low=1" download
                ><Download />低 TPS 前后 30 秒</a
              >
              <button @click="go(8, 1)">调整滚动容量</button>
            </div>
            <small
              >按时间滚动清理。下载包含当前保留的原始记录，可能含账号和密码，请妥善保管。</small
            >
            <small v-if="aiStatus">AI · {{ aiStatus }}</small>
          </section>
          <LogReport
            v-if="report"
            v-show="!logsSection"
            :report="report"
            @analyze="
              (name: string) =>
                safe(() =>
                  act(
                    'ai',
                    { Name: name },
                    '将近期过滤后的游戏日志发送至 OpenCode Go，可能含玩家标识。继续？',
                  ),
                )
            "
          />
          <LogHistory
            v-if="logsSection"
            v-model="logFilter"
            :data="logPage"
            :loading="loading"
            @search="safe(refresh)"
            @more="safe(() => refresh(true))"
          />
        </template>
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
            <div class="bar">
              <h3>服务端路径</h3>
              <span v-if="isLinux" class="tag"
                ><Terminal /> Linux x64 · PTY</span
              >
            </div>
            <p v-if="!c.Root">
              首次使用 ·
              先保存服务端根目录，再回总览开服。公网选项位于“访问与密码”。
            </p>
            <p v-if="isLinux">
              填写含可执行文件 DedicatedServer
              的绝对路径，注意大小写。遇到符号链接，请用 realpath
              获取实际目录。切换服务端时请清空旧路径，再点「自动识别路径」。
            </p>
            <p v-else>
              填写云服务器上的绝对路径。原版只需根目录，自定义启动程序仅用于特殊运行环境。填写服务端根目录或
              SteamCMD
              位置后，可自动补全空白项。切换安装位置时，请清空不再使用的旧路径。
            </p>
            <p v-if="session.demo" class="warn">
              模拟模式只保存路径草稿。请运行
              {{
                isLinux ? "./AbyssCore -quiet" : "AbyssCore.exe"
              }}
              配置真实服务端。
            </p>
            <p v-else-if="running || conf.pending" class="warn">
              路径修改将在停服后、下次开服前应用。当前目录 {{ c.Root }}
            </p>
            <template v-for="group in pathGroups" :key="group.title">
              <div v-if="group.title" class="path-section">
                <strong>{{ group.title }}</strong>
                <small v-if="group.fields.includes('DataHome')">
                  启动游戏时会设置
                  XDG_DATA_HOME。存档和配置目录只影响面板读取、备份和编辑的位置。
                </small>
                <small v-else>
                  使用系统安装的 SteamCMD
                  时，请核对下载目录。面板将从这里校验模组并同步到 LocalMods。
                </small>
              </div>
              <div class="grid">
                <label v-for="k in group.fields" :key="k"
                  >{{ pathLabels[k]
                  }}<input
                    v-model="pathForm[k]"
                    spellcheck="false"
                    :title="pathForm[k] || undefined"
                    :placeholder="
                      isLinux
                        ? linuxExamples[k] || '选填'
                        : k === 'Root'
                          ? 'D:\\Barotrauma'
                          : '选填'
                    "
                /></label>
              </div>
            </template>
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
                      '确认用 SteamCMD 更新并校验游戏文件？会覆盖 EP 等自定义补丁，请先独立备份。更新后可重新检查 EP 兼容性。',
                    ),
                  )
                "
              >
                更新服务端
              </button>
            </div>
          </section>
          <EPInstaller
            v-if="section === 0"
            :root="c.Root || ''"
            :platform="session.platform"
            :demo="session.demo"
            :unapplied="changed(0) || conf.pending"
            :live="live"
            :connected="connected"
            @action="
              (op, data, question) => safe(() => act(op, data, question))
            "
          />
          <section v-show="section === 1" class="pad">
            <h3>运行策略</h3>
            <p v-if="isLinux">
              面板开机启动由 systemd 管理，请使用运行包中的
              abyss-core.service。游戏命令通过 Linux 伪终端发送。
            </p>
            <label v-for="k in policies" class="check"
              ><input
                type="checkbox"
                v-model="c[k]"
                :disabled="session.demo && k === 'AutoPanel'"
              />{{ labels[k] }}</label
            ><label
              >日志保留天数<input
                type="number"
                v-model.number="c.Days" /></label
            ><label
              >日志容量上限 (MB)<input
                type="number"
                min="1"
                max="1024"
                step="1"
                v-model.number="c.LogMB"
            /></label>
            <small
              >默认 50 MB，可设 1–1024
              MB。超过容量或保留天数时自动清理最早的记录。</small
            >
            <button @click="safe(saveConfig)">保存策略</button
            ><label class="check"
              ><input
                type="checkbox"
                v-model="anim"
              />界面动效（仅此浏览器，立即生效）</label
            >
          </section>
          <section v-show="section === 2" class="pad">
            <h3>OpenCode Go</h3>
            <p v-if="isLinux">
              API Key 和敏感日志用本机密钥加密。备份 data 时请一并保管
              abyss.key，权限设为 0600。
            </p>
            <p v-if="conf.keyInvalid" class="warn">
              已保存的密钥无法在当前环境解密，请重新输入并保存。
            </p>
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
