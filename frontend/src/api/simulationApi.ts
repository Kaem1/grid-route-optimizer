import { apiGet, apiPost } from "./client";

// Mirrors backend/internal/api/dto.go — kept in sync manually since the
// project has no shared schema codegen yet.
export interface GridDTO {
  // Omitted/2 = 2D ("x,y" ids); 3 = 3D ("x,y,z" ids, `depth` layers).
  dimensions?: 2 | 3;
  cols: number;
  rows: number;
  depth?: number;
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

export function getAlgorithms(): Promise<AlgorithmsResponse> {
  return apiGet<AlgorithmsResponse>("/api/algorithms");
}

export function generateRandomBoard(size: number): Promise<RandomBoardResponse> {
  return apiPost<RandomBoardResponse>("/api/boards/random", { size });
}

export function runSimulation(
  grid: GridDTO,
  startPoints: string[],
  algorithm: string,
  returnToStart: boolean,
): Promise<SimulateResponse> {
  return apiPost<SimulateResponse>("/api/simulate", { grid, startPoints, algorithm, returnToStart });
}
