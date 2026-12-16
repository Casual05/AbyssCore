// Regenerate the checked-in Windows and mobile icons from the web logo.
import { chromium } from "@playwright/test";
import { readFileSync, writeFileSync } from "node:fs";

const svg = readFileSync("web/abyss.svg").toString("base64");
const sizes = [16, 20, 24, 32, 40, 48, 64, 96, 128, 256];
const directory = Buffer.alloc(6 + 16 * sizes.length);
directory.writeUInt16LE(1, 2);
directory.writeUInt16LE(sizes.length, 4);
const frames = [];
let offset = directory.length;
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage();
  await page.setContent(`<style>body{margin:0;background:transparent}img{display:block;width:100%}</style><img src="data:image/svg+xml;base64,${svg}">`);
  await page.locator("img").evaluate(img => img.decode());
  for (const size of [...sizes, 180, 512]) {
    await page.setViewportSize({ width: size, height: size });
    const png = await page.screenshot({ omitBackground: true });
    if (size === 512 || size === 180) {
      writeFileSync(size === 512 ? "docs/abyss.png" : "web/touch.png", png);
      continue;
    }
    const i = 6 + frames.length * 16;
    directory[i] = directory[i + 1] = size % 256;
    directory.writeUInt16LE(1, i + 4);
    directory.writeUInt16LE(32, i + 6);
    directory.writeUInt32LE(png.length, i + 8);
    directory.writeUInt32LE(offset, i + 12);
    frames.push(png);
    offset += png.length;
  }
  writeFileSync("web/AbyssCore.ico", Buffer.concat([directory, ...frames]));
} finally {
  await browser.close();
}
