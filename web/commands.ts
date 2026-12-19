export const permissions = [
  "Kick",
  "Ban",
  "ManageRound",
  "Unban",
  "SelectSub",
  "SelectMode",
  "ManageCampaign",
  "ServerLog",
  "ManageSettings",
  "ManagePermissions",
  "KarmaImmunity",
  "ManageMoney",
  "SellInventoryItems",
  "SellSubItems",
  "ManageMap",
  "ManageHires",
  "ManageBotTalents",
  "SpamImmunity",
  "ConsoleCommands",
  "All",
];
export function playerArg(name: string) {
  if (!name || /[\x00-\x1f"\\]/.test(name)) return "";
  return /\s/.test(name) ? '"' + name + '"' : name;
}
const hints: Record<string, string> = {
  clientlist: "查询在线玩家和编号",
  giveperm: "授予权限 · 昵称或编号 权限",
  revokeperm: "撤销权限 · 昵称或编号 权限",
  showperm: "查看玩家权限",
  help: "查询命令帮助",
  kick: "踢出 · 昵称",
  kickid: "踢出 · 编号",
  ban: "封禁 · 昵称",
  banid: "封禁 · 编号",
  unban: "解封",
  say: "服务器发言",
  startgame: "开始回合",
  endgame: "结束回合",
  exit: "关闭服务器",
  restart: "重启",
  mute: "禁言",
  unmute: "取消禁言",
  netstats: "网络统计",
  readycheck: "发起准备检查",
  setmaxplayers: "设置人数上限",
  giverank: "分配权限组",
  givecommandperm: "授予命令权限",
  revokecommandperm: "撤销命令权限",
};
const commands = [
  ...Object.keys(hints),
  ..."botcount botspawnmode killdisconnectedtimer autorestart autorestartinterval autorestarttimer startwhenclientsready spawn spawncharacter spawnnpc togglekarma resetkarma setkarma showkarma banaddress setclientcharacter difficulty leveldifficulty enablecheats traitorlist setpassword setserverpassword maxplayers reset quit close msg servername servermsg seed levelseed randomizeseed gamemode mission sub submarine shuttle respawnnow startround start endround end banip unbanaddress unbanip spawnitem give giveitem items itemlist itemassemblies disablecrewai enablecrewai teleportcharacter teleport teleportsub godmode heal revive givetalent unlocktalents freeze ragdoll control freecam money showmoney campaigndestination tags taglist sendchatmessage setskill setsalary".split(
    " ",
  ),
];
export function suggest(text: string, players: string[]) {
  const line = text.trimStart();
  if (!line) return [];
  if (/^giveprem(?:\s|$)/i.test(line))
    return [
      {
        label: "giveperm",
        hint: "修正拼写",
        value: "giveperm" + (line.slice(8) || " "),
      },
    ];
  const [, head, tail] = line.match(/^(\S+)(?:\s+([\s\S]*))?$/)!;
  const op = head.toLowerCase();
  function options(
    items: string[],
    prefix: string,
    query: string,
    kind: string,
  ) {
    return items
      .filter((x) => x.toLowerCase().startsWith(query.toLowerCase()))
      .map((label) => ({
        label,
        hint: kind || hints[label] || "游戏命令",
        value: prefix + (kind === "在线玩家" ? playerArg(label) : label) + " ",
      }));
  }
  if (tail === undefined) return options(commands, "", op, "");
  if (op === "help") return options(commands, "help ", tail, "");
  if (
    ![
      "giveperm",
      "revokeperm",
      "showperm",
      "kick",
      "ban",
      "mute",
      "unmute",
      "giverank",
      "givecommandperm",
      "revokecommandperm",
    ].includes(op)
  )
    return [];
  const args = tail.match(/^("[^"]+"|[^"\s]+)\s+(.*)$/);
  if (args && ["giveperm", "revokeperm"].includes(op))
    return options(permissions, op + " " + args[1] + " ", args[2], "权限");
  return options(
    players.filter((p) => playerArg(p) && !/^\d+$/.test(p)),
    op + " ",
    tail.replace(/^"|"$/g, ""),
    "在线玩家",
  );
}
