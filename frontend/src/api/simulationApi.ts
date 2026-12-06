import { apiGet, apiPost } from "./client";

// Mirrors backend/internal/api/dto.go — kept in sync manually since the
// project has no shared schema codegen yet.
export interface GridDTO {
  cols: number;
  rows: number;
  activeVertices: string[];
  walls: string[];
}

export interface RouteDTO {
  startPoint: string;
  vertices: string[];
  length: number;
}

export interface MetricsDTO {
  totalLength: number;
  numberOfRoutes: number;
  coveredVertices: number;
  coverageRatio: number;
  makespan: number;
  lowerBound: number;
  gap: number;
}

export interface SimulateResponse {
  algorithm: string;
  routes: RouteDTO[];
  metrics: MetricsDTO;
}

export interface AlgorithmsResponse {
  algorithms: string[];
}

export interface RandomBoardResponse {
  grid: GridDTO;
  startPoints: string[];
}

export interface TestBoardDTO {
  name: string;
  cols: number;
  rows: number;
  activeCells: number;
  robotCount: number;
}

export interface RandomBenchmarkConfig {
  cols: number;
  rows: number;
  obstaclePercent: number;
  robotCount: number;
}

export interface BenchmarkRequest {
  boardName?: string;
  randomBoard?: RandomBenchmarkConfig;
  algorithm: string;
  seedStart: number;
  seedCount: number;
  timeLimitMs: number;
  returnToStart: boolean;
}

export interface BenchmarkResultDTO {
  boardName: string;
  algorithm: string;
  seedCount: number;
  makespanMean: number;
  elapsedSecondsMean: number;
  gapPercentMean: number;
}

export function getAlgorithms(): Promise<AlgorithmsResponse> {
  return apiGet<AlgorithmsResponse>("/api/algorithms");
}

export function getTestBoards(): Promise<{ boards: TestBoardDTO[] }> {
  return apiGet<{ boards: TestBoardDTO[] }>("/api/test-boards");
}

export function runBenchmark(request: BenchmarkRequest, signal?: AbortSignal): Promise<BenchmarkResultDTO> {
  return apiPost<BenchmarkResultDTO>("/api/benchmark", request, signal);
}

export function generateRandomBoard(size: number, obstaclePercent: number, robotCount: number, seed?: number): Promise<RandomBoardResponse> {
  return apiPost<RandomBoardResponse>("/api/boards/random", { size, obstaclePercent, robotCount, seed });
}

export function runSimulation(
  grid: GridDTO,
  startPoints: string[],
  algorithm: string,
  returnToStart: boolean,
): Promise<SimulateResponse> {
  return apiPost<SimulateResponse>("/api/simulate", { grid, startPoints, algorithm, returnToStart });
}
