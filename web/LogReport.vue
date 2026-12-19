<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  Activity,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  History,
  ListFilter,
  Sparkles,
  Users,
} from "lucide-vue-next";
import { duration, time, type Report } from "./api";

const props = defineProps<{ report: Report }>();
defineEmits<{ analyze: [name: string] }>();
const reports = computed(() => [
  {
    name: "全船日记",
    hint: "按时间记录船员行动、互动、伤亡与任务结果。",
    items: props.report.diary,
  },
  {
    name: "错误报告",
    hint: "合并异常和警告，列出可能原因、检查项目和验证方法。",
    items: props.report.diagnostics,
  },
]);

const kinds = ["开局", "局末", "加入", "离开", "死亡", "信息", "警告", "错误"];
const number = new Intl.NumberFormat("zh-CN");
const date = new Intl.DateTimeFormat("zh-CN", {
  month: "2-digit",
  day: "2-digit",
});
const clock = new Intl.DateTimeFormat("zh-CN", {
  timeStyle: "medium",
  hour12: false,
});
const ranked = (counts: Record<string, number>) =>
  Object.entries(counts).sort((a, b) => b[1] - a[1]);
const players = computed(() => ranked(props.report.players));
const allPlayers = ref(false);
const showBreakdown = ref(false);
const breakdown = computed(() => [
  { name: "死因", entries: ranked(props.report.causes) },
  { name: "错误", entries: ranked(props.report.faults) },
]);
const pageSize = 5;
const page = ref(1);
const pages = computed(() => Math.ceil(props.report.rounds.length / pageSize));
watch(pages, (n) => {
  page.value = Math.max(1, Math.min(page.value, n));
});
const rounds = computed(() =>
  props.report.rounds.slice((page.value - 1) * pageSize, page.value * pageSize),
);
</script>

<template>
  <div class="report">
    <section class="overview">
      <div class="bar">
        <h3><Activity />过去 24 小时</h3>
      </div>
      <dl class="counts">
        <div v-for="k in kinds" :key="k">
          <dt>{{ k }}</dt>
          <dd
            :class="{
              fault: k === '错误' && report.counts[k],
              caution: k === '警告' && report.counts[k],
              large: report.counts[k] >= 100000,
            }"
          >
            {{ number.format(report.counts[k] || 0) }}
          </dd>
        </div>
      </dl>
    </section>

    <div class="analysis">
      <section v-for="r in reports" :key="r.name">
        <div class="bar">
          <h3><Sparkles />{{ r.name }}</h3>
          <button @click="$emit('analyze', r.name)">生成{{ r.name }}</button>
        </div>
        <p>{{ r.hint }}</p>
        <small v-if="!r.items?.length"
          >尚无报告 · 分析最近 24 小时的匹配记录</small
        >
        <details v-for="(s, i) in r.items" :key="s" :open="i === 0">
          <summary class="bar">{{ s.split("\n")[0] }}<ChevronDown /></summary>
          <pre>{{ s.slice(s.indexOf("\n") + 1) }}</pre>
        </details>
      </section>
    </div>
    <div class="sample">
      <span>最近 1 万条日志</span>
      <span>死亡含生物，重复记录可能影响统计</span>
    </div>
    <div class="activity">
      <section class="players">
        <div class="bar">
          <h3><Users />玩家加入排行</h3>
          <button
            v-if="players.length > 5"
            class="quiet"
            :aria-expanded="allPlayers"
            @click="allPlayers = !allPlayers"
          >
            {{ allPlayers ? "收起" : "全部 " + players.length + " 人"
            }}<ChevronDown />
          </button>
          <small v-else>共 {{ players.length }} 人</small>
        </div>
        <p v-if="!players.length">暂无玩家加入记录</p>
        <ol v-else>
          <li
            v-for="([name, count], i) in players.slice(
              0,
              allPlayers ? players.length : 5,
            )"
            :key="name"
          >
            <small>{{ String(i + 1).padStart(2, "0") }}</small>
            <span>{{ name }}</span>
            <div class="meter" aria-hidden="true">
              <div
                :style="{ width: (count / players[0][1]) * 100 + '%' }"
              ></div>
            </div>
            <b>{{ count }} <small>次</small></b>
          </li>
        </ol>
      </section>

      <section class="rounds">
        <div class="bar">
          <h3><History />最近局次</h3>
          <small>共 {{ report.rounds.length }} 局</small>
        </div>
        <p v-if="!rounds.length">暂无开局记录</p>
        <template v-else>
          <div class="columns labels">
            <span>开局时间</span><span>时长</span><span>加入</span>
            <span>死亡</span><span>错误</span
            ><span title="观测在线人数峰值">峰值</span>
          </div>
          <details v-for="r in rounds" :key="r.id">
            <summary class="columns">
              <time :title="time(r.start)">
                <small>{{ date.format(r.start * 1000) }}</small>
                {{ clock.format(r.start * 1000) }}
              </time>
              <span
                v-if="r.end == null"
                class="caution"
                title="未结束或缺少局末记录"
                >未记录</span
              >
              <span v-else>{{
                r.end === r.start ? "0 秒" : duration(r.end - r.start)
              }}</span>
              <span>{{ r.joins }}</span><span>{{ r.death }}</span>
              <span :class="{ fault: r.errors }">{{ r.errors }}</span>
              <span>{{ r.peak }}</span><ChevronDown />
            </summary>
            <small v-if="r.end == null" class="note"
              >本局尚未结束或缺少局末记录。</small
            >
            <pre>{{ r.notes.join("\n") || "本局没有记录到其他事件" }}</pre>
          </details>
          <div v-if="pages > 1" class="pager">
            <button
              aria-label="上一页局次"
              :disabled="page === 1"
              @click="page--"
            >
              <ChevronLeft />
            </button>
            <span aria-live="polite">{{ page }} / {{ pages }}</span>
            <button
              aria-label="下一页局次"
              :disabled="page === pages"
              @click="page++"
            >
              <ChevronRight />
            </button>
          </div>
        </template>
      </section>
    </div>
    <section class="more">
      <details
        @toggle="showBreakdown = ($event.target as HTMLDetailsElement).open"
      >
        <summary class="bar">
          <h3><ListFilter />死因与错误汇总</h3>
          <ChevronDown />
        </summary>
        <template v-if="showBreakdown">
          <div v-for="part in breakdown" :key="part.name" class="breakdown">
            <b>{{ part.name }}</b>
            <p v-if="!part.entries.length">暂无记录</p>
            <div v-for="[label, n] in part.entries" :key="label">
              <span>{{ label }}</span><b>{{ n }} 次</b>
            </div>
          </div>
        </template>
      </details>
      <details v-if="report.ai?.length">
        <summary class="bar">
          <h3><Sparkles />AI 报告</h3>
          <ChevronDown />
        </summary>
        <small>旧版混合报告</small>
        <details v-for="(s, i) in report.ai" :key="i">
          <summary class="bar">{{ s.split("\n")[0] }}<ChevronDown /></summary>
          <pre>{{ s.slice(s.indexOf("\n") + 1) }}</pre>
        </details>
      </details>
    </section>
  </div>
</template>

<style scoped>
.analysis {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 325px), 1fr));
  gap: var(--gap);
  align-items: start;
}
.analysis summary {
  padding: 10px 0;
}
.analysis pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-family: inherit;
}
.report,
.activity {
  display: grid;
  gap: var(--gap);
  grid-template-columns: minmax(0, 1fr);
  font-variant-numeric: tabular-nums;
}
section {
  padding: clamp(16px, 1.65vw, 24px);
}
.bar {
  gap: 6px;
}
.bar button {
  gap: 6px;
  padding: 7px 11px;
  font-size: 13px;
}
.bar button svg,
.columns svg {
  width: 15px;
  height: 15px;
}
.counts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  text-align: center;
  margin: 14px 0 0;
  background: var(--base);
  border-radius: 10px;
  padding: 13px 0;
  row-gap: 20px;
}
.counts > div:not(:nth-child(4n + 1)) {
  border-left: 1px solid var(--edge);
}
dt {
  color: var(--fg-medium);
  font-size: 13px;
}
dd {
  margin: 4px 0 0;
  line-height: 1.2;
  font-weight: 600;
  font-size: clamp(18px, 2vw, 26px);
  overflow-wrap: anywhere;
}
.large {
  font-size: clamp(13px, 1.35vw, 18px);
}
.fault {
  color: var(--color-pink);
}
.caution {
  color: var(--color-amber);
}
.sample,
.breakdown > div {
  display: flex;
  justify-content: space-between;
  gap: 4px 12px;
}
.sample {
  flex-wrap: wrap;
  color: var(--muted);
  font-size: 12px;
  padding: 0 3px;
  margin-top: 4px;
}
.sample span:first-child {
  color: var(--fg);
  font-weight: 600;
}
.players .bar button {
  padding: 2px 0 2px 8px;
  color: var(--mint);
}
ol {
  margin: 12px 0 -6px;
  list-style: none;
  padding: 0;
  max-height: 50vh;
  overflow-y: auto;
}
li {
  display: grid;
  grid-template-columns: minmax(2ch, max-content) minmax(0, 1fr) 21% minmax(
      42px,
      auto
    );
  align-items: center;
  gap: 10px;
  padding: 8px 0;
  overflow-wrap: anywhere;
}
li b {
  text-align: right;
  white-space: nowrap;
}
li small {
  font-weight: 400;
}
.meter {
  height: 5px;
  background: var(--edge-strong);
  border-radius: 3px;
}
.meter div {
  height: 100%;
  border-radius: inherit;
  background: var(--primary);
}
li:first-child > small {
  color: var(--mint);
}
.columns {
  display: grid;
  grid-template-columns: 1.9fr 1.9fr repeat(4, 1fr) 16px;
  text-align: center;
  align-items: center;
  min-height: 46px;
  font-size: 13px;
}
.columns > :first-child {
  text-align: left;
}
.labels {
  margin-top: 10px;
  min-height: 34px;
  font-size: 12px;
  color: var(--muted);
}
.columns time {
  color: var(--fg);
}
.columns time small {
  display: block;
}
.rounds details,
.more details + details {
  border-top: 1px solid var(--edge);
}
summary {
  list-style: none;
}
summary::-webkit-details-marker {
  display: none;
}
summary > svg {
  color: var(--muted);
}
details[open] > summary > svg,
[aria-expanded="true"] svg {
  transform: rotate(180deg);
}
summary:hover,
details[open] > summary > svg {
  color: var(--mint);
}
pre {
  font:
    13px/1.8 Consolas,
    "Microsoft YaHei",
    monospace;
  padding: 12px;
  background: var(--base);
  border-radius: 8px;
  margin: 0 0 12px;
  max-height: 50vh;
  overflow-y: auto;
}
.note {
  display: block;
  margin-bottom: 8px;
}
.pager {
  display: flex;
  justify-content: center;
  align-items: center;
  margin-top: 14px;
  gap: 14px;
  color: var(--fg-medium);
  font-size: 13px;
}
.pager button {
  padding: 8px 12px;
}
.more {
  padding-block: 0;
}
.more summary {
  padding: 16px 0;
}
.breakdown {
  padding-bottom: 16px;
  max-height: 50vh;
  overflow-y: auto;
}
.breakdown > div {
  margin-top: 8px;
  color: var(--fg);
}
.breakdown b {
  flex: none;
}
@media (min-width: 660px) {
  .counts {
    grid-template-columns: repeat(8, minmax(0, 1fr));
    padding: 18px 0;
  }
  .counts > div:nth-child(5) {
    border-left: 1px solid var(--edge);
  }
}
@media (min-width: 1080px) {
  .activity {
    grid-template-columns: minmax(300px, 2fr) minmax(0, 3fr);
    align-items: start;
  }
  li {
    padding-block: 13px;
  }
}
@media (max-width: 480px) {
  h3 {
    font-size: 15px;
    gap: 7px;
  }
  .columns {
    font-size: 12px;
    grid-template-columns: 60px 58px repeat(4, minmax(0, 1fr)) 14px;
  }
  .columns > span {
    overflow-wrap: anywhere;
  }
  li {
    font-size: 13px;
    gap: 7px;
  }
}
</style>
