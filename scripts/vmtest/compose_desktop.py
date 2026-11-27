#!/usr/bin/env python3
"""把虚拟机整屏截图的纯白桌面换成壁纸（虚拟机无 GPU，macOS 26 画不出壁纸）。

窗口外的像素按明暗与壁纸相乘：纯白处即壁纸，窗口投影的灰色变成壁纸上的投影，
菜单栏文字保持原样；窗口与悬浮窗内部原样保留。

Dock 保持原样（磨砂面板），避免图标被染色。

用法：compose_desktop.py <整屏截图> <壁纸> <输出图（整屏 16:9，缩放到 1600×900）>
"""
import sys

from PIL import Image, ImageChops, ImageDraw

full_path, wall_path, out_path = sys.argv[1:4]
full = Image.open(full_path).convert("RGB")
W, H = full.size

# 壁纸按"填满屏幕"居中裁切
wall = Image.open(wall_path).convert("RGB")
s = max(W / wall.width, H / wall.height)
wall = wall.resize((round(wall.width * s), round(wall.height * s)), Image.LANCZOS)
left, top = (wall.width - W) // 2, (wall.height - H) // 2
wall = wall.crop((left, top, left + W, top + H))

shadowed = ImageChops.multiply(wall, full)


def rounded_mask(box, radius, ss=4):
    """抗锯齿圆角矩形遮罩（超采样）。"""
    m = Image.new("L", (W * ss, H * ss), 0)
    x0, y0, x1, y1 = box
    ImageDraw.Draw(m).rounded_rectangle([x0 * ss, y0 * ss, x1 * ss, y1 * ss], radius * ss, fill=255)
    return m.resize((W, H), Image.LANCZOS)


def window_box():
    """按窗口内容背景色 (246,247,249) 与边框定位看板窗口。"""
    row = H // 2 - 140
    xs = [x for x in range(W) if full.getpixel((x, row)) in ((246, 247, 249), (247, 248, 250))]
    x0, x1 = xs[0] - 2, max(x for x in xs if x < xs[0] + 1400) + 2
    col = (x0 + x1) // 2
    ys = [y for y in range(H) if full.getpixel((col, y)) in ((246, 247, 249), (247, 248, 250))]
    return x0, 69 if not ys else min(ys[0], 69), x1, max(ys) + 3


def widget_box():
    """悬浮窗卡片：窗口右侧区域里比纯白暗的描边范围。"""
    reg = full.crop((1080, 40, 1600, 320)).convert("L").point(lambda v: 255 if v < 236 else 0)
    bx = reg.getbbox()
    return 1080 + bx[0], 40 + bx[1], 1080 + bx[2] - 1, 40 + bx[3] - 1


def dock_box():
    """屏幕底部比纯白暗的区域即 Dock。"""
    reg = full.crop((0, H - 140, W, H)).convert("L").point(lambda v: 255 if v < 245 else 0)
    bx = reg.getbbox()
    return bx[0], H - 140 + bx[1], bx[2] - 1, H - 140 + bx[3] - 1


# 悬浮窗默认 80% 不透明：截图时背后是白色，C = a·F + (1-a)·255；
# 换成壁纸后为 a·F + (1-a)·wall = C + (1-a)·(wall - 255)
ALPHA = 0.8
wbox = widget_box()
wmask = rounded_mask(wbox, 10)
see_through = Image.eval(ImageChops.subtract(Image.new("RGB", (W, H), (255, 255, 255)), wall), lambda v: int(v * (1 - ALPHA)))
full = Image.composite(ImageChops.subtract(full, see_through), full, wmask)

mask = rounded_mask(window_box(), 16)
mask = ImageChops.lighter(mask, wmask)
mask = ImageChops.lighter(mask, rounded_mask(dock_box(), 22))
out = Image.composite(full, shadowed, mask)

# 保留整屏（菜单栏与 Dock 完整），缩放到 1600 宽
out = out.resize((1600, round(1600 * H / W)), Image.LANCZOS)
out.save(out_path, quality=88, optimize=True, progressive=True)
print(out_path, out.size)
