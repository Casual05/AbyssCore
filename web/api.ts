export async function request(path: string, data?: any) {
  const r = await fetch("/api/" + path, {
    method: data ? "POST" : "GET",
    headers: { "X-Abyss": "1", "Content-Type": "application/json" },
    body: data instanceof File ? data : JSON.stringify(data),
  });
  if (r.status === 401) {
    location.reload();
    throw Error("登录已过期");
  }
  if (!r.ok)
    throw Error(
      (await r.json().catch(() => null))?.error || "请求失败 " + r.status,
    );
  return r.json();
}
export const api = (op: string, data: any = {}) =>
  request("action", { Op: op, ...data });
export type LogFilter = { Period: string; Name: string; Value: string };
export type LogPage = {
  dates: string[];
  more: boolean;
  items: {
    ID: number;
    Day: string;
    Clock: string;
    Src: string;
    Kind: string;
    Msg: string;
    ANSI?: string;
  }[];
};
export type Report = {
  counts: Record<string, number>;
  players: Record<string, number>;
  causes: Record<string, number>;
  faults: Record<string, number>;
  ai: string[] | null;
  diary?: string[];
  diagnostics?: string[];
  rounds: {
    id: number;
    start: number;
    end?: number;
    joins: number;
    death: number;
    errors: number;
    peak: number;
    notes: string[];
  }[];
};
export const time = (t: number) =>
  new Date(t * 1000).toLocaleString("zh-CN", { hour12: false });
export const duration = (t = 0) =>
  [Math.floor(t / 3600), Math.floor(t / 60) % 60, t % 60]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
export const labels: Record<string, string> = {
  ServerName: "房间名称",
  MaxPlayers: "最大人数",
  port: "游戏端口",
  queryport: "查询端口",
  password: "游戏密码（留空保留）",
  GameModeIdentifier: "游戏模式",
  IsPublic: "公开房间",
  AllowFriendlyFire: "允许友伤",
  SaveServerLogs: "保存游戏日志",
  ServerMessageText: "服务器公告",
  AllowSpectating: "允许旁观",
  VoiceChatEnabled: "语音聊天",
  AllowModDownloads: "允许下载模组",
  Language: "语言",
  SelectedSubmarine: "潜艇",
  BotCount: "机器人数量",
  AllowVoteKick: "允许投票踢出",
  AutoRestart: "自动开始下一局",
  RespawnInterval: "重生间隔",
  TickRate: "更新频率",
  Root: "服务端根目录",
  Exe: "自定义 DedicatedServer.exe（LuaCs 等）",
  Steam: "SteamCMD.exe 路径",
  Workshop: "工坊下载目录（默认 steamapps / workshop / content / 602960）",
  Mods: "额外模组目录（WorkshopMods / Installed）",
  Saves: "战役存档目录",
  Logs: "日志目录（默认 ServerLogs）",
  AutoGame: "面板启动时开服",
  AutoPanel: "开机启动面板（计划任务）",
  Recovery: "异常退出自动恢复",
  PlainPipe: "兼容输入模式 · 终端使用 -simpleio（下次开服生效，可能缺少颜色）",
  RoundAI: "每局结束生成全船日记",
  CrashAI: "崩溃时生成错误报告",
  DailyAI: "每日生成全船日记",
  BackupAt: "备份存档（仅停服时）",
  RestartAt: "重启运行中的服务",
  DailyAt: "生成日报（需开启每日总结）",
  AnnounceAt: "发送游戏公告",
};
export function exportFile(value: any) {
  const u = URL.createObjectURL(
    new Blob([JSON.stringify(value, null, 2)], { type: "application/json" }),
  );
  const a = document.createElement("a");
  a.href = u;
  a.download = "abyss-mods.json";
  a.click();
  URL.revokeObjectURL(u);
}
