import { Service, type InstanceView, type ProviderInfo } from "./mygo";
import { INTERVAL_OPTIONS, formatAgo } from "./format";
import { errMsg, h, toast } from "./dom";

let providers: ProviderInfo[] = [];

async function act(fn: () => Promise<unknown>) {
  try {
    await fn();
    await renderInstances();
  } catch (err) {
    toast(errMsg(err));
  }
}

function intervalSelect(inst: InstanceView) {
  const sel = h("select", { onchange: (e: Event) => act(() => Service.setInstanceInterval(inst.id, Number((e.target as HTMLSelectElement).value))) });
  for (const [v, label] of [[-1, "跟随全局"] as [number, string], ...INTERVAL_OPTIONS]) {
    sel.append(h("option", { value: String(v), selected: v === inst.intervalMin }, label));
  }
  return sel;
}

function row(inst: InstanceView) {
  const nameInput = h("input", { value: inst.name, class: "name-input", title: "回车保存" });
  nameInput.addEventListener("change", () => act(() => Service.renameInstance(inst.id, nameInput.value.trim())));
  return h(
    "tr",
    { class: inst.disabled ? "disabled" : "" },
    h("td", {}, inst.providerName),
    h("td", {}, nameInput, inst.isDefault ? h("span", { class: "badge" }, "默认") : null),
    h("td", { class: "path" }, inst.dir),
    h("td", {}, inst.accountEmail || h("span", { class: "muted" }, "未识别"), inst.accountPlan ? ` · ${inst.accountPlan}` : ""),
    h("td", {}, intervalSelect(inst)),
    h("td", {}, inst.refreshing ? "刷新中…" : formatAgo(inst.fetchedAt, new Date()), inst.lastError ? h("div", { class: "error small" }, inst.lastError) : null),
    h(
      "td",
      { class: "actions" },
      h("button", { type: "button", onclick: () => act(async () => Service.refresh([inst.id])) }, "刷新"),
      h("button", { type: "button", onclick: () => act(() => Service.setInstanceEnabled(inst.id, inst.disabled)) }, inst.disabled ? "启用" : "停用"),
      inst.isDefault
        ? null
        : h("button", { type: "button", class: "danger", onclick: () => confirm(`删除实例「${inst.name}」？（不会改动该目录）`) && act(() => Service.removeInstance(inst.id)) }, "删除"),
    ),
  );
}

function addForm() {
  const prov = h("select", {}, ...providers.map((p) => h("option", { value: p.id }, p.name)));
  const dir = h("input", { placeholder: "配置目录路径，如 ~/.claude-pro 或 %USERPROFILE%\\.claude-pro", class: "grow" });
  const name = h("input", { placeholder: "显示名（可选）" });
  const form = h(
    "form",
    { class: "add-form" },
    prov,
    dir,
    name,
    h("button", { type: "submit", class: "primary" }, "添加目录"),
  );
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    if (!dir.value.trim()) return toast("请填写目录路径");
    act(() => Service.addInstance(prov.value, dir.value.trim(), name.value.trim()));
  });
  return form;
}

export async function renderInstances() {
  const root = document.querySelector<HTMLElement>("#tab-instances")!;
  if (!providers.length) providers = (await Service.providers()) ?? [];
  const list = (await Service.instances()) ?? [];
  root.replaceChildren(
    h(
      "table",
      { class: "instances" },
      h("thead", {}, h("tr", {}, ...["提供商", "名称", "目录", "账号", "刷新间隔", "最后刷新", ""].map((t) => h("th", {}, t)))),
      h("tbody", {}, ...list.map(row)),
    ),
    addForm(),
    h(
      "p",
      { class: "muted small" },
      "说明：应用通过运行官方 CLI 的用量命令（claude /usage、agy /quota、colab usage 等）获取数据，不读取任何 token，也不修改你的配置文件。Antigravity CLI 与 Colab CLI 的登录与目录无关，只支持默认位置。",
    ),
  );
}
