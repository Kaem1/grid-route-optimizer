"""Uruchamia serie eksperymentow dla wariantow R, N i H.

Wyniki sa dopisywane (JSON Lines) do experiments/results/<seria>.jsonl;
przerwany przebieg mozna wznowic - wykonane pomiary sa pomijane.

    python experiments/run.py main      # glowna seria (limit LNS 2 s)
    python experiments/run.py long      # 50/75/100, oba tryby, 10 s, bez limitu iteracji
    python experiments/run.py lb        # dolne ograniczenie LB dla instancji glownej serii
"""

import json
import subprocess
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

from algorithm_ids import DISJOINT, HYBRID, OVERLAP, normalize_algorithm

ROOT = Path(__file__).resolve().parent
BACKEND = ROOT.parent / "backend"
EXE = ROOT / "bin" / "algorithm-tests.exe"
RESULTS = ROOT / "results"

ALGORITHMS = (DISJOINT, OVERLAP, HYBRID)
BOARDS = (
    "rectangle",
    "maze",
    "corridor-room",
    "corridor-double-room",
    "4-rooms-with-corridors",
    "fancy-room",
)
WORKERS = 3
TIMEOUT = 1800


def main_jobs():
    for board in BOARDS:
        for closed in (False, True):
            for seed in range(1, 21):
                for algorithm in ALGORITHMS:
                    yield {"board": board, "size": 0, "seed": seed, "return": closed, "algorithm": algorithm}
    for size in (10, 20, 30, 50, 75, 100):
        seeds = range(1, 21) if size <= 50 else range(1, 11)
        for closed in (False, True):
            for seed in seeds:
                for algorithm in ALGORITHMS:
                    yield {"board": "", "size": size, "seed": seed, "return": closed, "algorithm": algorithm}


def long_jobs():
    for closed in (False, True):
        for size in (50, 75, 100):
            for seed in range(1, 11):
                for algorithm in ALGORITHMS:
                    yield {
                        "board": "", "size": size, "seed": seed, "return": closed, "algorithm": algorithm,
                        "time_limit": "10s", "max_iterations": 1_000_000_000,
                    }


def lb_jobs():
    for job in main_jobs():
        if job["algorithm"] == ALGORITHMS[0]:
            yield {**job, "algorithm": "lower-bound"}


SERIES = {"main": main_jobs, "long": long_jobs, "lb": lb_jobs}


def job_key(job):
    return (job["board"] or f"random-{job['size']}", job["seed"], bool(job["return"]), normalize_algorithm(job["algorithm"]))


def command(job, exe=EXE):
    args = [str(exe), "experiment", "-seed", str(job["seed"]), "-algorithm", job["algorithm"]]
    args += ["-board", job["board"]] if job["board"] else ["-size", str(job["size"])]
    if job["return"]:
        args.append("-return")
    if "time_limit" in job:
        args += ["-time-limit", job["time_limit"], "-max-iterations", str(job["max_iterations"])]
    return args


def build(exe=EXE):
    exe.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(["go", "build", "-o", str(exe), "./cmd/algorithm-tests"], cwd=BACKEND, check=True)


def cost(job):
    # Largest jobs first keeps the parallel schedule short.
    size = job["size"] or 10
    return size * size * (1 if job["algorithm"] == DISJOINT else 3)


def main(series):
    # The LB series has its own binary, so it can run next to another series.
    exe = EXE.with_name("lower-bound.exe") if series == "lb" else EXE
    build(exe)
    RESULTS.mkdir(parents=True, exist_ok=True)
    output = RESULTS / f"{series}.jsonl"
    done = set()
    if output.exists():
        for line in output.read_text(encoding="utf-8").splitlines():
            if line.strip():
                r = json.loads(line)
                done.add((r["board"], r["seed"], r["return"], normalize_algorithm(r["algorithm"])))
    jobs = sorted((j for j in SERIES[series]() if job_key(j) not in done), key=cost, reverse=True)
    print(f"{series}: {len(jobs)} pomiarow do wykonania ({len(done)} juz zapisanych)", flush=True)
    lock = threading.Lock()
    failures = 0
    started = time.time()

    def execute(job):
        proc = subprocess.run(command(job, exe), capture_output=True, text=True, timeout=TIMEOUT)
        if proc.returncode != 0:
            raise RuntimeError(f"{job}: {proc.stderr.strip()}")
        return proc.stdout.strip()

    with ThreadPoolExecutor(max_workers=WORKERS) as pool, output.open("a", encoding="utf-8") as sink:
        futures = {pool.submit(execute, job): job for job in jobs}
        for index, future in enumerate(as_completed(futures), 1):
            try:
                line = future.result()
            except Exception as error:  # noqa: BLE001 - report and continue
                failures += 1
                print("BLAD", error, flush=True)
                continue
            with lock:
                sink.write(line + "\n")
                sink.flush()
            if index % 25 == 0 or index == len(jobs):
                print(f"{index}/{len(jobs)} po {time.time() - started:.0f} s", flush=True)
    print(f"koniec, bledow: {failures}", flush=True)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1] if len(sys.argv) > 1 else "main"))
