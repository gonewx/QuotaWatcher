// 悬浮窗行首的工具图标：各工具官方 Logo 的 SVG（取自 @lobehub/icons-static-svg，MIT 许可；
// 商标归各自所有者）。键为后端 Provider.Code()。SVG 是打包进来的本地文件，不拼接任何外部数据。
import claudecode from "./icons/claudecode.svg?raw";
import openai from "./icons/openai.svg?raw";
import antigravity from "./icons/antigravity.svg?raw";
import colab from "./icons/colab.svg?raw";

const ICONS: Record<string, string> = { CL: claudecode, CO: openai, GE: antigravity, CB: colab };

let seq = 0;

/** 返回工具图标元素；未知工具退回显示文字简称。 */
export function providerIcon(code: string, name: string): HTMLElement | null {
  if (!code) return null;
  const el = document.createElement("span");
  el.className = "row-icon";
  el.title = name || code;
  const svg = ICONS[code];
  if (svg) {
    // 同一图标会出现在多行：给内部 mask/filter/gradient 的 id 加上序号，避免页面内 id 重复；
    // 去掉 <title>，悬停提示用外层的工具名。
    const n = ++seq;
    el.innerHTML = svg.replace(/_R_0_/g, `_${n}`).replace(/<title>.*?<\/title>/, "");
  } else {
    el.classList.add("text");
    el.textContent = code;
  }
  return el;
}
