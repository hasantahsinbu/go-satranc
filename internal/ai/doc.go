// Package ai implements the built-in chess engine: iterative-deepening
// alpha-beta search with quiescence, null-move and SEE pruning, a
// Polyglot opening book, difficulty personas, the UCI protocol surface
// (RunUCI) and tablebase probing/generation. Every move it returns is
// revalidated against internal/chess legality by callers.
package ai
