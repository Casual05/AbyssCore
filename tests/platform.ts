import { spawn, type ChildProcess } from "node:child_process";
import { mkdirSync } from "node:fs";
import path from "node:path";

export const linux = process.platform === "linux";
export const launcher = linux ? "DedicatedServer" : "DedicatedServer.exe";
export const launchOptions = linux ? {} : { channel: "chrome" };
const panel = path.resolve(
  linux ? "release/linux-x64/AbyssCore" : "release/AbyssCore.exe",
);
mkdirSync(".tools", { recursive: true });

export function startPanel(home: string, demo = false) {
  const args = ["-quiet", "-home", home];
  if (demo) args.push("-demo");
  return spawn(panel, args, {
    windowsHide: true,
    env: linux
      ? {
          ...process.env,
          HOME: home,
          XDG_DATA_HOME: path.join(home, "xdg"),
          STEAMCMD_DIR: "",
        }
      : process.env,
  });
}

export async function stopPanel(child: ChildProcess) {
  if (child.exitCode !== null || child.signalCode !== null) return;
  await new Promise<void>((resolve) => {
    child.once("close", () => resolve());
    child.kill();
  });
}
