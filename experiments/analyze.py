"""Tabele LaTeX, testy statystyczne i wykresy z wynikow experiments/run.py.

    python experiments/analyze.py

Tabele trafiaja do chapters/chapter2/tables/ pracy, wykresy (PDF) do images/,
a zestawienie liczb uzywanych w tekscie do experiments/results/summary.json.
"""

import json
import math
import statistics
from collections import defaultdict
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402
import matplotlib.ticker  # noqa: E402
import numpy as np  # noqa: E402
from scipy.stats import wilcoxon  # noqa: E402

ROOT = Path(__file__).resolve().parent
RESULTS = ROOT / "results"
THESIS = ROOT.parents[1] / "latex" / "szablon_pracy_dyplomowej_w_latex_1_"
TABLES = THESIS / "chapters" / "chapter2" / "tables"
IMAGES = THESIS / "images"

R, O, H = "ls-mcpp", "ls-mcpp-overlap-pure", "ls-mcpp-overlap"
VARIANTS = (R, O, H)
LABELS = {R: "Wariant rozłączny", O: "Wariant z nakładaniem", H: "Wariant hybrydowy"}
SHORT = {R: "R", O: "N", H: "H"}
COLORS = {R: "#0072B2", O: "#D55E00", H: "#009E73"}
MARKERS = {R: "o", O: "s", H: "^"}
BOARD_NAMES = {
    "rectangle": "Pokój",
    "maze": "Labirynt",
    "corridor-room": "Wąski przesmyk",
    "corridor-double-room": "Przesmyk do dwóch pokoi",
    "4-rooms-with-corridors": "Układ wielopokojowy",
    "fancy-room": "Realistyczny pokój",
}
BOARDS = tuple(BOARD_NAMES)
SIZES = (10, 20, 30, 50, 75, 100)
PAIRS = ((O, R), (H, R), (H, O))
RNG = np.random.default_rng(12345)

plt.rcParams.update({
    "font.size": 11, "axes.titlesize": 11, "axes.labelsize": 11, "legend.fontsize": 10,
    "pdf.fonttype": 42, "axes.grid": True, "grid.alpha": 0.3, "axes.formatter.use_locale": False,
})


def load(name):
    path = RESULTS / f"{name}.jsonl"
    if not path.exists():
        return []
    rows = [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines() if line.strip()]
    # LB is recomputed after the parity fix (closed walks have even length);
    # the algorithms do not use LB, so only the metric needs updating.
    lb_path = RESULTS / "lb.jsonl"
    if name != "lb" and lb_path.exists():
        bounds = {(r["board"], r["seed"], r["return"]): r["lower_bound"] for r in load("lb")}
        for r in rows:
            lb = bounds.get((r["board"], r["seed"], r["return"]))
            if lb is not None:
                r["lower_bound"] = lb
                r["gap"] = (r["makespan"] - lb) / lb if lb > 0 else 0.0
    return rows


def index(rows):
    data = defaultdict(dict)
    for r in rows:
        data[(r["board"], r["return"])][(r["seed"], r["algorithm"])] = r
    return data


def series(data, board, closed, algorithm, field="makespan"):
    cell = data.get((board, closed), {})
    return {seed: (r[field] if isinstance(field, str) else field(r))
            for (seed, alg), r in cell.items() if alg == algorithm}


def paired(data, board, closed, a, b, field="makespan"):
    xa, xb = series(data, board, closed, a, field), series(data, board, closed, b, field)
    seeds = sorted(set(xa) & set(xb))
    return np.array([xa[s] for s in seeds], float), np.array([xb[s] for s in seeds], float)


def mean(values):
    values = list(values)
    return statistics.fmean(values) if values else float("nan")


def sd(values):
    values = list(values)
    return statistics.stdev(values) if len(values) > 1 else 0.0


def bootstrap_ci(diff, reps=10000):
    if len(diff) == 0:
        return float("nan"), float("nan")
    if np.all(diff == diff[0]):
        return float(diff[0]), float(diff[0])
    samples = RNG.choice(diff, size=(reps, len(diff)), replace=True).mean(axis=1)
    return float(np.percentile(samples, 2.5)), float(np.percentile(samples, 97.5))


def wilcoxon_p(diff):
    if len(diff) == 0 or np.all(diff == 0):
        return None
    return float(wilcoxon(diff, zero_method="wilcox", alternative="two-sided").pvalue)


# ---------------------------------------------------------------- formatting

def num(value, digits=1):
    if value is None or (isinstance(value, float) and math.isnan(value)):
        return "--"
    return f"\\num{{{value:.{digits}f}}}"


def pval(p):
    if p is None:
        return "--"
    if p < 0.001:
        return "$<$\\num{0.001}"
    return f"\\num{{{p:.3f}}}"


def diff_cell(diff):
    lo, hi = bootstrap_ci(diff)
    return f"{num(diff.mean())} [{num(lo)}; {num(hi)}]"


def mode(closed):
    return "tak" if closed else "nie"


def write(name, text):
    TABLES.mkdir(parents=True, exist_ok=True)
    (TABLES / name).write_text(text, encoding="utf-8")


# ------------------------------------------------------------------- tables

def quality_rows(data, keys):
    lines = []
    for label, board, closed in keys:
        lb = mean(series(data, board, closed, R, "lower_bound").values())
        cells = [label, mode(closed), num(lb)]
        cells += [num(mean(series(data, board, closed, a).values())) for a in VARIANTS]
        cells += [num(mean(series(data, board, closed, a, "total_length").values())) for a in VARIANTS]
        cells += [num(mean(series(data, board, closed, a, "shared_vertices").values())) for a in (O, H)]
        lines.append(" & ".join(cells) + r" \\")
    return lines


QUALITY_HEAD = r"""\begin{tabular}{@{}l c S[table-format=3.1] *{3}{S[table-format=3.1]} *{3}{S[table-format=4.1]} *{2}{S[table-format=2.1]}@{}}
\toprule
%s & {Powrót} & {$\overline{LB}$} & \multicolumn{3}{c}{$\overline{M}$} & \multicolumn{3}{c}{$\overline{\sum L}$} & \multicolumn{2}{c}{$\overline{N}_{\text{shared}}$} \\
\cmidrule(lr){4-6}\cmidrule(lr){7-9}\cmidrule(l){10-11}
 & & & {R} & {N} & {H} & {R} & {N} & {H} & {N} & {H} \\
\midrule
"""


def table_handmade(data):
    keys = [(BOARD_NAMES[b], b, c) for b in BOARDS for c in (False, True)]
    lines = quality_rows(data, keys)
    body = []
    for i, line in enumerate(lines):
        body.append(line)
        if i % 2 == 1 and i != len(lines) - 1:
            body.append(r"\addlinespace")
    write("handmade_quality.tex", QUALITY_HEAD % "{Plansza}" + "\n".join(body) + "\n\\bottomrule\n\\end{tabular}\n")


def random_label(size):
    return f"${size}\\times{size}$"


def table_random(data):
    keys = [(random_label(s), f"random-{s}", c) for c in (False, True) for s in SIZES]
    lines = quality_rows(data, keys)
    lines.insert(len(SIZES), r"\midrule")
    head = QUALITY_HEAD.replace("S[table-format=3.1] *{3}{S[table-format=3.1]} *{3}{S[table-format=4.1]}",
                                "S[table-format=3.1] *{3}{S[table-format=4.1]} *{3}{S[table-format=5.1]}")
    write("random_quality.tex", head % "{Rozmiar}" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")


def table_instances(data):
    lines = []
    for s in SIZES:
        rows = [r for r in data.get((f"random-{s}", False), {}).values() if r["algorithm"] == R]
        if not rows:
            continue
        v = [r["vertices"] for r in rows]
        obstacles = [100 * r["obstacles"] / (r["cols"] * r["rows"]) for r in rows]
        walls = [r["walls"] for r in rows]
        lines.append(" & ".join([
            random_label(s), str(len(rows)), str(rows[0]["robots"]), num(mean(v)), num(min(v), 0), num(max(v), 0),
            num(mean(obstacles)), num(mean(walls)),
        ]) + r" \\")
    write("random_instances.tex", r"""\begin{tabular}{@{}l S[table-format=2.0] S[table-format=2.0] S[table-format=4.1] S[table-format=4.0] S[table-format=4.0] S[table-format=2.1] S[table-format=2.1]@{}}
\toprule
{Rozmiar} & {Próby} & {$k$} & {$\overline{|V|}$} & {$\min |V|$} & {$\max |V|$} & {Przeszkody [\%]} & {Ścianki} \\
\midrule
""" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")


def table_times(data):
    lines = []
    keys = [(BOARD_NAMES[b], b) for b in BOARDS] + [(random_label(s), f"random-{s}") for s in SIZES]
    for i, (label, board) in enumerate(keys):
        if i == len(BOARDS):
            lines.append(r"\midrule")
        cells = [label]
        for closed in (False, True):
            cells += [num(mean(series(data, board, closed, a, "seconds").values()), 2) for a in VARIANTS]
        lines.append(" & ".join(cells) + r" \\")
    write("times.tex", r"""\begin{tabular}{@{}l *{6}{S[table-format=3.2]}@{}}
\toprule
& \multicolumn{3}{c}{Bez powrotu} & \multicolumn{3}{c}{Z powrotem} \\
\cmidrule(lr){2-4}\cmidrule(l){5-7}
{Plansza} & {R} & {N} & {H} & {R} & {N} & {H} \\
\midrule
""" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")


def stage(r, name):
    t = r["trace"]
    if name == "baseline":
        return t["baseline_seconds"]
    if name == "init":
        return t["init_seconds"]
    if name == "search":
        return t["search_seconds"]
    if name == "post":
        return t["post_seconds"]
    if name == "refine":
        return t["refine_seconds"]
    return r["seconds"]


STAGES = ("baseline", "init", "search", "post", "refine", "total")


def table_stages(data):
    lines = []
    for s in (50, 75, 100):
        for a in VARIANTS:
            rows = [r for (seed, alg), r in data.get((f"random-{s}", False), {}).items() if alg == a]
            if not rows:
                continue
            cells = [random_label(s) if a == R else "", SHORT[a]]
            cells += [num(mean(stage(r, st) for r in rows), 2) for st in STAGES]
            own = [r["trace"] for r in rows]
            cells.append(num(mean(t["iterations"] for t in own), 0))
            cells.append(num(100 * mean(t["stopped_by_time"] for t in own), 0))
            lines.append(" & ".join(cells) + r" \\")
        if s != 100:
            lines.append(r"\addlinespace")
    write("stages.tex", r"""\begin{tabular}{@{}l c *{6}{S[table-format=2.2]} S[table-format=5.0] S[table-format=3.0]@{}}
\toprule
{Rozmiar} & {Wariant} & {\makecell{Przebieg\\rozłączny}} & {\makecell{Inicja-\\lizacja}} & {LNS} & {\makecell{Przetw.\\końcowe}} & {\makecell{Route-\\Region}} & {Razem} & {Iteracje} & {\makecell{Limit\\czasu [\%]}} \\
\midrule
""" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")


def stats_rows(data, keys):
    lines, summary = [], {}
    for label, board, closed in keys:
        cells = [label, mode(closed)]
        for a, b in PAIRS:
            xa, xb = paired(data, board, closed, a, b)
            diff = xa - xb
            p = wilcoxon_p(diff)
            cells += [diff_cell(diff) if len(diff) else "--", pval(p)]
            wins = int((diff < 0).sum()), int((diff == 0).sum()), int((diff > 0).sum())
            summary[f"{board}|{closed}|{SHORT[a]}-{SHORT[b]}"] = {
                "mean": float(diff.mean()) if len(diff) else None, "ci": bootstrap_ci(diff), "p": p,
                "n": len(diff), "wins_ties_losses": wins,
            }
        lines.append(" & ".join(cells) + r" \\")
    return lines, summary


STATS_HEAD = r"""\begin{tabular}{@{}l c l l l l l l@{}}
\toprule
& & \multicolumn{2}{c}{N $-$ R} & \multicolumn{2}{c}{H $-$ R} & \multicolumn{2}{c}{H $-$ N} \\
\cmidrule(lr){3-4}\cmidrule(lr){5-6}\cmidrule(l){7-8}
%s & {Powrót} & {$\overline{\Delta M}$ [95\%% CI]} & {$p$} & {$\overline{\Delta M}$ [95\%% CI]} & {$p$} & {$\overline{\Delta M}$ [95\%% CI]} & {$p$} \\
\midrule
"""


def table_stats(data):
    keys = [(BOARD_NAMES[b], b, c) for b in BOARDS for c in (False, True)]
    lines, s1 = stats_rows(data, keys)
    write("stats_handmade.tex", STATS_HEAD % "{Plansza}" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")
    keys = [(random_label(s), f"random-{s}", c) for c in (False, True) for s in SIZES]
    lines, s2 = stats_rows(data, keys)
    lines.insert(len(SIZES), r"\midrule")
    write("stats_random.tex", STATS_HEAD % "{Rozmiar}" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")
    return {**s1, **s2}


def table_long(main, long):
    lines, summary = [], {}
    for s in (50, 75, 100):
        board = f"random-{s}"
        first = True
        for a in VARIANTS:
            short = series(long, board, False, a)
            seeds = sorted(short)
            if not seeds:
                continue
            base = series(main, board, False, a)
            seeds = [x for x in seeds if x in base]
            gap2 = series(main, board, False, a, "gap")
            gap10 = series(long, board, False, a, "gap")
            t2 = series(main, board, False, a, "seconds")
            t10 = series(long, board, False, a, "seconds")
            it2 = series(main, board, False, a, lambda r: r["trace"]["iterations"])
            it10 = series(long, board, False, a, lambda r: r["trace"]["iterations"])
            diff = np.array([short[x] - base[x] for x in seeds], float)
            p = wilcoxon_p(diff)
            cells = [random_label(s) if first else "", SHORT[a],
                     num(mean(base[x] for x in seeds)), num(mean(short[x] for x in seeds)),
                     num(100 * mean(gap2[x] for x in seeds)), num(100 * mean(gap10[x] for x in seeds)),
                     diff_cell(diff), pval(p),
                     num(mean(t10[x] for x in seeds)),
                     num(mean(it2[x] for x in seeds), 0), num(mean(it10[x] for x in seeds), 0)]
            first = False
            lines.append(" & ".join(cells) + r" \\")
            summary[f"{board}|{SHORT[a]}"] = {
                "n": len(seeds),
                "m2": mean(base[x] for x in seeds), "m10": mean(short[x] for x in seeds),
                "gap2": 100 * mean(gap2[x] for x in seeds), "gap10": 100 * mean(gap10[x] for x in seeds),
                "t2": mean(t2[x] for x in seeds), "t10": mean(t10[x] for x in seeds),
                "it2": mean(it2[x] for x in seeds), "it10": mean(it10[x] for x in seeds),
                "p": p, "diff": float(diff.mean()), "ci": bootstrap_ci(diff),
            }
        if s != 100 and not first:
            lines.append(r"\addlinespace")
    write("long_limit.tex", r"""\begin{tabular}{@{}l c *{2}{S[table-format=4.1]} *{2}{S[table-format=3.1]} l l S[table-format=3.1] *{2}{S[table-format=4.0]}@{}}
\toprule
& & \multicolumn{2}{c}{$\overline{M}$} & \multicolumn{2}{c}{\emph{gap} [\%]} & & & {Czas [s]} & \multicolumn{2}{c}{Iteracje LNS} \\
\cmidrule(lr){3-4}\cmidrule(lr){5-6}\cmidrule(l){10-11}
{Rozmiar} & {Wariant} & {\SI{2}{s}} & {\SI{10}{s}} & {\SI{2}{s}} & {\SI{10}{s}} & {$\overline{\Delta M}$ [95\% CI]} & {$p$} & {\SI{10}{s}} & {\SI{2}{s}} & {\SI{10}{s}} \\
\midrule
""" + "\n".join(lines) + "\n\\bottomrule\n\\end{tabular}\n")
    return summary


# -------------------------------------------------------------------- plots

def save(fig, name):
    IMAGES.mkdir(parents=True, exist_ok=True)
    fig.savefig(IMAGES / name, bbox_inches="tight")
    plt.close(fig)


def comma(ax, axis="y", digits=0):
    fmt = matplotlib.ticker.FuncFormatter(lambda v, _: f"{v:.{digits}f}".replace(".", ","))
    (ax.yaxis if axis == "y" else ax.xaxis).set_major_formatter(fmt)


def plot_random(data, field, scale, ylabel, name, log=False):
    fig, axes = plt.subplots(1, 2, figsize=(10, 4), sharey=True)
    for ax, closed in zip(axes, (False, True)):
        for j, a in enumerate(VARIANTS):
            xs, means, sds = [], [], []
            for i, s in enumerate(SIZES):
                values = [v * scale for v in series(data, f"random-{s}", closed, a, field).values()]
                if not values:
                    continue
                x = i + (j - 1) * 0.22
                ax.scatter(np.full(len(values), x) + RNG.uniform(-0.05, 0.05, len(values)), values,
                           s=8, color=COLORS[a], alpha=0.35, linewidths=0)
                xs.append(x)
                means.append(mean(values))
                # On a log axis SD whiskers can reach zero; show the range instead.
                sds.append((mean(values) - min(values), max(values) - mean(values)) if log else (sd(values), sd(values)))
            ax.errorbar(xs, means, yerr=np.array(sds).T, color=COLORS[a], marker=MARKERS[a], capsize=3,
                        linestyle="-", linewidth=1.2, label=LABELS[a])
        ax.set_xticks(range(len(SIZES)), [f"{s}×{s}" for s in SIZES])
        ax.set_xlabel("Rozmiar planszy")
        ax.set_title("Z powrotem do startu" if closed else "Bez powrotu")
        if log:
            ax.set_yscale("log")
            ax.yaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"{v:g}".replace(".", ",")))
        else:
            comma(ax)
    axes[0].set_ylabel(ylabel)
    axes[0].legend(loc="upper left")
    save(fig, name)


def plot_stages(data):
    fig, ax = plt.subplots(figsize=(10, 4.2))
    parts = (("baseline", "Wewnętrzny wariant rozłączny", "#999999"), ("init", "Inicjalizacja", "#E69F00"),
             ("search", "Pętla LNS", "#56B4E9"), ("post", "Przetwarzanie końcowe", "#CC79A7"),
             ("refine", "Końcowe RouteRegion", "#F0E442"))
    ticks, labels = [], []
    pos = 0
    for s in (50, 75, 100):
        for a in VARIANTS:
            rows = [r for (seed, alg), r in data.get((f"random-{s}", False), {}).items() if alg == a]
            if not rows:
                continue
            bottom = 0
            for key, label, color in parts:
                value = mean(stage(r, key) for r in rows)
                ax.bar(pos, value, bottom=bottom, color=color, edgecolor=COLORS[a], linewidth=1.5,
                       label=label if s == 50 and a == H else None)
                bottom += value
            total = mean(r["seconds"] for r in rows)
            ax.text(pos, total, f"{total:.1f}".replace(".", ","), ha="center", va="bottom", fontsize=9)
            ticks.append(pos)
            labels.append(f"{SHORT[a]}\n{s}×{s}" if a == O else SHORT[a])
            pos += 1
        pos += 0.6
    ax.set_xticks(ticks, labels)
    ax.set_ylabel("Czas obliczeń [s]")
    comma(ax)
    ax.legend(loc="upper left", ncol=2, fontsize=9)
    save(fig, "etapy_czasu.pdf")


def plot_return(data):
    fig, ax = plt.subplots(figsize=(10, 4.2))
    width = 0.26
    for j, a in enumerate(VARIANTS):
        for i, board in enumerate(BOARDS):
            xo = series(data, board, False, a)
            xc = series(data, board, True, a)
            seeds = sorted(set(xo) & set(xc))
            rel = [100 * (xc[s] - xo[s]) / xo[s] for s in seeds]
            x = i + (j - 1) * width
            ax.bar(x, mean(rel), width, color=COLORS[a], alpha=0.85, label=LABELS[a] if i == 0 else None)
            ax.scatter(np.full(len(rel), x) + RNG.uniform(-0.06, 0.06, len(rel)), rel, s=7, color="black",
                       alpha=0.4, linewidths=0, zorder=3)
    ax.axhline(0, color="black", linewidth=0.8)
    ax.set_xticks(range(len(BOARDS)), [BOARD_NAMES[b].replace(" do ", "\ndo ").replace(" pokój", "\npokój")
                                       .replace(" przesmyk", "\nprzesmyk").replace(" wielopokojowy", "\nwielopokojowy")
                                       for b in BOARDS], fontsize=9)
    ax.set_ylabel("Zmiana makespanu po wymuszeniu powrotu [%]")
    comma(ax)
    ax.legend(loc="upper right")
    save(fig, "porownanie_powrotu.pdf")


def plot_long(main, long):
    fig, ax = plt.subplots(figsize=(8, 4))
    sizes = (50, 75, 100)
    for j, a in enumerate(VARIANTS):
        for k, (source, hatch) in enumerate(((main, None), (long, "//"))):
            values = []
            for s in sizes:
                seeds = set(series(long, f"random-{s}", False, a))
                g = series(source, f"random-{s}", False, a, "gap")
                values.append(100 * mean(g[x] for x in seeds if x in g))
            x = np.arange(len(sizes)) + (j - 1) * 0.28 + (k - 0.5) * 0.13
            ax.bar(x, values, 0.13, color=COLORS[a], hatch=hatch, edgecolor="white" if hatch else COLORS[a],
                   label=f"{LABELS[a]}, " + ("limit 10 s" if k else "limit 2 s"))
    ax.set_xticks(range(len(sizes)), [f"{s}×{s}" for s in sizes])
    ax.set_xlabel("Rozmiar planszy (bez powrotu)")
    ax.set_ylabel("Średni gap [%]")
    comma(ax)
    ax.legend(fontsize=8, ncol=1, loc="upper left")
    save(fig, "limit_czasu.pdf")


# ------------------------------------------------------------------ summary

def summary_numbers(data):
    out = {}
    for board in list(BOARDS) + [f"random-{s}" for s in SIZES]:
        for closed in (False, True):
            entry = {}
            for a in VARIANTS:
                rows = [r for (seed, alg), r in data.get((board, closed), {}).items() if alg == a]
                if not rows:
                    continue
                m = [r["makespan"] for r in rows]
                entry[SHORT[a]] = {
                    "n": len(rows), "M": mean(m), "M_sd": sd(m), "sumL": mean(r["total_length"] for r in rows),
                    "shared": mean(r["shared_vertices"] for r in rows), "gap": 100 * mean(r["gap"] for r in rows),
                    "t": mean(r["seconds"] for r in rows), "t_sd": sd(r["seconds"] for r in rows),
                    "LB": mean(r["lower_bound"] for r in rows), "V": mean(r["vertices"] for r in rows),
                    "iters": mean(r["trace"]["iterations"] for r in rows),
                    "stopped_by_time": mean(r["trace"]["stopped_by_time"] for r in rows),
                    "shared_zero_share": mean(r["shared_vertices"] == 0 for r in rows),
                }
                if a in (O, H):
                    entry[SHORT[a]]["refine_gain"] = mean(
                        (r["trace"]["own_makespan"] if r["trace"]["chosen"] == "own" else r["trace"]["baseline_makespan"])
                        - r["makespan"] for r in rows)
                if a == H:
                    entry["H"]["chosen_disjoint"] = sum(r["trace"]["chosen"] == "disjoint" for r in rows)
                    entry["H"]["own_better_than_baseline"] = sum(
                        r["trace"]["own_makespan"] < r["trace"]["baseline_makespan"] for r in rows)
                if a == R:
                    entry["R"]["surrogate"] = mean(r["trace"]["surrogate_makespan"] for r in rows)
            # makespan vs sum relation (paired, per seed)
            for a, b in PAIRS:
                xa, xb = paired(data, board, closed, a, b)
                la, lb = paired(data, board, closed, a, b, "total_length")
                better = xa < xb
                entry[f"{SHORT[a]}-{SHORT[b]}"] = {
                    "better_M": int(better.sum()), "equal_M": int((xa == xb).sum()), "worse_M": int((xa > xb).sum()),
                    "better_M_and_higher_sum": int((better & (la > lb)).sum()),
                }
            out[f"{board}|{closed}"] = entry
    # return increases
    ret = {}
    for board in list(BOARDS) + [f"random-{s}" for s in SIZES]:
        for a in VARIANTS:
            xo = series(data, board, False, a)
            xc = series(data, board, True, a)
            seeds = sorted(set(xo) & set(xc))
            d = [xc[s] - xo[s] for s in seeds]
            ret[f"{board}|{SHORT[a]}"] = {
                "increase": sum(x > 0 for x in d), "equal": sum(x == 0 for x in d), "decrease": sum(x < 0 for x in d),
                "rel_mean": mean(100 * (xc[s] - xo[s]) / xo[s] for s in seeds) if seeds else None,
            }
    out["return"] = ret
    return out


def main():
    main_rows, long_rows = load("main"), load("long")
    data, long = index(main_rows), index(long_rows)
    table_handmade(data)
    table_random(data)
    table_instances(data)
    table_times(data)
    table_stages(data)
    stats = table_stats(data)
    summary = summary_numbers(data)
    summary["stats"] = stats
    if long_rows:
        summary["long"] = table_long(data, long)
        plot_long(data, long)
    plot_random(data, "gap", 100, "Gap względem LB [%]", "skalowalnosc_gap.pdf")
    plot_random(data, "seconds", 1, "Czas obliczeń [s]", "skalowalnosc_czas.pdf", log=True)
    plot_stages(data)
    plot_return(data)
    summary["go_version"] = sorted({r["go_version"] for r in main_rows})
    summary["counts"] = {"main": len(main_rows), "long": len(long_rows)}
    (RESULTS / "summary.json").write_text(json.dumps(summary, indent=1, ensure_ascii=False), encoding="utf-8")
    print("zapisano tabele, wykresy i summary.json")


if __name__ == "__main__":
    main()
