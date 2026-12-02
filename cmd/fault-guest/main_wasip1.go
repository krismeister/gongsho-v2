//go:build wasip1

// Fault guest: exercises trap / hang / OOM / bad-pointer containment.
// Each path is driven by request path; the host must survive every one.
package main

import (
	"net/http"
	_ "unsafe"

	"github.com/krismeister/gongsho-v2/sdk/go/app"
)

//go:wasmimport platform_v1 call
func hostCall(reqPtr uint32, reqLen uint32) uint32

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /fault/trap", func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})
	mux.HandleFunc("GET /fault/loop", func(w http.ResponseWriter, r *http.Request) {
		for {
		}
	})
	mux.HandleFunc("GET /fault/oom", func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 256<<20)
		for i := range b {
			b[i] = byte(i)
		}
		_ = app.JSON(w, 200, map[string]int{"len": len(b)})
	})
	mux.HandleFunc("GET /fault/badptr", func(w http.ResponseWriter, r *http.Request) {
		// Forbidden memory access: the host must return 0, never crash.
		if h := hostCall(0xffffff00, 1<<20); h != 0 {
			app.Fail(w, 500, "INTERNAL", "bad pointer unexpectedly accepted")
			return
		}
		_ = app.JSON(w, 200, map[string]string{"transport": "failed-cleanly"})
	})
	_ = app.Run(mux)
}
