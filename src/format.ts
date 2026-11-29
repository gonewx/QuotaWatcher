// 时间显示工具。

const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

/** 距重置的倒计时，如 "2小时57分后"、"3天后"。 */
export function formatCountdown(resetsAt: string | null, now: Date): string {
  if (!resetsAt) return "—";
  const ms = new Date(resetsAt).getTime() - now.getTime();
  if (ms <= 0) return "即将重置";
  if (ms < HOUR) return `${Math.max(1, Math.floor(ms / MIN))}分后`;
  if (ms < DAY) {
    const h = Math.floor(ms / HOUR);
    const m = Math.floor((ms % HOUR) / MIN);
    return m ? `${h}小时${m}分后` : `${h}小时后`;
  }
  const d = Math.floor(ms / DAY);
  const h = Math.floor((ms % DAY) / HOUR);
  return h ? `${d}天${h}小时后` : `${d}天后`;
}

/** 距今多久，如 "刚刚"、"3 分钟前"。 */
export function formatAgo(t: string | null, now: Date): string {
  if (!t) return "从未";
  const ms = now.getTime() - new Date(t).getTime();
  if (ms < MIN) return "刚刚";
  if (ms < HOUR) return `${Math.floor(ms / MIN)} 分钟前`;
  if (ms < DAY) return `${Math.floor(ms / HOUR)} 小时前`;
  return `${Math.floor(ms / DAY)} 天前`;
}

/** 重置的本地时间，用于悬停提示。 */
export function formatLocal(t: string | null): string {
  return t ? new Date(t).toLocaleString() : "未知";
}

export const INTERVAL_OPTIONS: [number, string][] = [
  [0, "仅手动"],
  [5, "5 分钟"],
  [10, "10 分钟"],
  [15, "15 分钟"],
  [30, "30 分钟"],
  [60, "1 小时"],
  [120, "2 小时"],
];

const WEEKDAYS = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
const pad = (n: number) => String(n).padStart(2, "0");
const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();

/** 重置的具体本地时间："今天 18:41" / "明天 10:41" / "周日 17:00"（7 天内）/ "12/3 15:14"。 */
export function formatAbsolute(t: string | null, now: Date): string {
  if (!t) return "—";
  const d = new Date(t);
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const days = Math.round((startOfDay(d) - startOfDay(now)) / DAY);
  if (days === 0) return `今天 ${hm}`;
  if (days === 1) return `明天 ${hm}`;
  if (days > 1 && days < 7) return `${WEEKDAYS[d.getDay()]} ${hm}`;
  return `${d.getMonth() + 1}/${d.getDate()} ${hm}`;
}

/** 数值至多保留一位小数，如 "194.6"、"10"。 */
export function formatValue(v: number): string {
  return String(Math.round(v * 10) / 10);
}

export type ResetDisplay = "countdown" | "absolute" | "both";
export const RESET_DISPLAY_CYCLE: ResetDisplay[] = ["both", "countdown", "absolute"];
export const RESET_DISPLAY_LABELS: Record<ResetDisplay, string> = { both: "倒计时 + 具体时间", countdown: "倒计时", absolute: "具体时间" };

/** 按显示方式组合重置时间；both 时今天的具体时间省略"今天"。 */
export function formatReset(t: string | null, now: Date, mode: string): string {
  if (!t) return "—";
  if (mode === "countdown") return formatCountdown(t, now);
  const abs = formatAbsolute(t, now);
  if (mode === "absolute") return abs;
  return `${formatCountdown(t, now)} · ${abs.replace(/^今天 /, "")}`;
}
