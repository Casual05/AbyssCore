import { test, expect } from "@playwright/test";
import { spawn } from "node:child_process";
import {
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  readFileSync,
  existsSync,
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
