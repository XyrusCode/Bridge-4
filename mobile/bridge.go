// Package mobile provides a gomobile-safe API over the Bridge-4 core engine.
//
// All exported types and functions in this package must satisfy gomobile's
// strict FFI rules: only primitive types, string, []byte, and error may cross
// the Go→Java/Kotlin boundary. Richer data (peer lists, file listings) is
// serialised to JSON strings so the constraint is satisfied.
//
// Build the Android .aar with:
//
//	cd mobile
//	gomobile bind -target android -androidapi 21 -o ../android/app/libs/bridge4.aar .
package mobile

// Phase 3 implementation lives here.
// Placeholder keeps the module non-empty so `go build ./...` succeeds.
