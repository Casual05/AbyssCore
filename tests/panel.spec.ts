import { test, expect } from "@playwright/test";
import { spawn } from "node:child_process";
import { mkdtempSync } from "node:fs";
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
    await expect(page.locator(".groups button")).toHaveCount(11);
    await page.getByText("战役设置", { exact: false }).first().click();
    if (await page.locator(".toast").count())
      await page.locator(".toast").click();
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
