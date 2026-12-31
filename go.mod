module github.com/KameowLLC/kameow-term

// Not older than 1.24: Go then leaves web/vendor out of the module, so that
// "go install" fails, and turns some of its security limits off in our binaries.
go 1.25.0

require (
	github.com/creack/pty v1.1.24
	github.com/dop251/goja v0.0.0-20260603125802-cfe4039cb6d7
	github.com/gorilla/websocket v1.5.3
)

require (
	github.com/dlclark/regexp2 v1.11.4 // indirect
	github.com/go-sourcemap/sourcemap v2.1.3+incompatible // indirect
	github.com/google/pprof v0.0.0-20230207041349-798e818bf904 // indirect
	golang.org/x/text v0.39.0 // indirect
)
