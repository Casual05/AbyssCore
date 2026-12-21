import { expect, test } from "@playwright/test";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import {
  linux,
  launcher,
  launchOptions,
  startPanel,
  stopPanel,
} from "./platform";

test.skip(!linux, "Requires Linux PTYs");
test.use({ launchOptions, ignoreHTTPSErrors: true });
test("Linux paths, PTY commands and service shutdown", async ({
  page,
  request,
}) => {
  test.setTimeout(60000);
  const home = mkdtempSync(path.resolve(".tools/linux-"));
  const root = path.join(home, "服务端 1");
  const data = path.join(home, "shared data");
  const saves = path.join(
    data,
    "Daedalic Entertainment GmbH",
    "Barotrauma",
    "Multiplayer",
  );
  mkdirSync(root);
  mkdirSync(saves, { recursive: true });
  writeFileSync(path.join(saves, "水下.save"), "isolated test");
  writeFileSync(
    path.join(root, launcher),
    [
      "#!/bin/sh",
      "test -t 0 && test -t 1 && test -t 2 || exit 94",
      'echo "$XDG_DATA_HOME" > observed',
      'echo "Diver joined the server"',
      "while read -r input; do",
      '  case "$input" in',
      "    exit) echo done > stopped; exit 0;;",
      '    clientlist) echo "1 : Diver";;',
      '    *) echo "模拟回执 · $input";;',
      "  esac",
      "done",
    ].join("\n") + "\n",
    { mode: 0o700 },
  );
  const proc = startPanel(home);
  const base = "https://127.0.0.1:8843";
  const nav = (name: string) =>
    page.locator("nav").getByText(name, { exact: true }).click();
  const click = (name: string) =>
    page.getByRole("button", { name, exact: true }).first().click();
  const command = async (value: string) => {
    const input = page.locator(".input input");
    await input.fill(value);
    await input.press("Enter");
  };
  try {
    await expect
      .poll(async () => {
        try {
          return (await (await request.get(base + "/api/session")).json())
            .platform;
        } catch {
          return "";
        }
      })
      .toBe("Linux");
    expect(proc.exitCode).toBeNull();
    await page.goto(base);
    for (const field of ["管理员密码", "确认密码"])
      await page.getByLabel(field).fill("temporary-test-password");
    await click("初始化面板");
    await expect(page.locator(".ep")).toContainText("Linux Server x64");
    await expect(page.locator(".content")).not.toContainText(".exe");
    await page.getByLabel("服务端根目录", { exact: true }).fill(root);
    await page.getByLabel("数据根目录（XDG_DATA_HOME）").fill(data);
    await click("自动识别路径");
    await expect(page.getByLabel("战役存档目录")).toHaveValue(saves);
    await page.setViewportSize({ width: 380, height: 820 });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(380);
    await page.setViewportSize({ width: 1280, height: 900 });
    await click("保存路径");
    await expect(page.locator(".toast")).toContainText("已保存服务端路径");
    await click("运行策略");
    await expect(page.locator(".content")).toContainText("systemd");
    await expect(page.getByText("开机启动面板（计划任务）")).toHaveCount(0);
    await nav("战役与存档");
    await expect(page.locator(".content")).toContainText("水下.save");
    await nav("总览");
    await click("开服");
    await expect(page.getByText("Diver joined the server")).toBeVisible();
    expect(readFileSync(path.join(root, "observed"), "utf8").trim()).toBe(data);
    await nav("实时控制台");
    await command("clientlist");
    await expect(page.locator(".output")).toContainText("1 : Diver");
    await command("say Linux 中文命令");
    await expect(page.locator(".output")).toContainText(
      "模拟回执 · say Linux 中文命令",
    );
  } finally {
    await stopPanel(proc);
  }
  expect(proc.exitCode).toBe(0);
  expect(readFileSync(path.join(root, "stopped"), "utf8").trim()).toBe("done");
});
