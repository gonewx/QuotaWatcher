// 悬浮小窗：显示核心配额。右键 = 系统窗口菜单（GNOME 下用于置顶），双击 = 打开看板，⋯ = 应用菜单。
import { Service, events, type Data, type Item } from "./mygo";
import { formatReset, formatValue } from "./format";
import { h } from "./dom";
import { providerIcon } from "./providerIcons";

let data: Data | null = null;
const root = document.querySelector<HTMLElement>("#widget")!;

function valueItem(it: Item, now: Date) {
  const balance = it.type === "balance";
  const title = balance ? `${it.hint}\n${it.depletesAt ? `按当前速率耗尽：${formatReset(it.depletesAt, now, "both")}` : "当前没有消耗"}` : it.hint;
  return h(
    "span",
    { class: `item level-${it.level}`, title },
    h("span", { class: "item-label" }, it.label),
    h("span", { class: `val${balance ? " level-text" : ""}` }, balance ? `${formatValue(it.value)} ${it.unit}` : formatValue(it.value)),
  );
}

function item(it: Item, now: Date) {
  if (it.type === "balance" || it.type === "count") return valueItem(it, now);
  const pct = Math.max(0, Math.min(100, it.usedPercent));
  return h(
    "span",
    { class: `item level-${it.level}${it.estimated ? " est" : ""}`, title: `${it.hint}\n重置：${formatReset(it.resetsAt, now, "both")}${it.estimated ? "\n（已过重置时间，数值为推测）" : ""}` },
    h("span", { class: "item-label" }, it.label),
    h("span", { class: "bar" }, h("span", { class: "fill", style: `width:${pct}%` })),
    h("span", { class: "pct" }, `${Math.round(pct)}%`),
  );
}

function render() {
  if (!data) return;
  const now = new Date();
  root.style.setProperty("--alpha", String((data.opacity || 80) / 100));
  const nodes: (Node | null)[] = [
    h("button", { type: "button", class: "more", title: "菜单", onclick: () => Service.showWidgetMenu() }, "⋯"),
    ...(data.rows ?? []).map((r) =>
      r.key === "empty"
        ? h("div", { class: "row empty" }, "暂无数据 · 双击打开看板")
        : h(
            "div",
            { class: `row${r.stale ? " stale" : ""}` },
            providerIcon(r.provider, r.providerName),
            h("span", { class: "row-label", title: r.providerName ? `${r.providerName} · ${r.label}` : r.label }, r.label),
            h("span", { class: "items" }, ...(r.items ?? []).map((it) => item(it, now))),
          ),
    ),
    data.showHint
      ? h("div", { class: "hint" }, "📌 右键 → 置顶，让小窗保持在最上层", h("button", { type: "button", title: "不再提示", onclick: () => Service.dismissWidgetHint() }, "✕"))
      : null,
  ];
  root.replaceChildren(...nodes.filter((n): n is Node => n !== null));
}

root.addEventListener("dblclick", (e) => {
  if ((e.target as HTMLElement).closest("button")) return;
  Service.openDashboard();
});
document.addEventListener("contextmenu", (e) => {
  e.preventDefault();
  Service.widgetContextMenu(e.clientX, e.clientY);
});

events.widgetChanged.on((d) => {
  data = d;
  render();
});
data = await Service.widget();
render();
setInterval(render, 60_000);
