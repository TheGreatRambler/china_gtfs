"""Render Beijing fare matrices (fare1.csv .. fare4.csv) as one SVG.

Each panel is a station-to-station fare heatmap with station names and line colors
on both axes, the routes the fare group applies to, and a map of the network with the
group's lines highlighted.

Usage:
    python3 -I scripts/render_beijing_fares.py build/20260629 build/beijing.20261029.gtfs.zip out.svg

Arguments:
    1. directory with the MetroMan Beijing payload (fare.csv, fare1-4.csv, station.csv,
       line.csv, uno.csv, path_latlng.csv, path_rail.csv)
    2. the Beijing GTFS zip (stops.txt supplies English station names and coordinates)
    3. output SVG path
"""
import csv
import base64
import io
import math
import struct
import zlib
import os
import sys
import textwrap
import zipfile
from xml.sax.saxutils import escape

DATA = sys.argv[1]          # build/20260629 directory
GTFS_ZIP = sys.argv[2]      # beijing GTFS zip (for English stop names)
OUT = sys.argv[3]           # output SVG path

BG = "#ffffff"
GRAY = "#9ca3af"
RAMP = ["#f7fbff", "#c6dbef", "#6baed6", "#2171b5", "#08306b"]


def ramp(t):
    """Interpolate the color ramp for t in [0, 1]."""
    t = max(0.0, min(1.0, t))
    seg = t * (len(RAMP) - 1)
    i = min(int(seg), len(RAMP) - 2)
    f = seg - i
    a, b = RAMP[i], RAMP[i + 1]
    ca = [int(a[k:k + 2], 16) for k in (1, 3, 5)]
    cb = [int(b[k:k + 2], 16) for k in (1, 3, 5)]
    c = [round(x + (y - x) * f) for x, y in zip(ca, cb)]
    return "#%02x%02x%02x" % tuple(c)


# --- names and colors -------------------------------------------------------
stop_xy = {}
names = {}
with zipfile.ZipFile(GTFS_ZIP) as z:
    for row in csv.DictReader(io.TextIOWrapper(z.open("stops.txt"), encoding="utf-8-sig")):
        names[row["stop_id"]] = row["stop_name"]
        stop_xy[row["stop_id"]] = (float(row["stop_lat"]), float(row["stop_lon"]))

station_codes = [r[0] for r in csv.reader(open(os.path.join(DATA, "station.csv"), encoding="utf-8"))]

line_color = {}
for raw in open(os.path.join(DATA, "uno.csv"), encoding="utf-8"):
    parts = raw.strip().split("<,>")   # uno.csv uses <,> as its separator
    if len(parts) > 1 and parts[-1].startswith("#"):
        line_color[parts[0]] = parts[-1]

uno_name = {}
for raw in open(os.path.join(DATA, "uno.csv"), encoding="utf-8"):
    parts = raw.strip().split("<,>")
    if len(parts) > 2:
        uno_name[parts[0]] = parts[2]


def route_label(code):
    """'BJMW01A' -> 'Line 1: To Universal Resort' (line name from uno.csv)."""
    line = "BJML" + code[4:-1] if code.startswith("BJMW") else None
    line_name = uno_name.get(line, "")
    route_name = uno_name.get(code, code)
    return f"{line_name}: {route_name}" if line_name else route_name

line_members = {}   # station index -> first line code it belongs to
station_all_lines = {}   # station index -> every line code it belongs to
for r in csv.reader(open(os.path.join(DATA, "line.csv"), encoding="utf-8")):
    if not r:
        continue
    for idx in r[1:]:
        if idx != "":
            line_members.setdefault(int(idx), r[0])
            station_all_lines.setdefault(int(idx), []).append(r[0])


def station_color(code):
    try:
        idx = station_codes.index(code)
    except ValueError:
        return GRAY
    line = line_members.get(idx)
    return line_color.get(line) or GRAY


# --- fare groups -----------------------------------------------------------
fare_rows = list(csv.reader(open(os.path.join(DATA, "fare.csv"), encoding="utf-8")))
matrix_panels = []
for row in fare_rows:
    matrix_file = row[3] if len(row) > 3 else ""
    if not matrix_file:
        continue
    routes = row[1].split("|")
    codes = row[4].split("|")
    matrix = [[int(v) for v in line] for line in csv.reader(open(os.path.join(DATA, matrix_file), encoding="utf-8")) if line]
    assert len(matrix) == len(codes) == len(matrix[0]), (matrix_file, len(matrix), len(codes))
    matrix_panels.append((matrix_file, routes, codes, matrix))

# Distinct color per fare value, shared by all panels so the same price always looks the same
PALETTE = ["#dddddd", "#1f77b4", "#ff7f0e", "#2ca02c", "#d62728", "#9467bd", "#8c564b", "#e377c2",
           "#7f7f7f", "#bcbd22", "#17becf", "#393b79", "#ad494a", "#637939"]
all_values = sorted({v for *_, m in matrix_panels for row in m for v in row})
value_color = {v: PALETTE[i % len(PALETTE)] for i, v in enumerate(all_values)}

# Line-color legend: every line that appears in the axis bars, across all panels
LEG_COLS, LEG_ITEM_W, LEG_ROW_H = 1, 230, 20
LEG_W = 190   # width of the line legend column
legend_items = {}   # line code (or "_none") -> (color, display name)
for _, _, codes, _ in matrix_panels:
    for code in codes:
        idx = station_codes.index(code) if code in station_codes else None
        line = line_members.get(idx) if idx is not None else None
        key = line or "_none"
        if key not in legend_items:
            name = uno_name.get(line, line) if line else "No line (unassigned)"
            legend_items[key] = (station_color(code), name)
legend_keys = sorted(legend_items, key=lambda k: (k == "_none", k))
legend_rows = -(-len(legend_keys) // LEG_COLS)
legend_y_start = 64

# --- map: track segments (GCJ-02 -> WGS-84, as the repo does) and station positions ---
MAP_W = 640
FAINT = "#ececec"


def gcj_to_wgs(lat, lng):
    """Inverse GCJ-02 offset, same formulas as common/coordinates.go GCJ02ToWGS84."""
    a, ee, pi = 6378245.0, 0.00669342162296594323, math.pi
    x, y = lng - 105.0, lat - 35.0
    tlat = (-100 + 2 * x + 3 * y + 0.2 * y * y + 0.1 * x * y + 0.2 * math.sqrt(abs(x))
            + (20 * math.sin(6 * x * pi) + 20 * math.sin(2 * x * pi)) * 2 / 3
            + (20 * math.sin(y * pi) + 40 * math.sin(y / 3 * pi)) * 2 / 3
            + (160 * math.sin(y / 12 * pi) + 320 * math.sin(y * pi / 30)) * 2 / 3)
    tlng = (300 + x + 2 * y + 0.1 * x * x + 0.1 * x * y + 0.1 * math.sqrt(abs(x))
            + (20 * math.sin(6 * x * pi) + 20 * math.sin(2 * x * pi)) * 2 / 3
            + (20 * math.sin(x * pi) + 40 * math.sin(x / 3 * pi)) * 2 / 3
            + (150 * math.sin(x / 12 * pi) + 300 * math.sin(x / 30 * pi)) * 2 / 3)
    rad = lat / 180 * pi
    magic = 1 - ee * math.sin(rad) ** 2
    sm = math.sqrt(magic)
    dlat = tlat * 180 / ((a * (1 - ee)) / (magic * sm) * pi)
    dlng = tlng * 180 / (a / sm * math.cos(rad) * pi)
    return lat - dlat, lng - dlng


path_wgs = [gcj_to_wgs(float(r[0]), float(r[1]))
            for r in csv.reader(open(os.path.join(DATA, "path_latlng.csv"), encoding="utf-8")) if len(r) >= 2]
raw_segments = [(r[0], path_wgs[int(r[3]):int(r[4]) + 1])
                for r in csv.reader(open(os.path.join(DATA, "path_rail.csv"), encoding="utf-8")) if len(r) >= 5]

all_xy = [stop_xy[c] for c in station_codes if c in stop_xy]
lat_min = min(p[0] for p in all_xy)
lat_max = max(p[0] for p in all_xy)
lng_min = min(p[1] for p in all_xy)
lng_max = max(p[1] for p in all_xy)
kx = math.cos(math.radians((lat_min + lat_max) / 2))
MAP_SCALE = MAP_W / ((lng_max - lng_min) * kx)
MAP_H = (lat_max - lat_min) * MAP_SCALE


def proj(lat, lng):
    return ((lng - lng_min) * kx * MAP_SCALE, (lat_max - lat) * MAP_SCALE)


seg_xy = [(line, [proj(lat, lng) for lat, lng in pts]) for line, pts in raw_segments if len(pts) > 1]
st_xy = {code: proj(*stop_xy[code]) for code in station_codes if code in stop_xy}
st_index = {code: i for i, code in enumerate(station_codes)}


def route_line(code):
    """'BJMW01A' -> 'BJML01' (the line a route belongs to)."""
    return "BJML" + code[4:-1] if code.startswith("BJMW") else None


def png_palette(width, height, palette_rgb, indices):
    """Minimal indexed-color PNG writer (standard library only)."""
    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
    raw = bytearray()
    for y in range(height):
        raw.append(0)                                   # filter type: none
        raw += bytes(indices[y * width:(y + 1) * width])
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 3, 0, 0, 0)   # 8-bit palette image
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"PLTE", bytes(palette_rgb))
            + chunk(b"IDAT", zlib.compress(bytes(raw), 9)) + chunk(b"IEND", b""))


def draw_map(included):
    """Edges and points over white: lines/stations in `included` colored, everything else very light grey.
    Grouped into one <path> per color with integer coordinates to keep the file small."""
    def path_d(pts):
        # drop points closer than ~1 map unit to the last kept point (sub-pixel detail)
        kept = [pts[0]]
        for x, y in pts[1:-1]:
            px, py = kept[-1]
            if (x - px) ** 2 + (y - py) ** 2 >= 1.44:
                kept.append((x, y))
        kept.append(pts[-1])
        return "M" + "L".join(f"{round(x)} {round(y)}" for x, y in kept)

    out = []
    faint = "".join(path_d(pts) for line, pts in seg_xy if line not in included)
    if faint:
        out.append(f'<path d="{faint}" fill="none" stroke="{FAINT}" stroke-width="1" stroke-linejoin="round"/>')
    for line in sorted({l for l, _ in seg_xy if l in included}):
        d = "".join(path_d(pts) for l, pts in seg_xy if l == line)
        out.append(f'<path d="{d}" fill="none" stroke="{line_color.get(line, GRAY)}" stroke-width="2" stroke-linejoin="round"/>')

    faint_dots = []
    dots_by_color = {}
    for code, (x, y) in st_xy.items():
        here = [l for l in station_all_lines.get(st_index[code], []) if l in included]
        if here:
            dots_by_color.setdefault(line_color.get(here[0], GRAY), []).append(f"M{round(x)} {round(y)}h0")
        else:
            faint_dots.append(f"M{round(x)} {round(y)}h0")
    if faint_dots:
        out.append(f'<path d="{"".join(faint_dots)}" stroke="{FAINT}" stroke-width="3" stroke-linecap="round"/>')
    for color, ds in dots_by_color.items():
        out.append(f'<path d="{"".join(ds)}" stroke="{color}" stroke-width="5" stroke-linecap="round"/>')
    return "\n".join(out)


# --- layout ----------------------------------------------------------------
CELL = {"fare1.csv": 6}          # big matrix needs small cells
MARGIN_LEFT = 150
TOP = 150                        # title + column labels + strip
GAP = 24
WIDTH_MIN = 900

panel_extents = []   # (ext_left, ext_right, svg body) per panel, centered after the loop
panel_legend_meta = []   # (legend x, grid top, number of fare values) per panel
y_cursor = legend_y_start
max_width = WIDTH_MIN

for matrix_file, routes, codes, matrix in matrix_panels:
    n = len(codes)
    c = CELL.get(matrix_file, 24)
    font = max(4.5, c * 0.9) if c < 10 else 13
    longest_row = max(len(names.get(code, code)) for code in codes)
    longest_col = longest_row
    # left margin fits the row labels, top fits the rotated column labels
    left = max(MARGIN_LEFT, int(longest_row * font * 0.62) + 60)
    top = y_cursor + 50 + int(longest_col * font * 0.52)
    grid_w = n * c
    panel_w = left + grid_w + 300
    max_width = max(max_width, panel_w)
    vals = [v for row in matrix for v in row]
    vmin, vmax = min(vals), max(vals)
    span = (vmax - vmin) or 1

    out = []
    out.append(f'<text x="{left}" y="{y_cursor + 24}" font-family="sans-serif" font-size="20" font-weight="bold" fill="#111">'
               f'{escape(matrix_file)}: {n} stations, {len(routes)} routes</text>')

    # color strips on each axis (line color of each station)
    for j, code in enumerate(codes):
        out.append(f'<rect x="{left + j * c}" y="{top - 14}" width="{c}" height="10" fill="{station_color(code)}"/>')
    for i, code in enumerate(codes):
        out.append(f'<rect x="{left - 14}" y="{top + i * c}" width="10" height="{c}" fill="{station_color(code)}"/>')

    # column labels (rotated) and row labels
    for j, code in enumerate(codes):
        name = escape(names.get(code, code))
        cx = left + j * c + c / 2
        out.append(f'<text transform="translate({cx:.1f},{top - 18}) rotate(-90)" font-family="sans-serif" '
                   f'font-size="{font:.1f}" fill="#222">{name}</text>')
    for i, code in enumerate(codes):
        name = escape(names.get(code, code))
        out.append(f'<text x="{left - 18}" y="{top + i * c + c / 2 + font * 0.35:.1f}" text-anchor="end" '
                   f'font-family="sans-serif" font-size="{font:.1f}" fill="#222">{name}</text>')

    # heatmap: one palette pixel per fare cell, embedded as PNG and scaled up with pixelated rendering
    palette_rgb = []
    for v in all_values:
        palette_rgb += [int(value_color[v][k:k + 2], 16) for k in (1, 3, 5)]
    index_of = {v: i for i, v in enumerate(all_values)}
    png = png_palette(n, n, palette_rgb, [index_of[v] for row in matrix for v in row])
    b64 = base64.b64encode(png).decode("ascii")
    out.append(f'<image x="{left}" y="{top}" width="{n * c}" height="{n * c}" preserveAspectRatio="none" '
               f'style="image-rendering:pixelated" href="data:image/png;base64,{b64}"/>')

    # legend
    lx = left + grid_w + 20
    for s, v in enumerate(sorted(set(vals))):
        out.append(f'<rect x="{lx}" y="{top + s * 16}" width="16" height="14" fill="{value_color[v]}" stroke="#999" stroke-width="0.5"/>')
        out.append(f'<text x="{lx + 22}" y="{top + s * 16 + 11}" font-family="sans-serif" font-size="12" fill="#222">¥{v}</text>')

    # routes this fare group applies to, below the grid
    text_y = top + grid_w + 40
    out.append(f'<text x="{left}" y="{text_y}" font-family="sans-serif" font-size="14" font-weight="bold" fill="#111">Routes ({len(routes)})</text>')
    # tab-justified: fixed-width columns as wide as the longest route name in this panel
    labels = [route_label(code) for code in routes]
    col_w = max(len(s) for s in labels) * 13 * 0.55 + 28
    main_panel = matrix_file == "fare1.csv"
    avail_w = max(grid_w + 300, 900) if main_panel else max(grid_w + 120, 300)
    ncols = max(1, int(avail_w // col_w))
    nrows = -(-len(labels) // ncols)
    for k, label in enumerate(labels):
        r, c_ = divmod(k, ncols)
        out.append(f'<text x="{left + c_ * col_w:.1f}" y="{text_y + 20 + r * 17}" font-family="sans-serif" font-size="13" fill="#333">{escape(label)}</text>')

    # map of the network under the panel: this fare group's lines and stations colored, the rest very light grey
    included = {route_line(code) for code in routes if code.startswith("BJMW")}
    map_top = text_y + 20 + nrows * 17 + 26
    map_k = 1.0 if main_panel else 0.5          # smaller maps for the three small matrices
    map_w, map_h = MAP_W * map_k, MAP_H * map_k
    map_x = left + grid_w / 2 - map_w / 2
    out.append(f'<g transform="translate({map_x:.1f},{map_top}) scale({map_k})">\n{draw_map(included)}\n</g>')
    panel_h = (map_top + map_h) - y_cursor + GAP

    # horizontal extent of everything this panel draws, used to center it
    title_w = len(f"{matrix_file}: {n} stations, {len(routes)} routes") * 20 * 0.6
    routes_w = ncols * col_w
    row_label_w = int(longest_row * font * 0.52)
    ext_left = left - 14 - row_label_w
    ext_right = max(left + grid_w + 20 + 22 + 50, left + title_w, left + routes_w)
    ext_left = min(ext_left, map_x)
    ext_right = max(ext_right, map_x + map_w)
    panel_legend_meta.append((left + grid_w + 20, top, len(set(vals))))
    panel_extents.append((ext_left, ext_right, "\n".join(out), y_cursor, y_cursor + panel_h))
    y_cursor += panel_h

# Layout: fare1 on the left with its fare-value legend beside the grid. The line legend sits directly
# under that fare-value legend. The three smaller matrices stack in a column to the right, scaled
# uniformly so the column is the same height as the big matrix.
X0 = 20
COL_GAP = 30
main_l, main_r, main_body, main_top, main_bottom = panel_extents[0]
main_h = main_bottom - main_top
mx, mtop, mn = panel_legend_meta[0]
lx0 = mx + (X0 - main_l)                       # x of the fare-value legend, absolute
abs_mtop = mtop + (legend_y_start - main_top)  # top of the fare-value legend, absolute
stations_y = abs_mtop + mn * 16 + 40           # line legend starts below the fare-value legend
small = panel_extents[1:]
sum_h = sum(b - t for _, _, _, t, b in small)
# each small panel's bottom includes GAP; the visible column is s * (sum_h - GAP) tall
s = (main_h - GAP) / (sum_h - GAP)
col_w = max((r - l) * s for l, r, _, _, _ in small)
small_x = lx0 + LEG_W + COL_GAP

panels_svg = [f'<g transform="translate({X0 - main_l:.1f},{legend_y_start - main_top:.1f})">\n{main_body}\n</g>']
y = legend_y_start
for l, r, body, top, bottom in small:
    w = (r - l) * s
    tx = small_x + (col_w - w) / 2
    panels_svg.append(f'<g transform="translate({tx:.1f},{y:.1f}) scale({s:.4f}) translate({-l:.1f},{-top:.1f})">\n{body}\n</g>')
    y += (bottom - top) * s
small_bottom = y - GAP * s

LEG_HDR, LEG_GAP = 28, 24                     # header-to-first-row offset, gap between sections
lines_y = stations_y                           # the Lines legend sits where the stations legend was
content_bottom = max(legend_y_start + main_h - GAP, small_bottom,
                     lines_y + LEG_HDR + len(legend_keys) * LEG_ROW_H)
total_h = int(content_bottom + 20)
canvas_w = int(small_x + col_w + 20)
content_mid = canvas_w / 2

# Legends share one layout: a bold header, then one swatch and label per row
def legend_section(title, y0, items):
    out = [f'<text x="{lx0}" y="{y0}" font-family="sans-serif" font-size="15" font-weight="bold" fill="#111">{escape(title)}</text>']
    for i, (color, label) in enumerate(items):
        y = y0 + LEG_HDR + i * LEG_ROW_H
        out.append(f'<rect x="{lx0}" y="{y}" width="14" height="14" fill="{color}" stroke="#999" stroke-width="0.5"/>')
        out.append(f'<text x="{lx0 + 22}" y="{y + 11}" font-family="sans-serif" font-size="13" fill="#222">{escape(label)}</text>')
    return out

line_items = [(legend_items[key][0], legend_items[key][1]) for key in legend_keys]
legend_svg = legend_section("Lines", lines_y, line_items)

svg = [
    f'<svg xmlns="http://www.w3.org/2000/svg" width="{canvas_w}" height="{total_h}" viewBox="0 0 {canvas_w} {total_h}">',
    f'<rect width="{canvas_w}" height="{total_h}" fill="{BG}"/>',
    f'<text x="{content_mid:.1f}" y="30" text-anchor="middle" font-family="sans-serif" font-size="26" font-weight="bold" fill="#111">Beijing Fares</text>',
] + legend_svg + panels_svg + ["</svg>"]
open(OUT, "w", encoding="utf-8").write("\n".join(svg))
print("wrote", OUT, "panels:", len(panels_svg), "size:", os.path.getsize(OUT))
