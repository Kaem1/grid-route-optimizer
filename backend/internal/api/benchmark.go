package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"

	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/test_boards"
)

const (
	maxBenchmarkCells = 10000
	maxBenchmarkSeeds = 100
	maxBenchmarkTime  = 30_000
)

func (s *Server) handleTestBoards(w http.ResponseWriter, r *http.Request) {
	s.withCORS(w)
	if s.preflight(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "only GET is supported")
		return
	}

	boards, err := test_boards.LoadAll()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	response := TestBoardsResponse{Boards: make([]TestBoardDTO, 0, len(boards))}
	for _, board := range boards {
		response.Boards = append(response.Boards, TestBoardDTO{
			Name:        board.Name,
			Cols:        board.Grid.Cols,
			Rows:        board.Grid.Rows,
			ActiveCells: len(board.Grid.ActiveVertices),
			RobotCount:  len(board.StartPoints),
		})
	}
	s.writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleBenchmark(w http.ResponseWriter, r *http.Request) {
	s.withCORS(w)
	if s.preflight(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "only POST is supported")
		return
	}

	var req BenchmarkRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := validateBenchmarkRequest(req); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	foundAlgorithm := false
	for _, name := range s.simulation.AlgorithmNames() {
		if name == req.Algorithm {
			foundAlgorithm = true
			break
		}
	}
	if !foundAlgorithm {
		s.writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown algorithm %q", req.Algorithm))
		return
	}

	var boardName string
	var spec grid.GridSpec
	var starts []string
	if req.RandomBoard == nil {
		board, err := test_boards.Load(req.BoardName)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		boardName, spec, starts = board.Name, board.Grid, board.StartPoints
	} else {
		cfg := req.RandomBoard
		boardName = fmt.Sprintf("Losowa %dx%d, %d%% przeszkód, %d %s", cfg.Cols, cfg.Rows, cfg.ObstaclePercent, cfg.RobotCount, robotNoun(cfg.RobotCount))
	}

	var makespanSum, elapsedSum, gapPercentSum float64
	for offset := 0; offset < req.SeedCount; offset++ {
		if err := r.Context().Err(); err != nil {
			s.writeError(w, http.StatusRequestTimeout, "benchmark request was cancelled")
			return
		}
		seed := req.SeedStart + int64(offset)
		runSpec, runStarts := spec, starts
		if req.RandomBoard != nil {
			cfg := req.RandomBoard
			var err error
			runSpec, runStarts, err = grid.GenerateConfiguredRandomBoard(cfg.Cols, cfg.Rows, cfg.ObstaclePercent, cfg.RobotCount, seed)
			if err != nil {
				s.writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		}

		started := time.Now()
		solution, err := s.simulation.SimulateWithOptions(runSpec, runStarts, req.Algorithm, req.ReturnToStart, seed, time.Duration(req.TimeLimitMs)*time.Millisecond)
		elapsed := time.Since(started).Seconds()
		if err != nil {
			s.writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("%s / seed %d: %v", boardName, seed, err))
			return
		}
		makespanSum += float64(solution.Metrics.Makespan)
		elapsedSum += elapsed
		gapPercentSum += solution.Metrics.Gap * 100
	}

	count := float64(req.SeedCount)
	s.writeJSON(w, http.StatusOK, BenchmarkResultDTO{
		BoardName:          boardName,
		Algorithm:          req.Algorithm,
		SeedCount:          req.SeedCount,
		MakespanMean:       makespanSum / count,
		ElapsedSecondsMean: elapsedSum / count,
		GapPercentMean:     gapPercentSum / count,
	})
}

func robotNoun(count int) string {
	lastTwo := count % 100
	last := count % 10
	if count == 1 {
		return "robot"
	}
	if last >= 2 && last <= 4 && (lastTwo < 12 || lastTwo > 14) {
		return "roboty"
	}
	return "robotów"
}

func validateBenchmarkRequest(req BenchmarkRequest) error {
	if (req.BoardName == "") == (req.RandomBoard == nil) {
		return fmt.Errorf("specify exactly one predefined board or random board configuration")
	}
	if req.Algorithm == "" {
		return fmt.Errorf("algorithm is required")
	}
	if req.SeedCount < 1 || req.SeedCount > maxBenchmarkSeeds {
		return fmt.Errorf("seed count must be between 1 and %d", maxBenchmarkSeeds)
	}
	if req.SeedStart > math.MaxInt64-int64(req.SeedCount-1) {
		return fmt.Errorf("seed range overflows")
	}
	if req.TimeLimitMs < 1 || req.TimeLimitMs > maxBenchmarkTime {
		return fmt.Errorf("time limit must be between 1 and %d ms", maxBenchmarkTime)
	}
	if req.RandomBoard != nil {
		cfg := req.RandomBoard
		if cfg.Cols < 2 || cfg.Rows < 2 || cfg.Cols > grid.MaxRandomBoardSize || cfg.Rows > grid.MaxRandomBoardSize ||
			cfg.Cols > maxBenchmarkCells/cfg.Rows {
			return fmt.Errorf("benchmark board must have dimensions between 2 and %d cells total", maxBenchmarkCells)
		}
		if cfg.ObstaclePercent < 0 || cfg.ObstaclePercent > 90 {
			return fmt.Errorf("obstacle percentage must be between 0 and 90")
		}
		total := cfg.Cols * cfg.Rows
		active := total - total*cfg.ObstaclePercent/100
		if cfg.RobotCount < 1 || cfg.RobotCount > active {
			return fmt.Errorf("robot count must be between 1 and %d", active)
		}
	}
	return nil
}
