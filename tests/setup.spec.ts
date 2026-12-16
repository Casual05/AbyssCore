import { test, expect } from "@playwright/test";
import { spawn } from "node:child_process";
import { mkdtempSync } from "node:fs";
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
