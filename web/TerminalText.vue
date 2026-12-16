<script setup lang="ts">
import { computed, type CSSProperties } from "vue";
const props = defineProps<{ entry: { Msg: string; ANSI?: string } }>();
const palette = [
  "#15191f",
  "#d95555",
  "#42b774",
  "#d9aa38",
  "#5785df",
  "#af68cf",
  "#3cbabc",
  "#d2d8de",
  "#8591a1",
  "#ff7676",
  "#76eaa4",
  "#ffe37a",
  "#87afff",
  "#e49aff",
  "#66f1f3",
  "#ffffff",
];
function color(n: number) {
  if (!(n >= 0 && n < 256)) return undefined;
  if (n < 16) return palette[n];
  if (n >= 232) {
    let v = 8 + (n - 232) * 10;
    return "rgb(" + [v, v, v].join(",") + ")";
  }
  const v = n - 16;
  return (
    "rgb(" +
    [Math.floor(v / 36), Math.floor(v / 6) % 6, v % 6]
      .map((i) => (i ? 55 + 40 * i : 0))
      .join(",") +
    ")"
  );
}
const parts = computed(() => {
  const raw = props.entry.ANSI || "";
  const out: { text: string; style: CSSProperties }[] = [];
  let style: CSSProperties = {},
    last = 0;
  for (const match of raw.matchAll(/\x1b\[([\d;]*)m/g)) {
    if (match.index > last)
      out.push({ text: raw.slice(last, match.index), style: { ...style } });
    last = match.index + match[0].length;
    const codes = match[1].split(";").map(Number);
    for (let i = 0; i < codes.length; i++) {
      const n = codes[i];
      if (n === 0) style = {};
      else if (n === 1 || n === 22)
        style.fontWeight = n === 1 ? "bold" : undefined;
      else if (n === 4 || n === 24)
        style.textDecoration = n === 4 ? "underline" : undefined;
      else if (n === 3 || n === 23)
        style.fontStyle = n === 3 ? "italic" : undefined;
      else if (n === 39) delete style.color;
      else if (n === 49) delete style.backgroundColor;
      else if (n === 38 || n === 48) {
        const k = n === 38 ? "color" : "backgroundColor";
        const mode = codes[++i];
        if (mode === 5) style[k] = color(codes[++i]);
        if (mode === 2 && i + 3 < codes.length) {
          const rgb = codes.slice(i + 1, i + 4);
          i += 3;
          if (rgb.every((v) => v <= 255))
            style[k] = "rgb(" + rgb.join(",") + ")";
        }
      } else if ((n >= 30 && n <= 37) || (n >= 90 && n <= 97))
        style.color = color(n < 90 ? n - 30 : n - 82);
      else if ((n >= 40 && n <= 47) || (n >= 100 && n <= 107))
        style.backgroundColor = color(n < 100 ? n - 40 : n - 92);
    }
  }
  if (raw.length > last) out.push({ text: raw.slice(last), style });
  return out;
});
</script>
<template>
  <span class="terminal-text"
    ><template v-if="entry.ANSI"
      ><span v-for="(p, i) in parts" :key="i" :style="p.style">{{
        p.text
      }}</span></template
    ><template v-else>{{ entry.Msg }}</template></span
  >
</template>
<style scoped>
.terminal-text {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  min-width: 0;
}
</style>
