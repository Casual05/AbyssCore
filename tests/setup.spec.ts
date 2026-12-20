import { test, expect } from "@playwright/test";
import { spawn } from "node:child_process";
import {
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  readFileSync,
  existsSync,
  readdirSync,
} from "node:fs";
import path from "node:path";
test.use({ launchOptions: { channel: "chrome" }, ignoreHTTPSErrors: true });
test("local production setup and persistent sign-in settings", async ({
  page,
  request,
}) => {
  const home = mkdtempSync(path.resolve(".tools/setup-"));
  const base = "https://127.0.0.1:8843";
  const start = async () => {
    const child = spawn("release/AbyssCore.exe", ["-quiet", "-home", home], {
      windowsHide: true,
    });
    await expect
      .poll(async () => {
        try {
          return (await request.get(base + "/api/session")).status();
        } catch {
          return 0;
        }
      })
      .toBe(200);
    expect(child.exitCode).toBe(null);
    await page.goto(base);
    return child;
  };
  let child = await start();
  try {
    const password = "local-test-password";
    for (let n = 0; n < 2; n++)
      await page.locator("input").nth(n).fill(password);
    await page.getByText("初始化面板").click();
    await expect(page.getByText("服务端路径", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "访问与密码" }).click();
    const port = page.getByLabel("面板端口");
    await expect(port).toHaveValue("8843");
    await page.getByLabel("原密码").fill(password);
    await page.getByLabel("新密码（选填）").fill(password + "2");

    await page.getByText("保存并注销", { exact: false }).click();
    await page.locator("dialog .primary").click();
    await expect(page.getByText("管理员登录")).toBeVisible();
    await page.goto("about:blank");
    await new Promise<void>((resolve) => {
      child.once("close", () => resolve());
      child.kill();
    });
    child = await start();
    await page.getByLabel("管理员密码").fill(password + "2");
    await page.getByText("进入面板").click();
    await expect(page.getByText("实时连接")).toBeVisible();
    await expect(page.getByText("服务端路径", { exact: true })).toBeVisible();
  } finally {
    child.kill();
  }
});

test("EP install, version mismatch and restore", async ({ page, request }) => {
  test.setTimeout(240000);
  const home = mkdtempSync(path.resolve(".tools/setup-"));
  const root = path.join(home, "isolated-server");
  mkdirSync(root);
  const real = process.env.EP_LIVE_TEST_DLL;
  const original = Buffer.concat([
    readFileSync(
      real || path.join(process.env.SystemRoot!, "System32", "kernel32.dll"),
    ),
    Buffer.from("isolated-fixture"),
  ]);
  writeFileSync(path.join(root, "DedicatedServer.exe"), "inert test file");
  writeFileSync(path.join(root, "DedicatedServer.dll"), original);
  writeFileSync(
    path.join(root, "serversettings.xml"),
    '<serversettings ServerName="EP test"/>',
  );
  const child = spawn("release/AbyssCore.exe", ["-quiet", "-home", home], {
    windowsHide: true,
  });
  const base = "https://127.0.0.1:8843";
  const btn = (name: string) => page.getByRole("button", { name, exact: true });
  let checks = 0;
  let status: any;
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
    if (!real) {
      await page.routeWebSocket("**/api/live", (ws) => {
        const server = ws.connectToServer();
        server.onMessage((raw) => {
          const d = JSON.parse(raw.toString());
          if (status) d.ep = status;
          ws.send(JSON.stringify(d));
        });
      });
      await page.route("**/api/action", (route) => {
        const q = route.request().postDataJSON();
        if (!["ep.check", "ep.install", "ep.rollback"].includes(q.Op))
          return route.continue();
        expect(q.Value).toBe(root);
        if (q.Op === "ep.check") {
          const mismatch = checks++ === 0;
          status = {
            Root: root,
            Local: "1.15.40.0",
            Remote: mismatch ? "1.15.38.1" : "1.15.40.0",
            Message: mismatch ? "版本不匹配" : "版本匹配",
            Hash: "abcdef",
            Failed: mismatch,
          };
        } else if (q.Op === "ep.install") {
          expect(q.Hash).toBe(status.Hash);
          status = {
            ...status,
            Installed: true,
            Backup: "sample",
            Message: "安装完成",
          };
        } else {
          expect(q.Name).toBe(status.Backup);
          status = {
            Root: root,
            Local: status.Local,
            Message: "已恢复 EP 安装前的文件",
          };
        }
        return route.fulfill({ json: true });
      });
    }
    await page.goto(base);
    for (const i of [0, 1])
      await page.locator("input").nth(i).fill("testing-panel-ep-x64");
    await btn("初始化面板").click();
    const input = page.getByLabel("服务端根目录", { exact: true });
    await input.fill(root);
    const install = btn("一键安装 EP");
    await expect(install).toBeDisabled();
    await btn("保存路径").click();
    await expect(install).toBeEnabled();
    await install.click();
    await expect(page.locator("dialog[open]")).toContainText(root);
    await page.locator("dialog").getByText("取消").click();
    if (!real) {
      await btn("检查 EP 版本").click();
      await expect(page.locator(".ep")).toContainText("版本不匹配");
      await expect(install).toBeDisabled();
    }
    await btn("检查 EP 版本").click();
    await expect(page.locator(".ep")).toContainText("版本匹配", {
      timeout: 125000,
    });
    expect(existsSync(path.join(root, ".abyss-ep-backups"))).toBe(false);
    await page
      .locator(".ep")
      .screenshot({ path: ".tools/ep-ready.png", animations: "disabled" });
    await install.click();
    await page.locator("dialog .primary").click();
    await expect(page.locator(".ep")).toContainText("安装完成", {
      timeout: 90000,
    });
    await expect(btn("已安装当前版本")).toBeDisabled();
    if (real)
      expect(
        readFileSync(path.join(root, "DedicatedServer.dll")).equals(
          readFileSync(real),
        ),
      ).toBeTruthy();
    await page.setViewportSize({ width: 360, height: 800 });
    await page
      .locator(".ep")
      .screenshot({ path: ".tools/ep-mobile.png", animations: "disabled" });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(360);
    await btn("恢复 EP 备份").click();
    await page.locator("dialog .primary").click();
    await expect(page.locator(".ep")).toContainText("已恢复 EP 安装前的文件", {
      timeout: 10000,
    });
    expect(
      readFileSync(path.join(root, "DedicatedServer.dll")).equals(original),
    ).toBeTruthy();
    expect(readFileSync(path.join(root, "DedicatedServer.exe"), "utf8")).toBe(
      "inert test file",
    );
    expect(readFileSync(path.join(root, "serversettings.xml"), "utf8")).toBe(
      '<serversettings ServerName="EP test"/>',
    );
    expect(existsSync(path.join(root, "HttpContent"))).toBeFalsy();
  } finally {
    child.kill();
  }
});

test("campaign pairs, background backup, custom directory and restore", async ({
  page,
  request,
}) => {
  test.setTimeout(90000);
  const home = mkdtempSync(path.resolve(".tools/setup-"));
  const root = path.join(home, "demo-server");
  const dir = path.join(home, "Multiplayer");
  const backups = path.join(home, "Campaign Backups");
  mkdirSync(root);
  mkdirSync(dir);
  writeFileSync(path.join(root, "DedicatedServer.exe"), "inert placeholder");
  const put = (n: string, data: string) =>
    writeFileSync(path.join(dir, n), data);
  const get = (n: string) => readFileSync(path.join(dir, n), "utf8");
  put("261217.save", "first");
  put("261217_CharacterData.xml", "<Crew>first</Crew>");
  put(".261217.save.bk2", "native");
  put(".261217_CharacterData.xml.bk1", "native-crew");
  put("1.1 0.save", "other");
  put("1.1 0_CharacterData.xml", "<Crew>unrelated</Crew>");
  const child = spawn("release/AbyssCore.exe", ["-quiet", "-home", home], {
    windowsHide: true,
  });
  const base = "https://127.0.0.1:8843";
  const btn = (name: string) => page.getByRole("button", { name, exact: true });
  const nav = () => page.locator("nav").getByText("战役与存档").click();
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
    await page.goto(base);
    for (let i = 0; i < 2; i++)
      await page.locator("input").nth(i).fill("testing-panel-saves");
    await btn("初始化面板").click();
    await page.getByLabel("服务端根目录", { exact: true }).fill(root);
    await page.getByLabel("战役存档目录", { exact: true }).fill(dir);
    await btn("保存路径").click();
    await expect(page.locator(".toast")).toContainText("已保存服务端路径");
    await nav();
    const card = page.locator(".campaign").filter({ hasText: "261217.save" });
    await expect(card).toContainText("261217_CharacterData.xml");
    await expect(page.locator(".campaign")).toHaveCount(2);
    await expect(page.getByLabel("存档变更时自动备份")).toBeChecked();
    const keep = page.getByLabel("每个战役保留的自动备份份数");
    await expect(keep).toHaveValue("20");
    await keep.fill("0");
    await expect(btn("保存备份设置")).toBeDisabled();
    await keep.fill("2");
    await page.getByLabel("备份目录", { exact: true }).fill(backups);
    await btn("保存备份设置").click();
    await expect(page.getByText("当前目录", { exact: false })).toContainText(
      backups,
    );
    await page.goto("about:blank");
    put("261217.save", "second main");
    await page.waitForTimeout(2800);
    put("261217_CharacterData.xml", "<Crew>second</Crew>");
    const archiveDir = path.join(backups, "campaigns", "261217");
    await expect
      .poll(
        () =>
          existsSync(archiveDir)
            ? readdirSync(archiveDir).filter((n) => n.endsWith("-自动.zip"))
                .length
            : 0,
        { timeout: 17000 },
      )
      .toBe(1);
    await page.goto(base);
    await nav();
    await expect(page.locator(".archive")).toHaveCount(1);
    await expect(page.locator(".archive")).toContainText("自动备份");
    await expect(keep).toHaveValue("2");
    await keep.fill("1");
    await btn("保存备份设置").click();
    await page.locator("dialog .primary").click();
    await expect(btn("保存备份设置")).toBeDisabled();
    await card.getByRole("button", { name: "单独备份" }).click();
    await expect(page.locator(".archive")).toHaveCount(2);
    await btn("全部备份").click();
    await expect(page.locator(".archive")).toHaveCount(3);
    await page.setViewportSize({ width: 360, height: 800 });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(360);
    await card.getByRole("button", { name: /专属记录/ }).click();
    await expect(page.locator(".archive")).toHaveCount(2);
    await card.getByRole("button", { name: "删除", exact: true }).click();
    await expect(page.locator("dialog[open]")).toContainText(
      "261217_CharacterData.xml",
    );
    await page.locator("dialog").getByText("取消").click();
    expect(get("261217.save")).toBe("second main");
    await card.getByRole("button", { name: "删除", exact: true }).click();
    await page.locator("dialog .primary").click();
    await expect(card).toHaveCount(0);
    expect(existsSync(path.join(dir, "261217_CharacterData.xml"))).toBe(false);
    expect(get(".261217.save.bk2")).toBe("native");
    expect(get(".261217_CharacterData.xml.bk1")).toBe("native-crew");
    await page
      .locator(".archive")
      .filter({ hasText: "删除前备份" })
      .getByRole("button", { name: "恢复" })
      .click();
    await page.locator("dialog .primary").click();
    await expect(card).toBeVisible();
    expect(get("261217.save")).toBe("second main");
    expect(get("261217_CharacterData.xml")).toBe("<Crew>second</Crew>");
    expect(get("1.1 0.save")).toBe("other");
    await page.getByLabel("存档变更时自动备份").uncheck();
    await btn("保存备份设置").click();
    await expect(page.getByText("监测关闭", { exact: true })).toBeVisible();
    await btn("恢复默认目录").click();
    await btn("保存备份设置").click();
    await expect(page.getByText("当前目录", { exact: false })).toContainText(
      path.join(home, "data", "backups"),
    );
    await expect(page.locator(".archive")).toHaveCount(0);
    expect(readdirSync(archiveDir).length).toBeGreaterThanOrEqual(3);
    expect(errors).toEqual([]);
  } finally {
    child.kill();
  }
});
