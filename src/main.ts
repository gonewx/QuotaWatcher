import { Service, events } from "./mygo";
import { renderBoard, setBoard, setResetMode } from "./board";
import { renderInstances } from "./instances";
import { renderSettings } from "./settings";
import { errMsg, toast } from "./dom";

type Tab = "board" | "instances" | "settings";
let tab: Tab = "board";

function show(next: Tab) {
  tab = next;
  for (const b of document.querySelectorAll<HTMLButtonElement>(".tabs button")) b.classList.toggle("active", b.dataset.tab === next);
  for (const id of ["board", "instances", "settings"] as const) document.querySelector<HTMLElement>(`#tab-${id}`)!.hidden = id !== next;
  const render = next === "instances" ? renderInstances : next === "settings" ? renderSettings : async () => renderBoard();
  render().catch((err) => toast(errMsg(err)));
}

for (const b of document.querySelectorAll<HTMLButtonElement>(".tabs button")) b.addEventListener("click", () => show(b.dataset.tab as Tab));
document.querySelector("#refresh-all")!.addEventListener("click", () => Service.refresh([]));

events.boardChanged.on((b) => {
  setBoard(b);
  // 用户正在实例管理页输入或操作时不重绘，避免清空输入
  const inst = document.querySelector<HTMLElement>("#tab-instances")!;
  if (tab === "instances" && !inst.contains(document.activeElement)) renderInstances().catch(() => {});
});
setResetMode((await Service.settings()).resetDisplay);
setBoard(await Service.board());
setInterval(renderBoard, 60_000); // 倒计时本地重绘
