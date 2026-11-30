package test_boards

import "embed"

// Files contains the hand-authored boards used by the algorithm test command.
//
//go:embed *.txt
var Files embed.FS
