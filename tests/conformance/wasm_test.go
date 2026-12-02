// Wasm end-to-end: real wasip1 fixture behind wazero + real SQLite.
// Also records cold/warm latency and host peak RSS into measurements.json.
package conformance

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krismeister/gongsho-v2/internal/host"
)

var buildOnce sync.Once
var fixtureWasm []byte
var faultWasm []byte
var buildErr error

func buildGuest(t *testing.T, pkg, out string) []byte {
	t.Helper()
	buildOnce.Do(func() {})
	cmd := exec.Command("go", "build", "-trimpath", "-o", out, pkg)
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", pkg, err, out)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func guests(t *testing.T) (fixture, fault []byte) {
	t.Helper()
	dir := t.TempDir()
	return buildGuest(t, "github.com/krismeister/gongsho-v2/cmd/fixture-api", filepath.Join(dir, "fixture.wasm")),
		buildGuest(t, "github.com/krismeister/gongsho-v2/cmd/fault-guest", filepath.Join(dir, "fault.wasm"))
}

func TestWasmHealthEnvelope(t *testing.T) {
	fixture, _ := guests(t)
	path, _ := openTestDB(t, true)
	r, err := host.NewRunner(context.Background(), fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close(context.Background())
	res, err := r.Invoke(context.Background(),
		host.RequestEnvelope("GET", "/health", "", nil, nil, "req_health"),
		path, testScope("req_health"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 {
		t.Fatalf("status=%d body=%s", res.Status, res.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(res.Body, &body); err != nil || body["status"] != "ok" {
		t.Fatalf("bad health body: %s", res.Body)
	}
}

func TestWasmInsertReadbackLog(t *testing.T) {
	fixture, _ := guests(t)
	path, _ := openTestDB(t, true)
	r, err := host.NewRunner(context.Background(), fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close(context.Background())
	payload, _ := json.Marshal(map[string]string{"name": "via-wasm"})
	res, err := r.Invoke(context.Background(),
		host.RequestEnvelope("POST", "/products", "", map[string][]string{"Content-Type": {"application/json"}}, payload, "req_e2e"),
		path, testScope("req_e2e"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 201 {
		t.Fatalf("status=%d body=%s", res.Status, res.Body)
	}
	var created map[string]any
	if err := json.Unmarshal(res.Body, &created); err != nil {
		t.Fatal(err)
	}
	if created["name"] != "via-wasm" || created["id"] == nil {
		t.Fatalf("bad create body: %s", res.Body)
	}
	found := false
	for _, e := range res.Logs {
		if e.Msg == "product created" {
			found = true
		}
	}
	if !found {
		t.Fatalf("guest log.write missing in journal: %+v", res.Logs)
	}
}

func TestWasmFaultContainment(t *testing.T) {
	_, fault := guests(t)
	path, _ := openTestDB(t, true)
	r, err := host.NewRunner(context.Background(), fault)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close(context.Background())

	// Trap: guest panics; host survives and reports the trap.
	if _, err := r.Invoke(context.Background(),
		host.RequestEnvelope("GET", "/fault/trap", "", nil, nil, "req_trap"),
		path, testScope("req_trap")); err == nil {
		t.Fatal("trap unexpectedly clean")
	}

	// Hang: deadline interrupts the instance; the runtime survives.
	hangCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := r.Invoke(hangCtx,
		host.RequestEnvelope("GET", "/fault/loop", "", nil, nil, "req_loop"),
		path, testScope("req_loop")); err == nil {
		t.Fatal("infinite loop unexpectedly returned")
	}

	// OOM over the 128 MiB cap: contained, host alive.
	if _, err := r.Invoke(context.Background(),
		host.RequestEnvelope("GET", "/fault/oom", "", nil, nil, "req_oom"),
		path, testScope("req_oom")); err == nil {
		t.Fatal("256MiB alloc unexpectedly fit in 128MiB")
	}

	// Bad pointer: host refuses, guest reports clean failure, host alive.
	res, err := r.Invoke(context.Background(),
		host.RequestEnvelope("GET", "/fault/badptr", "", nil, nil, "req_badptr"),
		path, testScope("req_badptr"))
	if err != nil {
		t.Fatalf("host died on bad pointer: %v", err)
	}
	if res.Status != 200 || !strings.Contains(string(res.Body), "failed-cleanly") {
		t.Fatalf("badptr mishandled: status=%d body=%s", res.Status, res.Body)
	}
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(p * float64(len(sorted)-1))
	return sorted[i]
}

func peakRSSkB() int64 {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				n, _ := strconv.ParseInt(f[1], 10, 64)
				return n
			}
		}
	}
	return -1
}

func moduleVersion(path string) string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, m := range bi.Deps {
			if m.Path == path {
				return m.Version
			}
		}
	}
	return "unknown"
}

func gitSHA() string {
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func TestMeasurements(t *testing.T) {
	if testing.Short() {
		t.Skip("measurements need full runs")
	}
	fixture, _ := guests(t)
	newDB := func(t *testing.T) string {
		path, _ := openTestDB(t, true)
		return path
	}

	const coldN = 5
	cold := make([]float64, 0, coldN)
	for i := 0; i < coldN; i++ {
		start := time.Now()
		r, err := host.NewRunner(context.Background(), fixture)
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.Invoke(context.Background(),
			host.RequestEnvelope("GET", "/health", "", nil, nil, "req_cold"),
			newDB(t), testScope("req_cold"))
		r.Close(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		cold = append(cold, float64(time.Since(start).Microseconds())/1000)
	}

	ctx := context.Background()
	r, err := host.NewRunner(ctx, fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close(ctx)
	const warmN = 50
	warm := make([]float64, 0, warmN)
	for i := 0; i < warmN; i++ {
		start := time.Now()
		_, err := r.Invoke(ctx,
			host.RequestEnvelope("GET", "/health", "", nil, nil, "req_warm"),
			newDB(t), testScope("req_warm"))
		if err != nil {
			t.Fatal(err)
		}
		warm = append(warm, float64(time.Since(start).Microseconds())/1000)
	}
	sort.Float64s(cold)
	sort.Float64s(warm)

	report := map[string]any{
		"toolchain": map[string]string{
			"go_version":     runtime.Version(),
			"wazero_version": moduleVersion("github.com/tetratelabs/wazero"),
			"sqlite_driver":  moduleVersion("modernc.org/sqlite"),
			"sdk_commit":     gitSHA(),
			"recorded_utc":   time.Now().UTC().Format(time.RFC3339),
		},
		"notes": "Host-process timings; guest memory capped at 128MiB. No capacity targets claimed.",
		"fixture_health_ms": map[string]float64{
			"cold_n": float64(coldN), "cold_p50": percentile(cold, 0.5), "cold_p95": percentile(cold, 0.95),
			"warm_n": float64(warmN), "warm_p50": percentile(warm, 0.5), "warm_p95": percentile(warm, 0.95),
		},
		"host_peak_rss_kb": peakRSSkB(),
	}
	raw, _ := json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile("measurements.json", raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("measurements: %s", raw)
}
