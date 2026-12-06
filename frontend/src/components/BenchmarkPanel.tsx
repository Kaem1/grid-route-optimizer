import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { algorithmLabel, displayAlgorithmError, variants } from "../algorithms";
import {
  getTestBoards,
  runBenchmark,
  type BenchmarkRequest,
  type BenchmarkResultDTO,
  type RandomBenchmarkConfig,
  type TestBoardDTO,
} from "../api/simulationApi";

type Props = {
  algorithms: string[];
  algorithmError: string | null;
  onRetryAlgorithms: () => void;
  onClose: () => void;
  results: BenchmarkResultDTO[];
  setResults: Dispatch<SetStateAction<BenchmarkResultDTO[]>>;
};

type BenchmarkError = { boardName: string; algorithm: string; message: string };

function csvCell(value: string | number): string {
  return `"${String(value).replace(/"/g, '""')}"`;
}

function robotNoun(count: number): string {
  const lastTwo = count % 100;
  const last = count % 10;
  if (count === 1) return "robot";
  if (last >= 2 && last <= 4 && (lastTwo < 12 || lastTwo > 14)) return "roboty";
  return "robotów";
}

function saveCSV(results: BenchmarkResultDTO[]) {
  const rows = [
    ["Plansza", "Algorytm", "Makespan (średnia)", "Czas (s, średnia)", "Gap (%) (średnia)"],
    ...results.map((result) => [
      result.boardName,
      algorithmLabel(result.algorithm),
      result.makespanMean.toFixed(2),
      result.elapsedSecondsMean.toFixed(3),
      result.gapPercentMean.toFixed(2),
    ]),
  ];
  const contents = `\uFEFF${rows.map((row) => row.map(csvCell).join(",")).join("\r\n")}`;
  const url = URL.createObjectURL(new Blob([contents], { type: "text/csv;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = "grid-route-optimizer-wyniki.csv";
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function BenchmarkPanel({ algorithms, algorithmError, onRetryAlgorithms, onClose, results, setResults }: Props) {
  const availableVariants = variants.filter((variant) => algorithms.includes(variant.id));
  const [boards, setBoards] = useState<TestBoardDTO[]>([]);
  const [selectedBoards, setSelectedBoards] = useState<string[]>([]);
  const [selectedAlgorithms, setSelectedAlgorithms] = useState<string[]>(() => availableVariants.map((variant) => variant.id));
  const [kind, setKind] = useState<"predefined" | "random">("predefined");
  const [cols, setCols] = useState(20);
  const [rows, setRows] = useState(20);
  const [obstaclePercent, setObstaclePercent] = useState(15);
  const [robotCount, setRobotCount] = useState(4);
  const [seedStart, setSeedStart] = useState(1);
  const [seedCount, setSeedCount] = useState(5);
  const [timeLimitMs, setTimeLimitMs] = useState(2000);
  const [returnToStart, setReturnToStart] = useState(false);
  const [errors, setErrors] = useState<BenchmarkError[]>([]);
  const [loadingBoards, setLoadingBoards] = useState(true);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState("");
  const [loadError, setLoadError] = useState<string | null>(null);
  const controllerRef = useRef<AbortController | null>(null);

  useEffect(() => {
    let active = true;
    getTestBoards().then((response) => {
      if (!active) return;
      setBoards(response.boards);
      setSelectedBoards(response.boards.map((board) => board.name));
    }).catch((error: unknown) => {
      if (active) setLoadError(error instanceof Error ? error.message : "Nie udało się pobrać plansz.");
    }).finally(() => {
      if (active) setLoadingBoards(false);
    });
    return () => {
      active = false;
      controllerRef.current?.abort();
    };
  }, []);

  const totalRuns = kind === "predefined" ? selectedBoards.length * selectedAlgorithms.length : selectedAlgorithms.length;
  const activeCellCount = cols * rows - Math.floor(cols * rows * obstaclePercent / 100);
  const randomBoard: RandomBenchmarkConfig = { cols, rows, obstaclePercent, robotCount };
  const toggle = (values: string[], setValues: (next: string[]) => void, value: string) => {
    setValues(values.includes(value) ? values.filter((item) => item !== value) : [...values, value]);
  };

  const handleClose = () => {
    controllerRef.current?.abort();
    onClose();
  };

  const handleRun = async () => {
    const targets = kind === "predefined" ? selectedBoards : [""];
    if (targets.length === 0 || selectedAlgorithms.length === 0) return;
    const plan = targets.flatMap((boardName) => selectedAlgorithms.map((algorithm) => ({ boardName, algorithm })));
    const controller = new AbortController();
    controllerRef.current = controller;
    setBusy(true);
    setErrors([]);
    setProgress("");

    const nextErrors: BenchmarkError[] = [];
    for (let index = 0; index < plan.length; index++) {
      const { boardName, algorithm } = plan[index];
      setProgress(`Obliczenie ${index + 1} z ${plan.length}: ${boardName || `losowa ${cols}×${rows}`} · ${algorithmLabel(algorithm)}`);
      const request: BenchmarkRequest = {
        ...(kind === "predefined" ? { boardName } : { randomBoard }),
        algorithm,
        seedStart,
        seedCount,
        timeLimitMs,
        returnToStart,
      };
      try {
        const result = await runBenchmark(request, controller.signal);
        setResults((previous) => [...previous, result]);
      } catch (error) {
        if (controller.signal.aborted) break;
        nextErrors.push({
          boardName: boardName || `Losowa ${cols}×${rows}`,
          algorithm,
          message: error instanceof Error ? displayAlgorithmError(error.message) : "Błąd obliczeń",
        });
        setErrors([...nextErrors]);
      }
    }
    controllerRef.current = null;
    setBusy(false);
    setProgress(controller.signal.aborted ? "Testy przerwano." : "Testy zakończone.");
  };

  return (
    <main className="benchmark-panel" aria-label="Moduł testów">
      <header className="benchmark-heading">
        <div>
          <h1>Testy porównawcze</h1>
          <p>Wyniki są średnią z wybranych ziaren; widok testów nie renderuje tras.</p>
        </div>
        <button onClick={handleClose}>Wróć do aplikacji</button>
      </header>

      <div className="benchmark-layout">
        <section className="benchmark-settings">
          <div className="tabs" role="tablist" aria-label="Rodzaj testowanych plansz">
            <button role="tab" aria-selected={kind === "predefined"} disabled={busy} onClick={() => setKind("predefined")}>Plansze predefiniowane</button>
            <button role="tab" aria-selected={kind === "random"} disabled={busy} onClick={() => setKind("random")}>Plansze losowe</button>
          </div>

          {kind === "predefined" ? (
            <section>
              <h2>Wybierz plansze</h2>
              {loadingBoards && <p className="hint">Wczytywanie plansz…</p>}
              {loadError && <p className="error" role="alert">{loadError}</p>}
              <div className="benchmark-checklist">
                {boards.map((board) => (
                  <label className="check-label" key={board.name}>
                    <input type="checkbox" checked={selectedBoards.includes(board.name)} disabled={busy} onChange={() => toggle(selectedBoards, setSelectedBoards, board.name)} />
                    <span>{board.name} <small>{board.cols}×{board.rows}, {board.activeCells} pól, {board.robotCount} {robotNoun(board.robotCount)}</small></span>
                  </label>
                ))}
              </div>
            </section>
          ) : (
            <section>
              <h2>Konfiguracja losowej planszy</h2>
              <div className="benchmark-input-grid">
                <label>Kolumny<input type="number" min={2} max={100} value={cols} disabled={busy} onChange={(event) => setCols(Number(event.target.value))} /></label>
                <label>Wiersze<input type="number" min={2} max={100} value={rows} disabled={busy} onChange={(event) => setRows(Number(event.target.value))} /></label>
                <label>Przeszkody (%)<input type="number" min={0} max={90} value={obstaclePercent} disabled={busy} onChange={(event) => setObstaclePercent(Number(event.target.value))} /></label>
                <label>Roboty<input type="number" min={1} max={activeCellCount} value={robotCount} disabled={busy} onChange={(event) => setRobotCount(Number(event.target.value))} /></label>
              </div>
              <p className="hint">{activeCellCount} aktywnych pól; każda wartość ziarna tworzy osobną, spójną planszę.</p>
            </section>
          )}

          <section>
            <h2>Wybierz algorytmy</h2>
            <div className="benchmark-checklist">
              {availableVariants.map((variant) => (
                <label className="check-label" key={variant.id}>
                  <input type="checkbox" checked={selectedAlgorithms.includes(variant.id)} disabled={busy} onChange={() => toggle(selectedAlgorithms, setSelectedAlgorithms, variant.id)} />
                  {variant.label}
                </label>
              ))}
            </div>
            {algorithmError && <p className="error" role="alert">{algorithmError}</p>}
            {availableVariants.length === 0 && !algorithmError && <p className="error" role="alert">Brak dostępnych wariantów testowych.</p>}
            {algorithmError && <button onClick={onRetryAlgorithms} disabled={busy}>Spróbuj ponownie pobrać algorytmy</button>}
          </section>

          <section>
            <h2>Parametry serii</h2>
            <div className="benchmark-input-grid">
              <label>Pierwsze ziarno<input type="number" value={seedStart} disabled={busy} onChange={(event) => setSeedStart(Number(event.target.value))} /></label>
              <label>Liczba ziaren<input type="number" min={1} max={100} value={seedCount} disabled={busy} onChange={(event) => setSeedCount(Number(event.target.value))} /></label>
              <label>Limit LNS (ms)<input type="number" min={1} max={30000} value={timeLimitMs} disabled={busy} onChange={(event) => setTimeLimitMs(Number(event.target.value))} /></label>
            </div>
            <label className="check-label"><input type="checkbox" checked={returnToStart} disabled={busy} onChange={(event) => setReturnToStart(event.target.checked)} /> Powrót robotów do startu</label>
            <p className="hint">Limit dotyczy pętli LNS.</p>
          </section>

          <div className="benchmark-actions">
            <button className="primary-button" disabled={busy || loadingBoards || !!loadError || totalRuns === 0 || !Number.isSafeInteger(seedStart) || !Number.isInteger(seedCount) || seedCount < 1 || seedCount > 100 || !Number.isInteger(timeLimitMs) || timeLimitMs < 1 || timeLimitMs > 30000 || seedStart + seedCount - 1 > Number.MAX_SAFE_INTEGER || cols < 2 || rows < 2 || cols > 100 || rows > 100 || !Number.isInteger(cols) || !Number.isInteger(rows) || !Number.isInteger(robotCount) || robotCount < 1 || robotCount > activeCellCount || !Number.isInteger(obstaclePercent) || obstaclePercent < 0 || obstaclePercent > 90} onClick={handleRun}>
              Uruchom testy
            </button>
            {busy && <button onClick={() => controllerRef.current?.abort()}>Przerwij serię</button>}
          </div>
          {progress && <p className="hint" role="status">{progress}</p>}
        </section>

        <section className="benchmark-results">
          <div className="benchmark-results-heading">
            <div><h2>Wyniki</h2><p className="hint">Średnie dla każdej planszy i algorytmu</p></div>
            <div className="benchmark-result-actions">
              <button onClick={() => setResults([])} disabled={busy || results.length === 0}>Wyczyść wyniki</button>
              <button onClick={() => saveCSV(results)} disabled={results.length === 0}>Zapisz CSV</button>
            </div>
          </div>
          {results.length === 0 ? <p className="benchmark-empty">Wyniki pojawią się po zakończeniu obliczeń.</p> : (
            <div className="table-scroll">
              <table className="benchmark-table">
                <thead><tr><th>Plansza</th><th>Algorytm</th><th>Makespan</th><th>Czas</th><th>Gap</th></tr></thead>
                <tbody>{results.map((result, index) => (
                  <tr key={`${result.boardName}-${result.algorithm}-${index}`}>
                    <th scope="row">{result.boardName}</th>
                    <td>{algorithmLabel(result.algorithm)}</td>
                    <td>{result.makespanMean.toFixed(2)}</td>
                    <td>{result.elapsedSecondsMean.toFixed(3)} s</td>
                    <td>{result.gapPercentMean.toFixed(2)}%</td>
                  </tr>
                ))}</tbody>
              </table>
            </div>
          )}
          {errors.length > 0 && <div className="benchmark-errors" role="alert">
            <h3>Nieudane konfiguracje</h3>
            {errors.map((item, index) => <p key={`${item.boardName}-${item.algorithm}-${index}`}><strong>{item.boardName} · {algorithmLabel(item.algorithm)}:</strong> {item.message}</p>)}
          </div>}
        </section>
      </div>
    </main>
  );
}

export default BenchmarkPanel;
