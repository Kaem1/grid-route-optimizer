import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import "./App.css";
import { algorithmLabel, displayAlgorithmError, variants } from "./algorithms";
import { generateRandomBoard, getAlgorithms, runSimulation, type BenchmarkResultDTO, type MetricsDTO } from "./api/simulationApi";
import { GridCanvas, type GridCanvasHandle } from "./components/GridCanvas";
import BenchmarkPanel from "./components/BenchmarkPanel";
import type { EditTool } from "./rendering/GridRenderer";
import { deleteBoard, listBoards, saveBoard, type SavedBoard } from "./state/boardStorage";
import { useBoardState } from "./state/useBoardState";
import { useSimulation } from "./state/useSimulation";

const DEFAULT_COLS = 24;
const DEFAULT_ROWS = 16;
type Mode = "menu" | "edit" | "simulation" | "testing";
type Comparison = { algorithm: string; elapsed: number; metrics: MetricsDTO };

function ComparisonDialog({ results, onClose }: { results: Comparison[]; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);
  return (
    <dialog ref={ref} onClose={onClose} className="comparison-dialog" aria-labelledby="comparison-title">
      <div className="dialog-heading">
        <div><h2 id="comparison-title">Porównanie algorytmów</h2><p>Czas obejmuje obliczenia i komunikację z serwerem.</p></div>
        <button onClick={() => ref.current?.close()} aria-label="Zamknij">✕</button>
      </div>
      <div className="table-scroll">
        <table>
          <thead><tr><th>Algorytm</th><th>Makespan</th><th>Czas</th><th>Suma długości</th><th>Trasy</th><th>Pokrycie</th><th>Dolne ograniczenie</th><th>Odstęp</th></tr></thead>
          <tbody>{results.map(({ algorithm, elapsed, metrics }) => (
            <tr key={algorithm}><th scope="row">{algorithmLabel(algorithm)}</th><td>{metrics.makespan}</td><td>{(elapsed / 1000).toFixed(2)} s</td><td>{metrics.totalLength}</td><td>{metrics.numberOfRoutes}</td><td>{(metrics.coverageRatio * 100).toFixed(1)}% ({metrics.coveredVertices})</td><td>{metrics.lowerBound}</td><td>{(metrics.gap * 100).toFixed(1)}%</td></tr>
          ))}</tbody>
        </table>
      </div>
      <div className="dialog-actions"><button className="primary-button" onClick={() => ref.current?.close()}>Zamknij</button></div>
    </dialog>
  );
}

function App() {
  const board = useBoardState(DEFAULT_COLS, DEFAULT_ROWS);
  const simulation = useSimulation();
  const canvasRef = useRef<GridCanvasHandle>(null);
  const [mode, setMode] = useState<Mode>("menu");
  const [tab, setTab] = useState<"board" | "run">("board");
  const [draftCols, setDraftCols] = useState(DEFAULT_COLS);
  const [draftRows, setDraftRows] = useState(DEFAULT_ROWS);
  const [randomBoardSize, setRandomBoardSize] = useState(DEFAULT_COLS);
  const [randomObstaclePercent, setRandomObstaclePercent] = useState(15);
  const [randomRobotCount, setRandomRobotCount] = useState(Math.ceil(DEFAULT_COLS / 5));
  const [randomSeed, setRandomSeed] = useState("");
  const [busy, setBusy] = useState<"generate" | "simulation" | "compare" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [tool, setTool] = useState<EditTool>("select");
  const [algorithms, setAlgorithms] = useState<string[]>([]);
  const [selectedAlgorithm, setSelectedAlgorithm] = useState("");
  const [algorithmError, setAlgorithmError] = useState<string | null>(null);
  const [returnToStart, setReturnToStart] = useState(false);
  const [comparison, setComparison] = useState<Comparison[] | null>(null);
  const [benchmarkResults, setBenchmarkResults] = useState<BenchmarkResultDTO[]>([]);
  const [savedBoards, setSavedBoards] = useState<SavedBoard[]>([]);
  const [boardName, setBoardName] = useState("");
  const [selectedBoard, setSelectedBoard] = useState("");
  const [boardStorageError, setBoardStorageError] = useState<string | null>(null);
  const [boardStorageBusy, setBoardStorageBusy] = useState(true);

  const snapshot = useMemo(() => ({
    cols: board.cols, rows: board.rows, activeVertices: board.activeVertices,
    walls: board.walls, startPoints: board.startPoints,
  }), [board.cols, board.rows, board.activeVertices, board.walls, board.startPoints]);

  const loadAlgorithms = useCallback(async () => {
    try {
      const response = await getAlgorithms();
      setAlgorithmError(null);
      const available: string[] = variants.filter((variant) => response.algorithms.includes(variant.id)).map((variant) => variant.id);
      setAlgorithms(available);
      setSelectedAlgorithm((current) => available.includes(current) ? current : available[0] || "");
      if (available.length === 0) setAlgorithmError("Serwer nie udostępnia żadnych wariantów.");
    } catch {
      setAlgorithmError("Nie udało się pobrać algorytmów. Sprawdź połączenie z serwerem.");
    }
  }, []);

  // Loading is asynchronous; state updates occur after the server responds.
  // eslint-disable-next-line react-hooks/exhaustive-deps, react/set-state-in-effect
  useEffect(() => { void loadAlgorithms(); }, [loadAlgorithms]);
  useEffect(() => {
    listBoards().then(setSavedBoards)
      .catch(() => setBoardStorageError("Nie udało się odczytać zapisanych plansz z przeglądarki."))
      .finally(() => setBoardStorageBusy(false));
  }, []);

  const handleSaveBoard = async () => {
    const name = boardName.trim();
    if (!name) return;
    setBoardStorageBusy(true);
    setBoardStorageError(null);
    const saved: SavedBoard = {
      name, cols: snapshot.cols, rows: snapshot.rows,
      activeVertices: Array.from(snapshot.activeVertices), walls: Array.from(snapshot.walls),
      startPoints: Array.from(snapshot.startPoints),
    };
    try {
      await saveBoard(saved);
      setSavedBoards((previous) => [...previous, saved].sort((a, b) => a.name.localeCompare(b.name)));
      setSelectedBoard(name);
      setBoardName("");
    } catch (e) {
      setBoardStorageError(e instanceof DOMException && e.name === "ConstraintError"
        ? "Plansza o tej nazwie już istnieje. Wybierz inną nazwę."
        : "Nie udało się zapisać planszy w przeglądarce.");
    } finally { setBoardStorageBusy(false); }
  };

  const handleLoadBoard = () => {
    const saved = savedBoards.find((item) => item.name === selectedBoard);
    if (!saved || !window.confirm("Wczytanie zastąpi bieżącą planszę. Kontynuować?")) return;
    board.load(saved);
    setBoardStorageError(null);
  };

  const handleDeleteBoard = async () => {
    if (!selectedBoard || !window.confirm(`Usunąć zapisaną planszę „${selectedBoard}”?`)) return;
    setBoardStorageBusy(true);
    setBoardStorageError(null);
    try {
      await deleteBoard(selectedBoard);
      setSavedBoards((previous) => previous.filter((item) => item.name !== selectedBoard));
      setSelectedBoard("");
    } catch { setBoardStorageError("Nie udało się usunąć zapisanej planszy."); }
    finally { setBoardStorageBusy(false); }
  };

  const handleGenerate = async () => {
    if (!validRandomSettings) return;
    if (board.activeVertices.size > 0 && !window.confirm("Generowanie zastąpi bieżącą planszę. Kontynuować?")) return;
    setBusy("generate");
    setError(null);
    try {
      const generated = await generateRandomBoard(randomBoardSize, randomObstaclePercent, randomRobotCount, randomSeed === "" ? undefined : Number(randomSeed));
      board.load({ name: "", ...generated.grid, startPoints: generated.startPoints });
    } catch (e) { setError(e instanceof Error ? e.message : "Nie udało się wygenerować planszy."); }
    finally { setBusy(null); }
  };

  const canRun = board.activeVertices.size > 0 && board.startPoints.size > 0 && busy === null;
  const grid = () => ({
    cols: board.cols, rows: board.rows,
    activeVertices: Array.from(board.activeVertices), walls: Array.from(board.walls),
  });

  const handleRun = async () => {
    if (!canRun || !selectedAlgorithm) return;
    setBusy("simulation");
    setError(null);
    try {
      const response = await runSimulation(grid(), Array.from(board.startPoints), selectedAlgorithm, returnToStart);
      simulation.start(response);
      setMode("simulation");
    } catch (e) { setError(e instanceof Error ? displayAlgorithmError(e.message) : "Nie udało się uruchomić symulacji."); }
    finally { setBusy(null); }
  };

  const handleCompare = async () => {
    if (!canRun) return;
    setBusy("compare");
    setError(null);
    const currentGrid = grid();
    const starts = Array.from(board.startPoints);
    try {
      const results: Comparison[] = [];
      for (const algorithm of algorithms) {
        const start = performance.now();
        try {
          const response = await runSimulation(currentGrid, starts, algorithm, returnToStart);
          results.push({ algorithm, elapsed: performance.now() - start, metrics: response.metrics });
        } catch (e) {
          throw new Error(`${algorithmLabel(algorithm)}: ${e instanceof Error ? displayAlgorithmError(e.message) : "Błąd obliczeń"}`);
        }
      }
      setComparison(results);
    } catch (e) { setError(e instanceof Error ? e.message : "Nie udało się porównać algorytmów."); }
    finally { setBusy(null); }
  };

  const enterEdit = () => {
    setDraftCols(board.cols);
    setDraftRows(board.rows);
    setTool("select");
    setMode("edit");
  };
  const validSize = (value: number) => Number.isInteger(value) && value >= 2 && value <= 300;
  const randomActiveCells = randomBoardSize * randomBoardSize - Math.floor(randomBoardSize * randomBoardSize * randomObstaclePercent / 100);
  const validRandomSettings = validSize(randomBoardSize) &&
    Number.isInteger(randomObstaclePercent) && randomObstaclePercent >= 0 && randomObstaclePercent <= 90 &&
    Number.isInteger(randomRobotCount) && randomRobotCount >= 1 && randomRobotCount <= randomActiveCells &&
    (randomSeed === "" || (/^-?\d+$/.test(randomSeed) && Number.isSafeInteger(Number(randomSeed))));

  return (
    <div className="app">
      <header className="topbar">
        <div><span className="brand-mark">▦</span><strong>Grid Route Optimizer</strong></div>
        <span className="topbar-context">{mode === "edit" ? "Edytor planszy" : mode === "simulation" ? "Symulacja" : mode === "testing" ? "Testy porównawcze" : "Planowanie tras"}</span>
      </header>
      <div className="workspace">
        {mode === "testing" ? <BenchmarkPanel key={algorithms.join(",")} algorithms={algorithms} algorithmError={algorithmError} onRetryAlgorithms={loadAlgorithms} onClose={() => setMode("menu")} results={benchmarkResults} setResults={setBenchmarkResults} /> : <>
        <aside className="side-panel">
          {mode === "menu" && <>
            <div className="tabs" role="tablist" aria-label="Ustawienia">
              <button role="tab" aria-selected={tab === "board"} onClick={() => { setTab("board"); setError(null); }}>1. Plansza</button>
              <button role="tab" aria-selected={tab === "run"} onClick={() => { setTab("run"); setError(null); }}>2. Obliczenia</button>
            </div>
          <button className="test-mode-button" onClick={() => setMode("testing")} disabled={busy !== null}>Otwórz moduł testów porównawczych</button>
            {tab === "board" ? <>
              <section>
                <h2>Przygotuj planszę</h2>
                <p className="hint">Utwórz planszę ręcznie lub wygeneruj ją losowo.</p>
                <button className="primary-button" onClick={enterEdit} disabled={busy !== null}>Edytuj planszę</button>
                <div className="board-summary">{board.cols} × {board.rows} <span>•</span> {board.activeVertices.size} pól <span>•</span> {board.startPoints.size} startów</div>
              </section>
              <section>
                <h2>Losowa plansza</h2>
                <label>Rozmiar (n × n)<input type="number" min={2} max={300} value={randomBoardSize} onChange={(e) => setRandomBoardSize(Number(e.target.value))} disabled={busy !== null} /></label>
                <label>Przeszkody (%)<input type="number" min={0} max={90} value={randomObstaclePercent} onChange={(e) => setRandomObstaclePercent(Number(e.target.value))} disabled={busy !== null} /></label>
                <label>Liczba robotów<input type="number" min={1} max={randomActiveCells} value={randomRobotCount} onChange={(e) => setRandomRobotCount(Number(e.target.value))} disabled={busy !== null} /></label>
                <label>Ziarno (opcjonalne)<input type="number" value={randomSeed} onChange={(e) => setRandomSeed(e.target.value)} disabled={busy !== null} /></label>
                <button onClick={handleGenerate} disabled={busy !== null || !validRandomSettings}>{busy === "generate" ? "Generowanie…" : "Generuj planszę"}</button>
                <p className="hint">Przeszkody: 0–90% pól, ściany: około 5% dostępnych przejść. Robotów nie może być więcej niż aktywnych pól. Ziarno pozwala odtworzyć planszę; puste pole wybiera je automatycznie.</p>
              </section>
              <section>
                <h2>Zapisane plansze</h2>
                <input type="text" aria-label="Nazwa planszy" placeholder="Nazwa planszy" value={boardName} onChange={(e) => setBoardName(e.target.value)} disabled={boardStorageBusy || busy !== null} />
                <button onClick={handleSaveBoard} disabled={!boardName.trim() || boardStorageBusy || busy !== null}>Zapisz bieżącą planszę</button>
                <select aria-label="Zapisane plansze" value={selectedBoard} onChange={(e) => setSelectedBoard(e.target.value)} disabled={boardStorageBusy || savedBoards.length === 0 || busy !== null}>
                  <option value="">Wybierz zapisaną planszę</option>
                  {savedBoards.map((saved) => <option key={saved.name} value={saved.name}>{saved.name}</option>)}
                </select>
                <div className="button-row"><button onClick={handleLoadBoard} disabled={!selectedBoard || boardStorageBusy || busy !== null}>Wczytaj</button><button onClick={handleDeleteBoard} disabled={!selectedBoard || boardStorageBusy || busy !== null}>Usuń</button></div>
                <p className="hint">Plansze są zapisywane lokalnie w przeglądarce.</p>
                {boardStorageError && <p className="error" role="alert">{boardStorageError}</p>}
              </section>
              <button className="next-button" onClick={() => setTab("run")}>Przejdź do obliczeń →</button>
            </> : <>
              <section>
                <h2>Ustawienia obliczeń</h2>
                <label className="stacked">Algorytm
                  <select value={selectedAlgorithm} disabled={algorithms.length === 0 || busy !== null} onChange={(e) => setSelectedAlgorithm(e.target.value)}>
                    {algorithms.length === 0 ? <option value="">Brak algorytmów</option> : algorithms.map((name) => <option key={name} value={name}>{algorithmLabel(name)}</option>)}
                  </select>
                </label>
                {algorithmError && <><p className="error" role="alert">{algorithmError}</p><button onClick={loadAlgorithms}>Spróbuj ponownie</button></>}
                <label className="check-label"><input type="checkbox" checked={returnToStart} disabled={busy !== null} onChange={(e) => setReturnToStart(e.target.checked)} /> Powrót do punktu startowego</label>
              </section>
              <section>
                <h2>Wyniki</h2>
                <button className="primary-button" onClick={handleRun} disabled={!canRun || !selectedAlgorithm}>{busy === "simulation" ? "Obliczanie…" : "Uruchom symulację"}</button>
                <button onClick={handleCompare} disabled={!canRun || algorithms.length === 0}>{busy === "compare" ? "Porównywanie…" : "Porównaj algorytmy"}</button>
                <p className="hint">Porównanie uruchamia dostępne warianty na tej samej planszy, bez odtwarzania tras.</p>
                {!canRun && busy === null && <p className="hint">Najpierw zaznacz pola i dodaj przynajmniej jeden punkt startowy.</p>}
              </section>
            </>}
            {error && <p className="error" role="alert">{error}</p>}
          </>}

          {mode === "edit" && <>
            <section><h2>Edytor planszy</h2><p className="hint">Zaznacz pola i ściany, przeciągając lewym przyciskiem myszy. Prawym przyciskiem przesuwaj widok.</p>
              <div className="button-row"><button className={tool === "select" ? "primary-button" : undefined} onClick={() => setTool("select")}>Pola i ściany</button><button className={tool === "start" ? "primary-button" : undefined} onClick={() => setTool("start")}>Punkty startowe</button></div>
              <p className="hint">Punkty startowe dodawaj na aktywnych polach.</p>
            </section>
            <section><h2>Rozmiar planszy</h2>
              <label>Kolumny<input type="number" min={2} max={300} value={draftCols} onChange={(e) => setDraftCols(Number(e.target.value))} /></label>
              <label>Wiersze<input type="number" min={2} max={300} value={draftRows} onChange={(e) => setDraftRows(Number(e.target.value))} /></label>
              <button disabled={!validSize(draftCols) || !validSize(draftRows)} onClick={() => board.resize(draftCols, draftRows)}>Zmień rozmiar</button>
              <p className="hint">Pola pozostają na swoich miejscach. Zmniejszenie usuwa elementy poza nową granicą.</p>
            </section>
            <section><h2>Legenda</h2><ul className="legend"><li><span className="swatch swatch-active" /> Aktywne pole</li><li><span className="swatch swatch-wall" /> Ściana</li><li><span className="swatch swatch-start" /> Punkt startowy</li></ul></section>
            <button className="primary-button" onClick={() => { setMode("menu"); setTab("run"); }}>Gotowe</button>
          </>}

          {mode === "simulation" && <>
            <section><h2>Odtwarzanie</h2><p className="hint">{algorithmLabel(simulation.algorithm)}</p><p className="step-count">Krok {simulation.step} / {simulation.maxStep}</p>
              <div className="button-row"><button onClick={simulation.skipToStart}>Do początku</button><button onClick={simulation.skipToEnd}>Do końca</button></div>
              <div className="button-row"><button onClick={simulation.stepBackward} disabled={simulation.step === 0}>← Wstecz</button><button onClick={simulation.stepForward} disabled={simulation.step >= simulation.maxStep}>Dalej →</button></div>
              <button className="primary-button" onClick={simulation.togglePlay} disabled={simulation.step >= simulation.maxStep && !simulation.isPlaying}>{simulation.isPlaying ? "Pauza" : "Odtwarzaj"}</button>
              <label className="stacked">Szybkość: {simulation.speed} kroków/s<input type="range" min={1} max={50} value={simulation.speed} onChange={(e) => simulation.setSpeed(Number(e.target.value))} /></label>
              <button onClick={() => { simulation.stop(); setMode("menu"); setTab("run"); }}>Zakończ symulację</button>
            </section>
            {simulation.metrics && <section><h2>Statystyki</h2><dl className="metrics"><div><dt>Makespan</dt><dd>{simulation.metrics.makespan}</dd></div><div><dt>Łączna długość</dt><dd>{simulation.metrics.totalLength}</dd></div><div><dt>Trasy</dt><dd>{simulation.metrics.numberOfRoutes}</dd></div><div><dt>Dolne ograniczenie</dt><dd>{simulation.metrics.lowerBound}</dd></div><div><dt>Odstęp</dt><dd>{(simulation.metrics.gap * 100).toFixed(1)}%</dd></div><div><dt>Pokrycie</dt><dd>{(simulation.metrics.coverageRatio * 100).toFixed(1)}%</dd></div></dl></section>}
          </>}
        </aside>
        <main className="grid-area" aria-label="Plansza">
          <GridCanvas ref={canvasRef} snapshot={snapshot} editable={mode === "edit"} tool={tool} simulation={mode === "simulation" ? simulation.snapshot : null} onVertexPaint={board.setVertexActive} onEdgePaint={board.setWallActive} onStartPointPaint={board.setStartPointActive} />
          <div className="canvas-toolbar" aria-label="Sterowanie widokiem"><button onClick={() => canvasRef.current?.zoomIn()} aria-label="Powiększ">+</button><button onClick={() => canvasRef.current?.zoomOut()} aria-label="Pomniejsz">−</button><button onClick={() => canvasRef.current?.fitToGrid()}>Dopasuj</button><button onClick={() => canvasRef.current?.resetView()}>Reset</button></div>
        </main>
        </>}
      </div>
      {comparison && <ComparisonDialog results={comparison} onClose={() => setComparison(null)} />}
    </div>
  );
}

export default App;
