import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import "./App.css";
import { generateRandomBoard, getAlgorithms, runSimulation } from "./api/simulationApi";
import { GridCanvas, type GridCanvasHandle } from "./components/GridCanvas";
import { GridCanvas3D } from "./components/GridCanvas3D";
import type { EditTool } from "./rendering/GridRenderer";
import { deleteBoard, listBoards, saveBoard, type SavedBoard } from "./state/boardStorage";
import { useBoardState } from "./state/useBoardState";
import { useSimulation } from "./state/useSimulation";

const DEFAULT_COLS = 24;
const DEFAULT_ROWS = 16;
const DEFAULT_DEPTH = 8;

type Mode = "menu" | "edit" | "simulation";
type ViewMode = "2d" | "3d";

function App() {
  const board = useBoardState(DEFAULT_COLS, DEFAULT_ROWS);
  const loadBoard = board.load;
  const simulation = useSimulation();
  const canvasRef = useRef<GridCanvasHandle>(null);
  const [backendStatus, setBackendStatus] = useState("Nie sprawdzono");
  const [mode, setMode] = useState<Mode>("menu");
  const [viewMode, setViewMode] = useState<ViewMode>("2d");
  const [randomBoardSize, setRandomBoardSize] = useState(DEFAULT_COLS);
  const [isGeneratingBoard, setIsGeneratingBoard] = useState(false);
  const [randomBoardError, setRandomBoardError] = useState<string | null>(null);
  const [tool, setTool] = useState<EditTool>("select");
  const [algorithms, setAlgorithms] = useState<string[]>([]);
  const [selectedAlgorithm, setSelectedAlgorithm] = useState("");
  const [returnToStart, setReturnToStart] = useState(false);
  const [isStartingSimulation, setIsStartingSimulation] = useState(false);
  const [simulationError, setSimulationError] = useState<string | null>(null);
  const [savedBoards, setSavedBoards] = useState<SavedBoard[]>([]);
  const [boardName, setBoardName] = useState("");
  const [selectedBoard, setSelectedBoard] = useState("");
  const [boardStorageError, setBoardStorageError] = useState<string | null>(null);
  const [boardStorageBusy, setBoardStorageBusy] = useState(true);

  const snapshot = useMemo(
    () => ({
      cols: board.cols,
      rows: board.rows,
      activeVertices: board.activeVertices,
      walls: board.walls,
      startPoints: board.startPoints,
    }),
    [board.cols, board.rows, board.activeVertices, board.walls, board.startPoints],
  );

  const dimensions3D = useMemo(
    () => ({ cols: board.cols, rows: board.rows, depth: DEFAULT_DEPTH }),
    [board.cols, board.rows],
  );

  useEffect(() => {
    getAlgorithms()
      .then((response) => {
        setAlgorithms(response.algorithms);
        setSelectedAlgorithm((current) => current || response.algorithms[0] || "");
      })
      .catch((error) => console.error("Failed to load algorithms", error));
  }, []);

  useEffect(() => {
    listBoards()
      .then(setSavedBoards)
      .catch(() => setBoardStorageError("Nie udało się odczytać zapisanych plansz z przeglądarki."))
      .finally(() => setBoardStorageBusy(false));
  }, []);

  const handleSaveBoard = useCallback(async () => {
    const name = boardName.trim();
    if (!name) return;
    setBoardStorageBusy(true);
    setBoardStorageError(null);
    const saved: SavedBoard = {
      name,
      cols: snapshot.cols,
      rows: snapshot.rows,
      activeVertices: Array.from(snapshot.activeVertices),
      walls: Array.from(snapshot.walls),
      startPoints: Array.from(snapshot.startPoints),
    };
    try {
      await saveBoard(saved);
      setSavedBoards((previous) => [...previous, saved].sort((a, b) => a.name.localeCompare(b.name)));
      setSelectedBoard(name);
      setBoardName("");
    } catch (error) {
      setBoardStorageError(
        error instanceof DOMException && error.name === "ConstraintError"
          ? "Plansza o tej nazwie już istnieje. Wybierz inną nazwę."
          : "Nie udało się zapisać planszy w przeglądarce.",
      );
    } finally {
      setBoardStorageBusy(false);
    }
  }, [boardName, snapshot]);

  const handleLoadBoard = useCallback(() => {
    const saved = savedBoards.find((item) => item.name === selectedBoard);
    if (!saved) return;
    if (!window.confirm("Wczytanie zastąpi bieżącą planszę. Kontynuować?")) return;
    loadBoard(saved);
    setBoardStorageError(null);
  }, [savedBoards, selectedBoard, loadBoard]);

  const handleGenerateRandomBoard = useCallback(async () => {
    if (!Number.isInteger(randomBoardSize) || randomBoardSize < 2 || randomBoardSize > 300) return;
    setIsGeneratingBoard(true);
    setRandomBoardError(null);
    try {
      const generated = await generateRandomBoard(randomBoardSize);
      loadBoard({
        name: `random-${randomBoardSize}`,
        cols: generated.grid.cols,
        rows: generated.grid.rows,
        activeVertices: generated.grid.activeVertices,
        walls: generated.grid.walls,
        startPoints: generated.startPoints,
      });
      setViewMode("2d");
    } catch (error) {
      setRandomBoardError(error instanceof Error ? error.message : "Nie udało się wygenerować planszy.");
    } finally {
      setIsGeneratingBoard(false);
    }
  }, [randomBoardSize, loadBoard]);

  const handleDeleteBoard = useCallback(async () => {
    if (!selectedBoard || !window.confirm(`Usunąć zapisaną planszę „${selectedBoard}”?`)) return;
    setBoardStorageBusy(true);
    setBoardStorageError(null);
    try {
      await deleteBoard(selectedBoard);
      setSavedBoards((previous) => previous.filter((item) => item.name !== selectedBoard));
      setSelectedBoard("");
    } catch {
      setBoardStorageError("Nie udało się usunąć zapisanej planszy.");
    } finally {
      setBoardStorageBusy(false);
    }
  }, [selectedBoard]);

  const exitEditMode = useCallback(() => {
    setTool("select");
    setMode("menu");
  }, []);

  const is3D = viewMode === "3d";

  // Editing and simulation of 3D boards are not implemented yet.
  const canRunSimulation =
    !is3D &&
    board.activeVertices.size > 0 && board.startPoints.size > 0 && selectedAlgorithm !== "" && !isStartingSimulation;

  const handleRunSimulation = useCallback(async () => {
    if (!canRunSimulation) return;

    setIsStartingSimulation(true);
    setSimulationError(null);
    try {
      const response = await runSimulation(
        {
          cols: board.cols,
          rows: board.rows,
          activeVertices: Array.from(board.activeVertices),
          walls: Array.from(board.walls),
        },
        Array.from(board.startPoints),
        selectedAlgorithm,
        returnToStart,
      );
      simulation.start(response);
      setMode("simulation");
    } catch (error) {
      setSimulationError(error instanceof Error ? error.message : "Nie udało się uruchomić symulacji");
    } finally {
      setIsStartingSimulation(false);
    }
  }, [
    canRunSimulation,
    board.cols,
    board.rows,
    board.activeVertices,
    board.walls,
    board.startPoints,
    selectedAlgorithm,
    returnToStart,
    simulation,
  ]);

  const handleEndSimulation = useCallback(() => {
    simulation.stop();
    setMode("menu");
  }, [simulation]);

  const checkBackend = useCallback(async () => {
    try {
      const response = await fetch("http://localhost:8080/api/health");

      if (!response.ok) {
        throw new Error("Backend zwrócił błąd");
      }

      const data = await response.json();
      setBackendStatus(data.status);
    } catch (error) {
      console.error(error);
      setBackendStatus("Błąd połączenia");
    }
  }, []);

  return (
    <div className="app">
      <header className="topbar">
        <h1>Grid Route Optimizer</h1>
        <button onClick={checkBackend}>Sprawdź backend</button>
      </header>

      <div className="workspace">
        <aside className="side-panel">
          <section>
            <h2>Tryb</h2>
            <label className="view-switch">
              <span>2D</span>
              <input
                type="checkbox"
                role="switch"
                checked={is3D}
                disabled={mode !== "menu"}
                onChange={(e) => setViewMode(e.target.checked ? "3d" : "2d")}
              />
              <span>3D</span>
            </label>
            {is3D && <p className="hint">Edycja planszy i symulacja w trybie 3D będą dostępne wkrótce.</p>}
          </section>

          {mode === "menu" && (
            <>
              <section>
                <h2>Losowa plansza</h2>
                <label>
                  Rozmiar (n × n)
                  <input
                    type="number"
                    min={2}
                    max={300}
                    step={1}
                    value={randomBoardSize}
                    onChange={(e) => setRandomBoardSize(Number(e.target.value))}
                    disabled={isGeneratingBoard || isStartingSimulation}
                  />
                </label>
                <button
                  className="primary-button"
                  onClick={handleGenerateRandomBoard}
                  disabled={
                    is3D ||
                    isGeneratingBoard ||
                    isStartingSimulation ||
                    !Number.isInteger(randomBoardSize) ||
                    randomBoardSize < 2 ||
                    randomBoardSize > 300
                  }
                >
                  {isGeneratingBoard ? "Generowanie…" : "Generuj planszę"}
                </button>
                <p className="hint">
                  Otwarty pokój z większymi dziurami i nielicznymi ścianami. Punkty startowe są losowe; liczba to
                  zaokrąglone w górę n/5.
                </p>
                {randomBoardError && <p className="hint hint-error" role="alert">{randomBoardError}</p>}
              </section>

              <section>
                <h2>Plansza</h2>
                <button className="primary-button" onClick={() => setMode("edit")} disabled={is3D}>
                  Edytuj planszę
                </button>
              </section>

              <section>
                <h2>Algorytm</h2>
                <select
                  value={selectedAlgorithm}
                  disabled={algorithms.length === 0}
                  onChange={(e) => setSelectedAlgorithm(e.target.value)}
                >
                  {algorithms.length === 0 ? (
                    <option value="">Ładowanie…</option>
                  ) : (
                    algorithms.map((name) => (
                      <option key={name} value={name}>
                        {name}
                      </option>
                    ))
                  )}
                </select>
                <label className="hint">
                  <input
                    type="checkbox"
                    checked={returnToStart}
                    onChange={(e) => setReturnToStart(e.target.checked)}
                  />
                  {" "}Powrót do punktu startowego
                </label>
              </section>

              <section>
                <h2>Zapisane plansze</h2>
                <input
                  type="text"
                  aria-label="Nazwa planszy"
                  placeholder="Nazwa planszy"
                  value={boardName}
                  onChange={(e) => setBoardName(e.target.value)}
                  disabled={is3D || boardStorageBusy || isStartingSimulation}
                />
                <button onClick={handleSaveBoard} disabled={!boardName.trim() || is3D || boardStorageBusy || isStartingSimulation}>
                  Zapisz planszę
                </button>
                <select
                  aria-label="Zapisane plansze"
                  value={selectedBoard}
                  onChange={(e) => setSelectedBoard(e.target.value)}
                  disabled={boardStorageBusy || savedBoards.length === 0 || isStartingSimulation}
                >
                  <option value="">Wybierz planszę</option>
                  {savedBoards.map((saved) => <option key={saved.name} value={saved.name}>{saved.name}</option>)}
                </select>
                <button onClick={handleLoadBoard} disabled={!selectedBoard || is3D || boardStorageBusy || isStartingSimulation}>
                  Wczytaj planszę
                </button>
                <button onClick={handleDeleteBoard} disabled={!selectedBoard || boardStorageBusy || isStartingSimulation}>
                  Usuń zapisaną planszę
                </button>
                <p className="hint">Plansze są przechowywane lokalnie w tej przeglądarce.</p>
                {boardStorageError && <p className="hint hint-error" role="alert">{boardStorageError}</p>}
              </section>

              <section>
                <h2>Symulacja</h2>
                <button onClick={handleRunSimulation} disabled={!canRunSimulation}>
                  {isStartingSimulation ? "Obliczanie…" : "Uruchom symulację"}
                </button>
                {!is3D && !canRunSimulation && !isStartingSimulation && (
                  <p className="hint">Zaznacz kratki i dodaj co najmniej jeden punkt startowy w edytorze.</p>
                )}
                {simulationError && <p className="hint hint-error">{simulationError}</p>}
              </section>
            </>
          )}

          {mode === "edit" && (
            <>
              <section>
                <h2>Edycja planszy</h2>
                <button className="primary-button" onClick={exitEditMode}>
                  Zapisz
                </button>
                <p className="hint">
                  Lewy przycisk myszy: zaznacz/odznacz kratkę lub ścianę (przytrzymaj i przeciągnij, aby zaznaczać wiele
                  naraz). Prawy przycisk: przesuwanie widoku.
                </p>
              </section>

              <section>
                <h2>Punkty startowe</h2>
                <button
                  className={tool === "start" ? "primary-button" : undefined}
                  onClick={() => setTool(tool === "start" ? "select" : "start")}
                >
                  {tool === "start" ? "Zakończ dodawanie" : "Dodaj punkt startowy"}
                </button>
                <p className="hint">Kliknij zaznaczoną kratkę, aby dodać lub usunąć punkt startowy.</p>
              </section>

              <section>
                <h2>Rozmiar kraty</h2>
                <label>
                  Kolumny
                  <input
                    type="number"
                    min={2}
                    max={300}
                    value={board.cols}
                    onChange={(e) => board.resize(Number(e.target.value), board.rows)}
                  />
                </label>
                <label>
                  Wiersze
                  <input
                    type="number"
                    min={2}
                    max={300}
                    value={board.rows}
                    onChange={(e) => board.resize(board.cols, Number(e.target.value))}
                  />
                </label>
              </section>

              <section>
                <h2>Narzędzia (wkrótce)</h2>
                <div className="tool-buttons">
                  <button disabled title="Wkrótce dostępne">
                    Prostokąt
                  </button>
                  <button disabled title="Wkrótce dostępne">
                    Elipsa
                  </button>
                </div>
              </section>
            </>
          )}

          {mode === "simulation" && (
            <>
              <section>
                <h2>Symulacja</h2>
                <p className="hint">Algorytm: {simulation.algorithm}</p>
                <p className="hint">
                  Krok {simulation.step} / {simulation.maxStep}
                </p>
                <div className="tool-buttons">
                  <button onClick={simulation.stepBackward} disabled={simulation.step === 0}>
                    ◀ Wstecz
                  </button>
                  <button onClick={simulation.stepForward} disabled={simulation.step >= simulation.maxStep}>
                    Dalej ▶
                  </button>
                </div>
                <button onClick={simulation.skipToEnd} disabled={simulation.step >= simulation.maxStep}>
                  Przejdź do końca
                </button>
                <button
                  className={simulation.isPlaying ? "primary-button" : undefined}
                  onClick={simulation.togglePlay}
                  disabled={simulation.step >= simulation.maxStep && !simulation.isPlaying}
                >
                  {simulation.isPlaying ? "Pauza" : "Odtwarzaj"}
                </button>
                <label className="speed-label">
                  Szybkość ({simulation.speed} {simulation.speed === 1 ? "krok/s" : "kroki/s"})
                  <input
                    type="range"
                    min={1}
                    max={10}
                    value={simulation.speed}
                    onChange={(e) => simulation.setSpeed(Number(e.target.value))}
                  />
                </label>
                <button onClick={handleEndSimulation}>Zakończ symulację</button>
              </section>

              {simulation.metrics && (
                <section>
                  <h2>Statystyki</h2>
                  <ul className="legend">
                    <li>Trasy: {simulation.metrics.numberOfRoutes}</li>
                    <li>Łączna długość: {simulation.metrics.totalLength}</li>
                    <li>Najdłuższa trasa (makespan): {simulation.metrics.makespan}</li>
                    <li>Dolne ograniczenie: {simulation.metrics.lowerBound}</li>
                    <li>Odstęp od ograniczenia (gap): {(simulation.metrics.gap * 100).toFixed(0)}%</li>
                    <li>Pokryte kratki: {simulation.metrics.coveredVertices}</li>
                    <li>Pokrycie: {(simulation.metrics.coverageRatio * 100).toFixed(0)}%</li>
                  </ul>
                </section>
              )}
            </>
          )}

          <section>
            <h2>Widok</h2>
            <div className="view-buttons">
              <button onClick={() => canvasRef.current?.zoomIn()}>+</button>
              <button onClick={() => canvasRef.current?.zoomOut()}>−</button>
              <button onClick={() => canvasRef.current?.fitToGrid()}>Dopasuj</button>
              <button onClick={() => canvasRef.current?.resetView()}>Reset</button>
            </div>
          </section>

          <section>
            <h2>Legenda</h2>
            <ul className="legend">
              <li>
                <span className="swatch swatch-active" /> Aktywna kratka
              </li>
              <li>
                <span className="swatch swatch-wall" /> Ściana
              </li>
              <li>
                <span className="swatch swatch-start" /> Punkt startowy
              </li>
            </ul>
          </section>
        </aside>

        <main className="grid-area">
          {is3D ? (
            <GridCanvas3D ref={canvasRef} dimensions={dimensions3D} />
          ) : (
            <GridCanvas
              ref={canvasRef}
              snapshot={snapshot}
              editable={mode === "edit"}
              tool={tool}
              simulation={mode === "simulation" ? simulation.snapshot : null}
              onVertexPaint={board.setVertexActive}
              onEdgePaint={board.setWallActive}
              onStartPointPaint={board.setStartPointActive}
            />
          )}
        </main>
      </div>

      <footer className="statusbar">
        <span>Aktywne kratki: {board.activeVertices.size}</span>
        <span>Ściany: {board.walls.size}</span>
        <span>Backend: {backendStatus}</span>
      </footer>
    </div>
  );
}

export default App;