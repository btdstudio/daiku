//go:build check

package main

// The check build is the AC4 self-test of the purego backend (S-0060). It adds
// two modes, chosen by DAIKU_APP_CHECK:
//
//   - launch: print "loaded ms=<n> assets=<n> errors=<n>" once the page has
//     loaded, then quit. A crash shows as an exit with no loaded line.
//   - transport: stream 100 MiB to the page with credit, and probe that an
//     inline script is blocked by the CSP. Print "transport ok ..." or
//     "transport fail ...".
//   - guard: load a page that checks the bound call, the hash and pushState, then
//     navigates to https://example.com/. The page reports back with a POST. Print
//     "guard ok ..." when the report is guard:hash=1:push=1:call=1, else
//     "guard fail ...". The refusal itself is counted by purego-check.sh, which
//     looks for the guard's stderr line.

import (
	"embed"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed check
var checkFS embed.FS

const (
	transportTotal   = 100 << 20 // 104,857,600 bytes
	transportFrame   = 64 << 10
	creditHigh       = 1_000_000 // block above this many unacked bytes
	creditLow        = 250_000   // resume at or below this many
	transportTimeout = 90 * time.Second
	guardTimeout     = 20 * time.Second
	guardReportWant  = "guard:hash=1:push=1:call=1"
)

var (
	checkMode   = os.Getenv("DAIKU_APP_CHECK")
	startedAt   = time.Now()
	assetCount  atomic.Int64
	assetErrors atomic.Int64
	checkFailed atomic.Bool
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush keeps streaming responses working through the wrapper.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// checkMiddleware records each response status, and in transport and guard modes
// serves /__check/* from the embedded check folder. In guard mode it also takes
// the page's POST /__check/report.
func checkMiddleware() application.Middleware {
	return func(next http.Handler) http.Handler {
		sub, _ := fs.Sub(checkFS, "check")
		files := http.StripPrefix("/__check/", http.FileServer(http.FS(sub)))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			switch {
			case checkMode == "guard" && r.Method == http.MethodPost && r.URL.Path == "/__check/report":
				body, _ := io.ReadAll(io.LimitReader(r.Body, 1024))
				sw.WriteHeader(http.StatusNoContent)
				guardReported(string(body))
			case (checkMode == "transport" || checkMode == "guard") && strings.HasPrefix(r.URL.Path, "/__check/"):
				files.ServeHTTP(sw, r)
			default:
				next.ServeHTTP(sw, r)
			}
			if !strings.HasPrefix(r.URL.Path, "/wails/") {
				assetCount.Add(1)
				if sw.status < 200 || sw.status >= 400 {
					assetErrors.Add(1)
				}
			}
		})
	}
}

func installCheck(a *application.App, win *application.WebviewWindow) {
	switch checkMode {
	case "launch":
		var once sync.Once
		win.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) {
			once.Do(func() {
				fmt.Printf("loaded ms=%d assets=%d errors=%d\n",
					time.Since(startedAt).Milliseconds(), assetCount.Load(), assetErrors.Load())
				if assetErrors.Load() > 0 {
					checkFailed.Store(true)
				}
				a.Quit()
			})
		})
	case "transport":
		win.SetURL("/__check/transport.html")
		a.HandleStream("check", func(c *application.StreamConn) { runTransport(a, c) })
		go func() {
			time.Sleep(transportTimeout)
			fmt.Printf("transport fail timeout after %s\n", transportTimeout)
			os.Exit(1)
		}()
	case "guard":
		win.SetURL("/__check/guard.html")
		guardApp = a
		go func() {
			time.Sleep(guardTimeout)
			fmt.Printf("guard fail no report after %s\n", guardTimeout)
			os.Exit(1)
		}()
	case "":
	default:
		fmt.Fprintf(os.Stderr, "unknown DAIKU_APP_CHECK %q\n", checkMode)
		os.Exit(2)
	}
}

var guardApp *application.App

// guardReported prints the guard result for the page's report and quits.
func guardReported(report string) {
	if report == guardReportWant {
		fmt.Printf("guard ok report=%s\n", report)
	} else {
		checkFailed.Store(true)
		fmt.Printf("guard fail report=%s\n", report)
	}
	guardApp.Quit()
}

// runTransport sends transportTotal bytes with credit and reads the page's acks
// (4 bytes, little endian, the running byte count) and its final "done:<probe>:<bytes>".
func runTransport(a *application.App, c *application.StreamConn) {
	defer c.Close()
	start := time.Now()

	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	var acked int
	var done string
	closed := false

	go func() {
		for {
			frame, err := c.Receive()
			mu.Lock()
			if err != nil {
				closed = true
				cond.Broadcast()
				mu.Unlock()
				return
			}
			if len(frame) == 4 {
				if v := int(binary.LittleEndian.Uint32(frame)); v > acked {
					acked = v
				}
			} else {
				done = string(frame)
			}
			cond.Broadcast()
			mu.Unlock()
		}
	}()

	sent, waits := 0, 0
	for sent < transportTotal {
		mu.Lock()
		if sent-acked > creditHigh {
			waits++
			for sent-acked > creditLow && !closed {
				cond.Wait()
			}
		}
		stop := closed
		mu.Unlock()
		if stop {
			break
		}
		n := min(transportFrame, transportTotal-sent)
		frame := make([]byte, n) // Send owns the slice
		for i := range frame {
			frame[i] = byte(sent + i)
		}
		if err := c.Send(frame); err != nil {
			break
		}
		sent += n
	}

	mu.Lock()
	for done == "" && !closed {
		cond.Wait()
	}
	result := done
	mu.Unlock()

	// done:<ran|blocked>:<bytes received by the page>
	parts := strings.Split(result, ":")
	ok := sent == transportTotal && len(parts) == 3 && parts[0] == "done"
	probe, got := "none", "0"
	if ok {
		probe, got = parts[1], parts[2]
		ok = got == fmt.Sprint(transportTotal) && probe == "blocked"
	}
	ms := time.Since(start).Milliseconds()
	if ok {
		fmt.Printf("transport ok bytes=%s ms=%d credit-waits=%d inline-script=%s\n", got, ms, waits, probe)
	} else {
		checkFailed.Store(true)
		fmt.Printf("transport fail sent=%d page-bytes=%s ms=%d credit-waits=%d inline-script=%s\n", sent, got, ms, waits, probe)
	}
	a.Quit()
}

// checkExit is the process exit code: the mode's result decides it.
func checkExit(err error) int {
	if err != nil || checkFailed.Load() {
		return 1
	}
	return 0
}
