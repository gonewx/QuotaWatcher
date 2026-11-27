// 运行：TZ=Asia/Shanghai bun scripts/check-format.ts
import { formatAbsolute, formatReset } from "../src/format";

const now = new Date(2026, 10, 26, 10, 0); // 2026-11-26 周四 10:00 本地
const at = (d: number, h: number, m = 0) => new Date(2026, 10, d, h, m).toISOString();
const cases: [string, string][] = [
  [formatAbsolute(at(26, 18, 41), now), "今天 18:41"],
  [formatAbsolute(at(27, 10, 41), now), "明天 10:41"],
  [formatAbsolute(at(29, 17, 0), now), "周日 17:00"],
  [formatAbsolute(at(30, 9, 5), now), "周一 09:05"],
  [formatAbsolute(new Date(2026, 11, 3, 15, 14).toISOString(), now), "12/3 15:14"],
  [formatAbsolute(null, now), "—"],
  [formatReset(at(26, 12, 57), now, "countdown"), "2小时57分后"],
  [formatReset(at(26, 12, 57), now, "absolute"), "今天 12:57"],
  [formatReset(at(26, 12, 57), now, "both"), "2小时57分后 · 12:57"],
  [formatReset(at(29, 17, 0), now, "both"), "3天7小时后 · 周日 17:00"],
  [formatReset(null, now, "both"), "—"],
];
let bad = 0;
for (const [got, want] of cases) if (got !== want) { bad++; console.error(`✗ got "${got}" want "${want}"`); }
if (bad) process.exit(1);
console.log("ok");
