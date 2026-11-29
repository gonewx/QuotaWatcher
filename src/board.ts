import { Service, type Board, type Card, type WindowView } from "./mygo";
import { RESET_DISPLAY_CYCLE, RESET_DISPLAY_LABELS, formatAgo, formatLocal, formatReset, formatValue, type ResetDisplay } from "./format";
import { errMsg, h, toast } from "./dom";

let current: Board | null = null;
let resetMode: ResetDisplay = "both";

export function setResetMode(m: string) {
  resetMode = (RESET_DISPLAY_CYCLE as string[]).includes(m) ? (m as ResetDisplay) : "both";
}

function cycleResetMode() {
  const i = RESET_DISPLAY_CYCLE.indexOf(resetMode);
  resetMode = RESET_DISPLAY_CYCLE[(i + 1) % RESET_DISPLAY_CYCLE.length]!;
  renderBoard();
  Service.setResetDisplay(resetMode).catch((err) => toast(errMsg(err)));
}

function pinButton(rowKey: string, w: WindowView) {
  return h(
    "button",
    {
      type: "button",
      class: `pin${w.pinned ? " on" : ""}`,
      title: w.pinned ? "已显示在悬浮窗，点击移除" : "点击显示到悬浮窗",
      onclick: () => Service.setWidgetPin(rowKey, w.key, !w.pinned).catch((err) => toast(errMsg(err))),
    },
    "📌",
  );
}

export function setBoard(b: Board) {
  current = b;
  renderBoard();
}

// 余额 / 计数：数值占进度条与百分比两列；余额在时间列显示按当前速率推算的耗尽时间
function valueRow(rowKey: string, w: WindowView, now: Date) {
  const text = w.type === "balance" ? `${formatValue(w.value)} ${w.unit}${w.ratePerHour > 0 ? ` · ${formatValue(w.ratePerHour)}/小时` : ""}` : formatValue(w.value);
  const tail =
    w.type !== "balance"
      ? h("span", {})
      : w.depletesAt
        ? h(
            "button",
            { type: "button", class: "reset muted", title: `按取数时的消耗速率推算的耗尽时间：${formatLocal(w.depletesAt)}\n点击切换显示方式（当前：${RESET_DISPLAY_LABELS[resetMode]}）`, onclick: cycleResetMode },
            `耗尽 ${formatReset(w.depletesAt, now, resetMode)}`,
          )
        : h("span", { class: "reset muted", title: "当前没有消耗" }, "未在消耗");
  return h(
    "div",
    { class: `win level-${w.level}`, title: w.hint || "" },
    h("span", { class: "win-label" }, w.label),
    h("span", { class: `val${w.type === "balance" ? " level-text" : ""}` }, text),
    tail,
    pinButton(rowKey, w),
  );
}

function windowRow(rowKey: string, w: WindowView, now: Date) {
  if (w.type === "balance" || w.type === "count") return valueRow(rowKey, w, now);
  const pct = Math.max(0, Math.min(100, w.usedPercent));
  return h(
    "div",
    { class: `win level-${w.level}`, title: w.hint || "" },
    h("span", { class: "win-label" }, w.label),
    h("span", { class: "bar" }, h("span", { class: "fill", style: `width:${pct}%` })),
    // 已过重置时间：数值为推测，淡色斜体 + 悬停说明，不占额外宽度
    h(
      "span",
      { class: `pct${w.estimated ? " est" : ""}`, title: w.estimated ? "已过重置时间，推测为 0%，待下次刷新" : "" },
      `${Math.round(pct)}%`,
    ),
    h(
      "button",
      { type: "button", class: "reset muted", title: `重置时间：${formatLocal(w.resetsAt)}\n点击切换显示方式（当前：${RESET_DISPLAY_LABELS[resetMode]}）`, onclick: cycleResetMode },
      formatReset(w.resetsAt, now, resetMode),
    ),
    pinButton(rowKey, w),
  );
}

function card(c: Card, now: Date) {
  const groups = c.groups ?? [];
  const ids = (c.sources ?? []).map((s) => s.instanceId);
  const status = c.refreshing ? "刷新中…" : formatAgo(c.fetchedAt, now);
  return h(
    "article",
    { class: `card${c.stale ? " stale" : ""}${c.error ? " has-error" : ""}` },
    h(
      "header",
      {},
      h("div", { class: "title" }, h("strong", {}, c.title), c.plan ? h("span", { class: "plan" }, c.plan) : null),
      h(
        "div",
        { class: "status muted" },
        c.stale ? h("span", { class: "badge" }, "陈旧") : null,
        status,
        h("button", { type: "button", class: `icon${c.refreshing ? " spin" : ""}`, title: "刷新此项", onclick: () => Service.refresh(ids) }, "⟳"),
      ),
    ),
    ...groups.map((g) =>
      h(
        "div",
        { class: "group" },
        (g.name && (groups.length > 1 || g.name !== "Claude")) || g.custom
          ? h(
              "div",
              { class: "group-name" },
              g.name && (groups.length > 1 || g.name !== "Claude") ? g.name : "",
              g.custom
                ? h("button", { type: "button", class: "link", title: "悬浮窗中此行恢复为默认（5h + 周，或余额 + 运行时）", onclick: () => Service.resetWidgetRow(g.rowKey).catch((err) => toast(errMsg(err))) }, "悬浮窗恢复默认")
                : null,
            )
          : null,
        ...(g.windows ?? []).map((w) => windowRow(g.rowKey, w, now)),
      ),
    ),
    !groups.length && c.rawFallback ? h("pre", { class: "raw" }, c.rawFallback) : null,
    !groups.length && !c.rawFallback && !c.error ? h("p", { class: "muted" }, c.refreshing ? "正在查询…" : "暂无数据") : null,
    c.error ? h("p", { class: "error" }, "⚠ ", c.error, c.fetchedAt ? `（上次成功：${formatAgo(c.fetchedAt, now)}）` : "") : null,
    h("footer", { class: "muted small" }, "来源：", (c.sources ?? []).map((s) => `${s.name} (${s.dir})`).join("、")),
  );
}

export function renderBoard() {
  const root = document.querySelector<HTMLElement>("#tab-board")!;
  root.dataset.reset = resetMode;
  const now = new Date();
  const sections = current?.sections ?? [];
  if (!sections.length) {
    root.replaceChildren(h("p", { class: "empty muted" }, "还没有可显示的实例。到「实例管理」添加配置目录，或启用已停用的实例。"));
    return;
  }
  root.replaceChildren(
    ...sections.map((s) => h("section", { class: "provider" }, h("h2", {}, s.providerName), h("div", { class: "cards" }, ...(s.cards ?? []).map((c) => card(c, now))))),
  );
}
