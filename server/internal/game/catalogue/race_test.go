//go:build race

package catalogue

// raceDetector is set when tests run under -race, which makes the
// engines many times slower; the long rule checks then play shorter
// games. The rules themselves are covered in full by the runs without it.
const raceDetector = true
