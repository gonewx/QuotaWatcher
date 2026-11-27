import { Service, type Settings } from "./mygo";
import { INTERVAL_OPTIONS, RESET_DISPLAY_CYCLE, RESET_DISPLAY_LABELS } from "./format";
import { setResetMode } from "./board";
import { errMsg, h, toast } from "./dom";

export async function renderSettings() {
  const root = document.querySelector<HTMLElement>("#tab-settings")!;
  const [set, providers, gnome, version] = await Promise.all([
    Service.settings(),
    Service.providers(),
    Service.isGnomeWayland(),
    Service.version().catch(() => ""),
  ]);
  const interval = h("select", {}, ...INTERVAL_OPTIONS.map(([v, l]) => h("option", { value: String(v), selected: v === set.intervalMin }, l)));
  const warn = h("input", { type: "number", min: 0, max: 100, value: set.warnPercent });
  const crit = h("input", { type: "number", min: 0, max: 100, value: set.critPercent });
  const openAtLogin = h("input", { type: "checkbox", checked: set.openAtLogin });
  const keepInTray = h("input", { type: "checkbox", checked: set.keepInTray });
  const widgetOn = h("input", { type: "checkbox", checked: set.widgetEnabled });
  const opacityOut = h("span", { class: "muted" }, `${set.widgetOpacity}%`);
  const opacity = h("input", { type: "range", min: 40, max: 100, step: 5, value: set.widgetOpacity, class: "grow" });
  // 拖动即实时生效（悬浮窗立刻跟着变），无需点保存
  let opacityTimer: number | undefined;
  opacity.addEventListener("input", () => {
    opacityOut.textContent = `${opacity.value}%`;
    clearTimeout(opacityTimer);
    opacityTimer = window.setTimeout(() => {
      set.widgetOpacity = Number(opacity.value);
      Service.setWidgetOpacity(set.widgetOpacity).catch((err) => toast(errMsg(err)));
    }, 120);
  });
  const resetDisplay = h("select", {}, ...RESET_DISPLAY_CYCLE.map((m) => h("option", { value: m, selected: m === set.resetDisplay }, RESET_DISPLAY_LABELS[m])));
  // 这两项即改即生效，无需点保存
  widgetOn.addEventListener("change", () => {
    set.widgetEnabled = widgetOn.checked;
    Service.setWidgetVisible(widgetOn.checked).catch((err) => {
      widgetOn.checked = !widgetOn.checked;
      set.widgetEnabled = widgetOn.checked;
      toast(errMsg(err));
    });
  });
  resetDisplay.addEventListener("change", () => {
    set.resetDisplay = resetDisplay.value;
    setResetMode(resetDisplay.value);
    Service.setResetDisplay(resetDisplay.value).catch((err) => toast(errMsg(err)));
  });
  const bins = (providers ?? []).map((p) => ({ p, input: h("input", { value: set.binaries?.[p.id] ?? "", placeholder: `留空自动查找 ${p.binaryName}`, class: "grow" }) }));

  const form = h(
    "form",
    { class: "settings" },
    h("label", {}, h("span", {}, "全局刷新间隔"), interval),
    h("label", {}, h("span", {}, "警告阈值（已用 %）"), warn),
    h("label", {}, h("span", {}, "严重阈值（已用 %）"), crit),
    ...bins.map(({ p, input }) => h("label", {}, h("span", {}, `${p.name} 可执行文件`), input)),
    h("label", {}, h("span", {}, "重置时间显示"), resetDisplay),
    h("label", { class: "check" }, widgetOn, h("span", {}, "显示悬浮窗")),
    h("label", {}, h("span", {}, "悬浮窗不透明度"), h("span", { class: "row" }, opacity, opacityOut)),
    gnome ? h("p", { class: "muted small" }, "GNOME 下应用无法自行置顶：在悬浮窗上右键 → 勾选「置顶」即可。") : null,
    h("label", { class: "check" }, openAtLogin, h("span", {}, "开机自启")),
    h("label", { class: "check" }, keepInTray, h("span", {}, "关闭窗口时驻留托盘")),
    h("button", { type: "submit", class: "primary" }, "保存"),
  );
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    // 以最新设置为底，只覆盖本页编辑的字段：页面打开期间托盘、⋯ 菜单、📌、看板时间切换等可能已改动其他设置
    const latest = await Service.settings();
    const next: Settings = {
      ...latest,
      // 这几项在别处也能改：本页没动过就保留最新值
      widgetEnabled: widgetOn.checked !== set.widgetEnabled ? widgetOn.checked : latest.widgetEnabled,
      widgetOpacity: Number(opacity.value) !== set.widgetOpacity ? Number(opacity.value) : latest.widgetOpacity,
      resetDisplay: resetDisplay.value !== set.resetDisplay ? resetDisplay.value : latest.resetDisplay,
      intervalMin: Number(interval.value),
      warnPercent: Number(warn.value),
      critPercent: Number(crit.value),
      binaries: Object.fromEntries(bins.filter((b) => b.input.value.trim()).map((b) => [b.p.id, b.input.value.trim()])),
      openAtLogin: openAtLogin.checked,
      keepInTray: keepInTray.checked,
    };
    try {
      await Service.saveSettings(next);
      setResetMode(next.resetDisplay);
      toast("已保存");
    } catch (err) {
      toast(errMsg(err));
    }
  });
  // 关于：显示实际运行的版本，便于确认是否已更新
  const checkUpdate = h("button", { type: "button" }, "检查更新…");
  checkUpdate.addEventListener("click", () => Service.checkForUpdates().catch((err) => toast(errMsg(err))));
  const about = h(
    "div",
    { class: "about" },
    h("span", {}, "版本"),
    h("span", {}, version ? `QuotaWatcher v${version}` : "QuotaWatcher 开发版"),
    checkUpdate,
  );
  root.replaceChildren(form, about);
}
