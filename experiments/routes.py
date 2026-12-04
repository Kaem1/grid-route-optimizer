"""Rysunek tras trzech wariantow na planszy "Przesmyk do dwoch pokoi".

    python experiments/routes.py [ziarno] [--return]

Bez podanego ziarna wybierane jest ziarno z glownej serii, dla ktorego wyniki
wszystkich wariantow sa najblizsze ich srednim (proba reprezentatywna).
"""

import json
import subprocess
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402
from matplotlib.patches import Rectangle  # noqa: E402

from analyze import COLORS, IMAGES, LABELS, RESULTS, VARIANTS, load  # noqa: E402
from run import EXE  # noqa: E402

BOARD = "corridor-double-room"
ROBOT_COLORS = ("#E41A1C", "#377EB8", "#4DAF4A", "#984EA3")


def representative_seed(closed):
    rows = [r for r in load("main") if r["board"] == BOARD and r["return"] == closed]
    by_seed = {}
    for r in rows:
        by_seed.setdefault(r["seed"], {})[r["algorithm"]] = r
    means = {a: sum(r["makespan"] for r in rows if r["algorithm"] == a) / max(1, sum(r["algorithm"] == a for r in rows))
             for a in VARIANTS}
    complete = [s for s, v in by_seed.items() if len(v) == len(VARIANTS)]
    return min(complete, key=lambda s: (sum(abs(by_seed[s][a]["makespan"] - means[a]) for a in VARIANTS), s))


def solve(algorithm, seed, closed):
    args = [str(EXE), "experiment", "-board", BOARD, "-seed", str(seed), "-algorithm", algorithm, "-routes"]
    if closed:
        args.append("-return")
    return json.loads(subprocess.run(args, capture_output=True, text=True, check=True).stdout)


def xy(vertex):
    x, y = vertex.split(",")[:2]
    return int(x), int(y)


def draw(ax, result, title):
    cols, rows = result["cols"], result["rows"]
    active = {xy(v) for v in result["active_vertices"]}
    ax.add_patch(Rectangle((-0.5, -0.5), cols, rows, color="#4D4D4D", zorder=0))
    for x, y in active:
        ax.add_patch(Rectangle((x - 0.5, y - 0.5), 1, 1, facecolor="white", edgecolor="#DDDDDD", linewidth=0.4, zorder=1))
    for a, b in result.get("wall_edges") or []:
        (x1, y1), (x2, y2) = xy(a), xy(b)
        if x1 != x2:
            mx = (x1 + x2) / 2
            ax.plot([mx, mx], [y1 - 0.5, y1 + 0.5], color="black", linewidth=2, zorder=2)
        else:
            my = (y1 + y2) / 2
            ax.plot([x1 - 0.5, x1 + 0.5], [my, my], color="black", linewidth=2, zorder=2)
    count = len(result["routes"])
    for i, route in enumerate(result["routes"]):
        offset = (i - (count - 1) / 2) * 0.18
        points = [xy(v) for v in route]
        ax.plot([p[0] + offset for p in points], [p[1] + offset for p in points],
                color=ROBOT_COLORS[i % len(ROBOT_COLORS)], linewidth=1.6, alpha=0.9, zorder=3,
                label=f"Robot {i + 1} ({len(route) - 1})")
        sx, sy = points[0]
        ax.scatter([sx], [sy], s=70, color="#FFD700", edgecolors="black", zorder=4)
    xs = [p[0] for p in active]
    ys = [p[1] for p in active]
    ax.set_xlim(min(xs) - 1, max(xs) + 1)
    ax.set_ylim(max(ys) + 1, min(ys) - 1)
    ax.set_aspect("equal")
    ax.set_xticks([])
    ax.set_yticks([])
    ax.grid(False)
    ax.set_title(title, fontsize=10)
    ax.legend(loc="lower center", bbox_to_anchor=(0.5, -0.2), ncol=2, fontsize=8, frameon=False)


def main():
    closed = "--return" in sys.argv
    numbers = [a for a in sys.argv[1:] if a.isdigit()]
    seed = int(numbers[0]) if numbers else representative_seed(closed)

    fig, axes = plt.subplots(1, 3, figsize=(12, 4.2))
    info = {}
    for ax, algorithm in zip(axes, VARIANTS):
        result = solve(algorithm, seed, closed)
        info[algorithm] = {k: result[k] for k in ("makespan", "total_length", "shared_vertices")}
        title = (f"{LABELS[algorithm]}\n$M$ = {result['makespan']}, $\\sum L$ = {result['total_length']}, "
                 f"$N_{{\\mathrm{{shared}}}}$ = {result['shared_vertices']}")
        draw(ax, result, title)
        for spine in ax.spines.values():
            spine.set_edgecolor(COLORS[algorithm])
            spine.set_linewidth(2)
    suffix = "_powrot" if closed else ""
    fig.savefig(IMAGES / f"trasy_przesmyk_dwa_pokoje{suffix}.pdf", bbox_inches="tight")
    (RESULTS / f"routes{suffix}.json").write_text(json.dumps({"seed": seed, "return": closed, **info}, indent=1))
    print(json.dumps({"seed": seed, "return": closed, **info}))


if __name__ == "__main__":
    main()
