import { test, expect, type Page } from "@playwright/test";
import { spawn } from "node:child_process";
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import path from "node:path";
test.use({ launchOptions: { channel: "chrome" }, ignoreHTTPSErrors: true });
test("isolated demo lifecycle", async ({ page, request }) => {
  test.setTimeout(100000);
  const home = mkdtempSync(path.resolve(".tools/test-"));
  const child = spawn(
    "release/AbyssCore.exe",
    ["-demo", "-quiet", "-home", home],
    { windowsHide: true },
  );
  child.stderr.on("data", (v) => console.error(String(v)));
  const base = "https://127.0.0.1:8844";
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const click = async (n: string) =>
    page
      .getByRole("button", { name: n, exact: true })
      .first()
      .click({ timeout: 5000 });
  const nav = async (n: string) =>
    page.locator("nav").getByText(n, { exact: true }).click({ timeout: 5000 });
  const post = (Op: string, args = {}) =>
    page.evaluate(
      async (body) => {
        let r = await fetch("/api/action", {
          method: "POST",
          headers: { "X-Abyss": "1" },
          body: JSON.stringify(body),
        });
        return r.json();
      },
      { Op, ...args },
    );
  try {
    await expect
      .poll(async () => {
        try {
          return (await request.get(base + "/api/session")).status();
        } catch {
          return 0;
        }
      })
      .toBe(200);
    expect((await request.get(base + "/api/live")).status()).toBe(401);
    await page.goto(base);
    const pwd = "testing-12345678";
    for (let i = 0; i < 2; i++)
      await page.locator("input").nth(i).fill(pwd, { timeout: 5000 });
    await page.waitForTimeout(600);
    await page.screenshot({ path: ".tools/login.png" });
    await click("初始化面板");
    await expect(page.getByText("实时连接")).toBeVisible();
    const theme = page.getByRole("button", { name: /^切换主题/ });
    const html = page.locator("html");
    await page.emulateMedia({ colorScheme: "dark" });
    await expect(html).toHaveCSS("color-scheme", "dark");
    await theme.click();
    await expect(html).toHaveCSS("color-scheme", "light");
    await page.reload();
    await expect(theme).toHaveAccessibleName("切换主题，当前为浅色");
    await page.emulateMedia({ colorScheme: "light" });
    await theme.click();
    await expect(html).toHaveCSS("color-scheme", "dark");
    await theme.click();
    await expect(html).toHaveCSS("color-scheme", "light");
    await expect(theme).toHaveAccessibleName("切换主题，当前为跟随系统");
    await click("开服");
    await expect(page.getByText("Diver joined the server")).toBeVisible();
    await expect(page.getByText("中文模组加载完成", { exact: true })).toHaveCSS(
      "color",
      "rgb(217, 170, 56)",
    );
    await expect(
      page.getByText("Abyss test server ready", { exact: true }),
    ).toHaveCSS("color", "rgb(102, 241, 243)");
    await page.locator(".output").screenshot({ path: "release/terminal.png" });
    await page.locator(".toast").click();
    await page.waitForTimeout(360);
    await page.screenshot({ path: ".tools/dashboard.png", fullPage: true });
    const desktop = page.viewportSize()!;
    await nav("服务器设置");
    await expect(page.locator(".running-note")).toBeVisible();
    await expect(page.locator(".groups button")).toHaveCount(11);
    await page.setViewportSize({ width: 400, height: 870 });
    await page.mouse.move(0, 0);
    await page.screenshot({
      path: ".tools/settings-running.png",
      animations: "disabled",
    });
    await page.setViewportSize(desktop);
    await page.keyboard.press("Control+k");
    await page.getByLabel("搜索页面").fill("运行策略");
    await page.keyboard.press("Enter");
    await expect(page.getByText("保存策略", { exact: true })).toBeVisible();
    await page.getByLabel("界面动效", { exact: false }).uncheck();
    await expect(page.locator("html")).toHaveClass(/still/);
    await page.getByLabel("界面动效", { exact: false }).check();
    await nav("总览");
    await click("停服");
    await page
      .locator("dialog[open]")
      .getByRole("button", { name: "取消", exact: true })
      .click();
    await expect(page.getByText("运行中", { exact: true })).toBeVisible();

    expect((await post("start")).error).toBeTruthy();
    await nav("玩家管理");
    await click("Diver");
    await page.locator("select").first().selectOption("All");
    await click("授予权限");
    await expect(page.locator("dialog[open]")).toContainText(
      "giveperm Diver All",
    );
    await page.locator("dialog .primary").click();
    await expect(page.getByText("模拟回执 · giveperm Diver All")).toBeVisible();
    await page.getByLabel("玩家昵称或编号").fill("Casual.");
    await click("撤销权限");
    await expect(page.locator("dialog[open]")).toContainText(
      "revokeperm Casual. All",
    );
    await page.locator("dialog[open]").getByText("取消").click();
    await nav("实时控制台");
    const input = page.locator(".input input");
    await input.fill("giveprem");
    await input.press("Tab");
    await expect(input).toHaveValue("giveperm ");
    await page.getByRole("option", { name: /Diver/ }).click();
    await input.press("ArrowDown");
    await input.press("Tab");
    await expect(input).toHaveValue("giveperm Diver Ban ");
    await input.fill("cli");
    await input.press("Escape");
    await expect(page.getByRole("listbox")).toHaveCount(0);
    await input.press("Tab");
    await expect(input).toHaveValue("clientlist ");

    await page.locator(".input input").press("Enter");
    await expect(page.getByText("1 : Diver")).toBeVisible();
    await post("send", { Value: "Warning: high latency" });
    await post("send", { Value: "Error: missing mod" });
    const output = page.locator(".output");
    await expect(output).toContainText("模拟回执 · Warning: high latency");
    await expect(output).toContainText("模拟回执 · Error: missing mod");
    await click("暂停");
    await click("警告");
    // ConPTY may echo the command in addition to the server response.
    await expect(output.locator("> div:not(.警告)")).toHaveCount(0);
    await expect(output).toContainText("模拟回执 · Warning: high latency");
    await page.getByPlaceholder("筛选输出").fill("missing");
    await expect(output).toContainText("没有符合筛选条件的输出");
    await click("错误");
    await expect(output.locator("> div:not(.错误)")).toHaveCount(0);
    await expect(output).toContainText("模拟回执 · Error: missing mod");
    await page.getByPlaceholder("筛选输出").clear();
    await click("信息");
    await expect(output).toContainText("1 : Diver");
    await expect(output.locator("> div:not(.信息)")).toHaveCount(0);
    await page.getByLabel("事件类型").selectOption("加入");
    await expect(output).toContainText("Diver joined the server");
    await click("全部");
    await click("继续");
    await checkFilterWidths(page, "console");
    await page.setViewportSize(desktop);
    const command = "say password=demo-only-42";
    const receipt = "模拟回执 · " + command;
    await input.fill(command);
    await input.press("Enter");
    await expect(page.locator(".output")).toContainText(receipt);
    expect(await post("logs", { Value: "demo-only-42" })).toContainEqual(
      expect.objectContaining({ Src: "终端", Msg: receipt }),
    );
    await post("send", { Value: "crash" });
    await expect
      .poll(async () => await page.locator(".output").innerText(), {
        timeout: 6000,
      })
      .toContain("异常退出");
    await expect
      .poll(async () => await page.locator(".output").innerText(), {
        timeout: 20000,
      })
      .toContain("秒后尝试恢复");
    await expect
      .poll(
        async () =>
          (await page.locator(".output").innerText()).match(/Diver joined/g)
            ?.length,
        { timeout: 22000 },
      )
      .toBe(2);
    await nav("总览");

    await click("停服");
    await page.locator("dialog .primary").click();
    await expect(page.getByText("已停止", { exact: true })).toBeVisible();
    let xml = await post("settings");
    expect(xml.fields.ServerName).toBeTruthy();
    expect(
      await post("settings.save", {
        Hash: xml.hash,
        Fields: { MaxPlayers: "14" },
      }),
    ).toBe(true);
    await nav("服务器设置");
    if (await page.locator(".toast").count())
      await page.locator(".toast").click();
    const groups = page.locator(".groups button");
    await expect(groups).toHaveCount(11);
    for (const width of [320, 360]) {
      await page.setViewportSize({ width, height: 800 });
      expect(
        await groups.evaluateAll((buttons) =>
          buttons
            .filter((b) => b.scrollWidth > b.clientWidth + 1)
            .map((b) => b.textContent),
        ),
        `${width}px 分类文字溢出`,
      ).toEqual([]);
    }
    await page.screenshot({
      path: ".tools/settings-mobile.png",
      animations: "disabled",
    });
    for (const button of await groups.all())
      await button.click({ trial: true });
    await groups.filter({ hasText: "战役设置" }).click();
    await expect(page.getByLabel("战役预设名")).toBeVisible();
    await page.setViewportSize(desktop);
    await page.evaluate(() => window.scrollTo(0, 0));
    await page.waitForTimeout(300);
    await page.screenshot({ path: ".tools/settings.png" });
    const search = page.getByPlaceholder("跨分类搜索中文名称或 XML 字段");
    await search.fill("OxygenMultiplier");
    await page.locator(".entry input[type=number]").fill("0.83");

    await nav("总览");
    await page
      .locator("dialog[open]")
      .getByRole("button", { name: "取消", exact: true })
      .click();
    await expect(page.locator(".entry input[type=number]")).toHaveValue("0.83");
    await page.getByRole("button", { name: /保存配置/ }).click();
    await page.locator("dialog .primary").click();
    await expect
      .poll(
        async () => (await post("settings")).fields.campaign_OxygenMultiplier,
      )
      .toBe("0.83");
    await nav("模组管理");
    await click("创意工坊");
    await page.locator('input[accept=".xml,.cmd"]').setInputFiles({
      name: "mods.cmd",
      mimeType: "text/plain",
      buffer: Buffer.from(
        "+workshop_download_item 602960 1234 +workshop_download_item 10 2345",
      ),
    });
    await expect(page.getByText(/导入 1 项/)).toBeVisible();
    await nav("面板设置");
    const root = page.getByLabel("服务端根目录", { exact: true });
    await root.fill("D:\\other\\server");
    await click("运行策略");
    await click("保存策略");
    await expect(page.locator(".toast")).toContainText("已保存运行策略");
    await click("路径");
    await expect(root).toHaveValue("D:\\other\\server");

    await click("保存路径");
    await expect
      .poll(async () => (await post("config")).paths.Root)
      .toBe("D:\\other\\server");
    await nav("总览");
    expect((await post("settings")).fields.MaxPlayers).toBe("14");
    expect(
      (
        await post("settings.save", {
          Hash: xml.hash,
          Fields: { MaxPlayers: "15" },
        })
      ).error,
    ).toBeTruthy();
    let mods = await post("mods");
    expect(mods.order.length).toBe(1);
    expect(
      await post("mods.save", {
        Hash: mods.hash,
        Order: Object.keys(mods.items),
      }),
    ).toBe(true);
    expect((await post("mods")).order.length).toBe(2);
    expect(await post("backup")).toBe(true);
    expect(
      await post("restore", { Name: (await post("saves")).backups[0] }),
    ).toBe(true);
    await page.setViewportSize({ width: 360, height: 800 });
    if (await page.locator(".toast").count())
      await page.locator(".toast").click();
    await page.waitForTimeout(650);
    await page.screenshot({ path: ".tools/mobile.png", fullPage: true });
    for (let n of [
      "服务器设置",
      "玩家管理",
      "模组管理",
      "战役与存档",
      "日志中心",
      "定时任务",
      "面板设置",
    ]) {
      await page.locator(".mobile").click();
      await nav(n);
      await page.waitForTimeout(250);
      if (n === "日志中心") {
        await expect(page.locator(".players")).toContainText("Diver");
        await expect(page.locator(".records")).toHaveCount(0);
        await click("历史日志");
        await page.getByPlaceholder("搜索记录").fill("demo-only-42");
        await click("查询");
        await expect(
          page.locator(".records .line:not(:has-text('demo-only-42'))"),
        ).toHaveCount(0);
        await expect(page.locator(".records")).toContainText(receipt);
        await checkLogDates(page, home);
        await click("统计与报告");
        await checkLogReport(page);
      }
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth),
        n,
      ).toBeLessThanOrEqual(360);
    }
    expect(errors).toEqual([]);
    await page.locator(".mobile").click();
    await click("退出登录");
    await expect(page.getByText("管理员登录")).toBeVisible();
  } finally {
    child.kill();
  }
});

async function checkFilterWidths(page: Page, area: string) {
  await page.mouse.move(0, 0);
  for (const width of [400, 320, 360]) {
    await page.setViewportSize({ width, height: 840 });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(width);
    expect(
      await page
        .locator(".log-kinds button")
        .evaluateAll((buttons) =>
          buttons
            .filter((b) => b.scrollWidth > b.clientWidth + 1)
            .map((b) => b.textContent),
        ),
    ).toEqual([]);
    if (width === 400)
      await page.screenshot({
        path: ".tools/" + area + "-mobile.png",
        fullPage: true,
        animations: "disabled",
      });
  }
}

async function checkLogDates(page: Page, home: string) {
  const db = new DatabaseSync(path.join(home, "demo", "data", "panel.db"));
  try {
    db.exec("PRAGMA busy_timeout=3000");
    const insert = db.prepare(
      "INSERT INTO events(t,src,kind,msg) VALUES(?,'游戏',?,?)",
    );
    const sample = (day: number, hour: number, kind: string, message: string) =>
      insert.run(
        new Date(2024, 1, day, hour, 10, 15).getTime() / 1000,
        kind,
        message,
      );
    sample(28, 22, "信息", "服务器已保存战役进度");
    sample(29, 12, "开局", "回合开始");
    sample(29, 13, "加入", "潜水员已加入服务器");
    sample(29, 14, "警告", "服务器延迟较高");
    sample(29, 15, "错误", "模组加载错误");
    insert.run(new Date(2024, 2, 1, 10).getTime() / 1000, "局末", "回合结束");
    db.exec(`WITH RECURSIVE seq(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<201)
      INSERT INTO events(t,src,kind,msg) SELECT 1688169600,'游戏','信息','早期日志 ' || n FROM seq`);
  } finally {
    db.close();
  }
  const year = page.getByLabel("年份", { exact: true });
  const month = page.getByLabel("月份", { exact: true });
  const day = page.getByLabel("日期", { exact: true });
  const rows = page.locator(".records .line");
  await page.getByRole("button", { name: "重置", exact: true }).click();
  await expect(month).toBeDisabled();
  await year.selectOption("2024");
  await expect(rows).toHaveCount(6);
  await month.selectOption("2024-02");
  await expect(rows).toHaveCount(5);
  await expect(page.locator(".records summary")).toHaveCount(2);
  await checkFilterWidths(page, "history");
  const choose = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await choose("信息");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("服务器已保存战役进度");
  await choose("全部");
  await day.selectOption("2024-02-29");
  await expect(rows).toHaveCount(4);
  await expect(rows.first()).toContainText("15:10:15");
  await choose("错误");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("模组加载错误");
  await page.getByPlaceholder("搜索记录").fill("延迟");
  await choose("查询");
  await expect(page.getByText("未找到匹配记录")).toBeVisible();
  await choose("警告");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("服务器延迟较高");
  await page.getByPlaceholder("搜索记录").clear();
  await page.getByLabel("事件类型").selectOption("加入");
  await expect(rows.first()).toContainText("潜水员已加入服务器");
  await choose("全部");
  await year.selectOption("2023");
  await expect(month).toHaveValue("");
  await expect(day).toBeDisabled();
  await expect(rows).toHaveCount(200);
  await page.getByRole("button", { name: "加载更早记录" }).click();
  await expect(rows).toHaveCount(201);
  await expect(rows.last()).toContainText("早期日志 1");
}

async function checkLogReport(page: Page) {
  const start = Date.parse("2026-12-17T14:25:27+08:00") / 1000;
  const rounds = Array.from({ length: 12 }, (_, i) => ({
    id: 12 - i,
    start: i < 2 ? start : start - i * 3600,
    end: i === 2 ? undefined : i < 2 ? start : start - i * 3600 + 2172,
    joins: i,
    death: i % 3,
    errors: i === 3 ? 12 : 0,
    peak: i + 1,
    notes: ["局内事件 " + (12 - i)],
  }));
  await page.route("**/api/action", (route) => {
    if (route.request().postDataJSON().Op !== "report") return route.continue();
    return route.fulfill({
      json: {
        counts: {
          信息: 5821,
          加入: 67,
          局末: 19,
          开局: 28,
          死亡: 7,
          离开: 55,
          警告: 173,
          错误: 6373,
        },
        players: {
          海盐: 11,
          北冥: 18,
          "Abyss-Diver-0123456789": 4,
          欧罗巴观测站的见习潜水员: 5,
          Echo: 15,
          深海: 2,
        },
        rounds,
        causes: { 缺氧: 3 },
        faults: { ["Error-" + "x".repeat(100)]: 7 },
        ai: ["12-17 12:00 · 日报\n测试日报内容"],
      },
    });
  });
  await page.getByRole("button", { name: "刷新", exact: true }).click();
  await expect(page.locator(".players li")).toHaveCount(5);
  await expect(page.locator(".players li").first()).toContainText("北冥");
  await expect(page.locator(".counts dd")).toHaveCount(8);
  await expect(page.locator(".rounds details")).toHaveCount(5);
  await page.mouse.move(0, 0);
  for (const width of [1280, 400, 320, 360]) {
    await page.setViewportSize({ width, height: 840 });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(width);
    if (width === 400 || width === 1280)
      await page.screenshot({
        path: ".tools/report-" + width + ".png",
        fullPage: true,
        animations: "disabled",
      });
  }
  await page.getByRole("button", { name: "全部 6 人" }).click();
  await expect(page.locator(".players li")).toHaveCount(6);
  await page.locator(".rounds summary").first().click();
  await expect(page.getByText("局内事件 12")).toBeVisible();
  await page.getByRole("button", { name: "下一页局次" }).click();
  await expect(page.locator(".pager")).toContainText("2 / 3");
  await expect(page.locator(".rounds details[open]")).toHaveCount(0);
  await page.getByText("死因与错误汇总").click();
  await expect(page.locator(".breakdown").first()).toContainText("缺氧");
  await page.getByText("AI 报告", { exact: true }).click();
  await page.getByText("12-17 12:00 · 日报", { exact: true }).click();
  await expect(page.locator(".more pre")).toBeVisible();
  await page.unroute("**/api/action");
}

test("admin workflows in isolated demo", async ({ page, request }) => {
  test.setTimeout(60000);
  const home = mkdtempSync(path.resolve(".tools/test-"));
  const root = path.join(home, "demo/data/simulation");
  const put = (name: string, data: string) => {
    const file = path.join(root, name);
    mkdirSync(path.dirname(file), { recursive: true });
    writeFileSync(file, data);
  };
  put(
    "Data/clientpermissions.xml",
    '<ClientPermissions><Client name="测试船员" accountid="Steam_42" permissions="ManageMap, ServerLog"><command name="help"/></Client></ClientPermissions>',
  );
  put(
    "LocalMods/12345/filelist.xml",
    '<contentpackage name="声呐增强" modversion="3.1" installtime="100"/>',
  );
  put(
    "LocalMods/Other/filelist.xml",
    '<contentpackage name="模拟艇体" modversion="1.0"/>',
  );
  const child = spawn(
    "release/AbyssCore.exe",
    ["-demo", "-quiet", "-home", home],
    { windowsHide: true },
  );
  const base = "https://127.0.0.1:8844";
  const nav = (name: string) =>
    page.locator("nav").getByText(name, { exact: true }).click();
  const btn = (name: string) => page.getByRole("button", { name, exact: true });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  try {
    await expect
      .poll(async () => {
        try {
          return (await request.get(base + "/api/session")).status();
        } catch {
          return 0;
        }
      })
      .toBe(200);
    expect((await request.get(base + "/api/logs.txt")).status()).toBe(401);
    let checks = 0;
    let cache: any;
    await page.route("**/api/action", async (route) => {
      const q = route.request().postDataJSON();
      if (q.Op === "mods") {
        const response = await route.fetch();
        const view = await response.json();
        const now = Math.floor(Date.now() / 1000);
        cache = {
          ...view.workshop,
          checkedAt: now,
          nextAt: now + 1800,
          details: { "12345": 1780000000 },
        };
        view.workshop = cache;
        return route.fulfill({ response, json: view });
      }
      if (q.Op !== "check") return route.continue();
      checks++;
      return route.fulfill({ json: cache });
    });
    await page.routeWebSocket("**/api/live", (ws) => {
      const server = ws.connectToServer();
      server.onMessage((raw) => {
        const d = JSON.parse(raw.toString());
        d.progress = {
          Phase: "已完成",
          Done: 3,
          Total: 3,
          Skipped: 1,
          Updated: 1,
          Failed: ["示例 · 工坊项目不可用"],
        };
        d.perf = {
          Points: Array.from({ length: 90 }, (_, i) => ({
            T: i * 2,
            Value: i === 45 ? 42 : 59 + Math.sin(i),
          })),
          Threshold: 55,
          Status: "",
        };
        ws.send(JSON.stringify(d));
      });
    });
    await page.goto(base);
    for (const i of [0, 1])
      await page.locator("input").nth(i).fill("sample-local-123");
    await btn("初始化面板").click();
    await btn("开服").click();
    await expect(
      page.getByRole("img", { name: "最近三分钟游戏 TPS 曲线" }),
    ).toBeVisible();
    await nav("玩家管理");
    await btn("Diver").click();
    const selector = page.locator("select").first();
    await expect(selector).toHaveValue("");
    expect(await selector.locator("option").allTextContents()).not.toContain(
      "Kick",
    );
    await expect(selector.locator("option[value=Ban]")).toHaveCount(0);
    await expect(btn("授予权限")).toBeDisabled();
    await expect(btn("踢出")).toBeEnabled();
    await expect(page.getByText("Steam_42")).toBeVisible();
    await page.getByText("允许的命令", { exact: false }).click();
    await expect(page.getByText("help", { exact: false })).toBeVisible();
    await page.screenshot({ path: ".tools/players-new.png", fullPage: true });
    await btn("查询玩家列表").click();
    await expect(page.locator(".output")).toContainText("1 : Diver");
    await expect(page.locator(".output")).not.toContainText("***************");
    await nav("总览");
    await btn("停服").click();
    await page.locator("dialog .primary").click();
    await expect(page.getByText("已停止", { exact: true })).toBeVisible();
    await nav("服务器设置");
    const search = page.getByPlaceholder("跨分类搜索中文名称或 XML 字段");
    await search.fill("port");
    await expect(page.getByLabel("游戏端口", { exact: true })).toHaveAttribute(
      "type",
      "number",
    );
    await expect(
      page
        .locator(".entry")
        .filter({ hasText: "查询端口" })
        .locator('[type="range"]'),
    ).toHaveCount(0);
    await search.fill("MaxLagCompensation");
    await expect(page.locator("input[type=range]")).toHaveAttribute(
      "max",
      "500",
    );
    await page.locator(".entry input[type=number]").fill("501");
    await expect(page.getByRole("button", { name: /保存配置/ })).toBeDisabled();
    await page.getByTitle("还原字段").click();
    await search.fill("KillDisconnectedTime");
    await expect(page.locator(".entry")).toContainText("(s)");
    await nav("模组管理");
    await expect(page.getByText("更新这些模组")).toBeVisible();
    expect(checks).toBe(0);
    await btn("刷新").click();
    await expect(page.getByText("更新这些模组")).toBeVisible();
    expect(checks).toBe(0);
    await btn("立即检查更新").click();
    await expect.poll(() => checks).toBe(1);
    await expect(btn("立即检查更新")).toBeEnabled();
    const row = page.locator(".modrow").filter({ hasText: "声呐增强" });
    await expect(row).toContainText("有更新");
    await expect(row).not.toContainText("待核对");
    expect((await row.innerText()).match(/12345/g)?.length).toBe(1);
    await expect(page.getByRole("progressbar")).toHaveAttribute("value", "3");
    await page.screenshot({ path: ".tools/mods-new.png", fullPage: true });
    await page.setViewportSize({ width: 360, height: 800 });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(360);
    await page.screenshot({
      path: ".tools/mods-new-mobile.png",
      fullPage: true,
      animations: "disabled",
    });
    await page.setViewportSize({ width: 1280, height: 800 });
    const remove = row.getByRole("button", { name: "删除" });
    await remove.click();
    await page.locator("dialog").getByText("取消").click();
    await expect(row).toBeVisible();
    await remove.click();
    await page.locator("dialog .primary").click();
    await expect(row).toHaveCount(0);
    await btn("批量删除").click();
    await expect(page.locator(".modrow")).toHaveCount(2);
    await expect(page.getByText("深海声呐 · 模拟包")).toHaveCount(0);
    await btn("全选当前结果").click();
    await btn("删除所选（2）").click();
    await expect(page.locator("dialog[open]")).toContainText("模拟艇体");
    await page.locator("dialog").getByText("取消").click();
    await expect(page.locator(".modrow")).toHaveCount(2);
    await btn("删除所选（2）").click();
    await page.locator("dialog .primary").click();
    await expect(page.locator(".modrow")).toHaveCount(1);
    await expect(page.getByText("深海声呐 · 模拟包")).toBeVisible();
    await nav("日志中心");
    for (const n of ["全船日记", "错误报告"]) {
      await btn("生成" + n).click();
      await expect(page.locator("dialog[open]")).toContainText("OpenCode");
      await page.locator("dialog").getByText("取消").click();
    }
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByText("下载全部原文").click(),
    ]);
    expect(readFileSync(await download.path(), "utf8")).toContain("1 : Diver");
    await btn("调整滚动容量").click();
    const size = page.getByLabel("日志容量上限", { exact: false });
    await expect(size).toHaveValue("50");
    await size.fill("80");
    await btn("保存策略").click();
    await expect(page.locator(".toast")).toContainText("已保存运行策略");
    await nav("日志中心");
    await expect(page.getByText(/80 MB/)).toBeVisible();
    expect(errors).toEqual([]);
  } finally {
    child.kill();
  }
});
