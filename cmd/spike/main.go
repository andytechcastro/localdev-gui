// Command spike: Fyne viability probe (S2 kill-gate). NOT the app.
// Measures RSS with a 200-row Table open + 4 concurrent log streams
// (kubectl logs -f simulation), bounded ring (cota 5000) or unbounded.
// Auto-exits after the load window; prints METRICS lines to stdout.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/ring"
)

var (
		capFlag   = flagInt("-cap", 5000, "ring line cap; 0 = unbounded (no-cota mode)")
	streams   = flagInt("-streams", 4, "concurrent log streams")
	lines     = flagInt("-lines", 50000, "lines per stream")
	rate      = flagInt("-rate", 5000, "target lines/sec per stream")
	hold      = flagInt("-hold", 3, "seconds to keep window open after load")
	svcNames  = []string{"checkout", "gateway", "registry", "worker"}
	spikeData = strings.Repeat("2026-12-05T10:00:00.000Z INFO [app] reconciling deployment generation=7 trace=", 1) // ~95 B/line
)

// minimal flag parsing without importing flag to keep deps identical to app
func flagInt(name string, def int, _ string) int {
	for i, a := range os.Args[1:] {
		if a == name && i+2 < len(os.Args) {
			n, _ := strconv.Atoi(os.Args[i+2])
			return n
		}
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			n, _ := strconv.Atoi(v)
			return n
		}
	}
	return def
}

func vmRSSKiB() int64 {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return -1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "VmRSS:"); ok {
			n, _ := strconv.ParseInt(strings.Fields(rest)[0], 10, 64)
			return n
		}
	}
	return -1
}

func main() {
	a := app.NewWithID("dev.localdev.spike")
	w := a.NewWindow("localdev spike")

	// (a) tabla 200 filas
	tbl := widget.NewTable(func() (int, int) { return 200, 5 },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			o.(*widget.Label).SetText(fmt.Sprintf("r%d c%d", id.Row, id.Col))
		})

	// (b) N rings, uno por stream
	cota := capFlag
	rings := make([]*ring.Ring, streams)
	for i := range rings {
		rings[i] = ring.New(cota) // cota==0 handled below via big cap
	}
	if cota == 0 {
		for i := range rings {
			rings[i] = ring.New(1 << 20) // 1M "cap" = effectively unbounded for this load
		}
	}

	// log view = TextGrid rendering only the visible tail (window into ring)
	logLabel := widget.NewLabel("")

	// RSS sampler: idle baseline then peak under load
	var rssPeak, rssIdle atomic.Int64
	started := make(chan struct{})
	go func() {
		<-started
		for {
			r := vmRSSKiB()
			if r > rssPeak.Load() {
				rssPeak.Store(r)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()

	w.SetContent(container.NewBorder(nil, nil, nil, nil,
		container.NewVSplit(
			container.NewScroll(tbl), container.NewScroll(logLabel))))

	w.Resize(fyne.NewSize(1100, 800))
	w.Show()

	// baseline: window open, no streams yet
	time.Sleep(1500 * time.Millisecond)
	rssIdle.Store(vmRSSKiB())
	close(started)

	// producers: simulate kubectl logs -f at ~rate lines/s
	var pushed atomic.Int64
	done := make(chan struct{}, streams)
	t0 := time.Now()
	for s := range streams {
		go func(s int) {
			interval := time.Second / time.Duration(rate)
			buf := fmt.Sprintf("[%s] ", svcNames[s%len(svcNames)])
			for i := range lines {
				rings[s].Push(buf + spikeData + strconv.Itoa(i))
				pushed.Add(1)
				time.Sleep(interval)
			}
			done <- struct{}{}
		}(s)
	}

	// UI pump: refresh 5x/s, render only visible window of each ring
	quit := make(chan struct{})
	go func() {
		tk := time.NewTicker(200 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
				var b strings.Builder
				for s := range rings {
					fmt.Fprintf(&b, "── %s (retained %d / total %d)\n",
						svcNames[s%len(svcNames)], rings[s].Len(), rings[s].Total())
					for _, l := range rings[s].Tail(40) {
						b.WriteString(l[:min(len(l), 120)])
						b.WriteByte('\n')
					}
				}
				logLabel.SetText(strings.TrimRight(b.String(), "\n"))
			case <-quit:
				return
			}
		}
	}()

	for range streams {
		<-done
	}
	elapsed := time.Since(t0)
	time.Sleep(time.Duration(hold) * time.Second) // hold window open under final load
	close(quit)
	rssFinal := vmRSSKiB()

	fmt.Printf("METRICS mode=%s streams=%d lines=%d rate=%d cota=%d\n",
		map[bool]string{true: "bounded", false: "UNBOUNDED"}[cota > 0], streams, lines, rate, cota)
	fmt.Printf("METRICS pushed_total=%d elapsed=%s l_per_s=%.0f\n",
		pushed.Load(), elapsed.Round(time.Millisecond),
		float64(pushed.Load())/elapsed.Seconds())
	fmt.Printf("METRICS rss_idle_kib=%d rss_peak_kib=%d rss_final_kib=%d\n",
		rssIdle.Load(), rssPeak.Load(), rssFinal)
	fmt.Printf("METRICS rss_idle_mib=%.1f rss_peak_mib=%.1f rss_final_mib=%.1f\n",
		float64(rssIdle.Load())/1024, float64(rssPeak.Load())/1024, float64(rssFinal)/1024)
	for s := range rings {
		fmt.Printf("METRICS ring%d retained=%d total=%d\n", s, rings[s].Len(), rings[s].Total())
	}
	os.Exit(0)
}
