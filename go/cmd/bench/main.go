// Command bench measures start-up time and memory of the packaged Go app on macOS.
//
//	go run ./cmd/bench -exe build/bin/ResistanceScope.app/Contents/MacOS/ResistanceScope -runs 7
//
// The app is started hidden (RS_BACKGROUND=1) so no window takes focus. Times are measured from the moment the process was
// started to the moment the page set each performance mark (rs-shell-ready, rs-overview-ready, rs-organism-ready), exactly
// like docs/go-port/bench/electron-bench.mjs does for the Electron version. Memory is the resident size of the app plus the
// WebKit helper processes that appeared after it started (macOS runs the web view's renderer in separate processes).
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type proc struct {
	pid, ppid int
	rssKB     float64
	comm      string
}

// processes lists every process on the machine with its resident memory.
func processes() []proc {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,rss=,comm=").Output()
	if err != nil {
		return nil
	}
	var all []proc
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		ppid, _ := strconv.Atoi(f[1])
		rss, _ := strconv.ParseFloat(f[2], 64)
		all = append(all, proc{pid, ppid, rss, strings.Join(f[3:], " ")})
	}
	return all
}

func isWebKit(p proc) bool { return strings.Contains(p.comm, "com.apple.WebKit") }

// memory sums the resident memory (MB) of the app, its children, and WebKit helpers that were not running before the app started.
func memory(rootPid int, webkitBefore map[int]bool) (mb float64, count int) {
	all := processes()
	kids := map[int][]proc{}
	for _, p := range all {
		kids[p.ppid] = append(kids[p.ppid], p)
	}
	var total float64
	var walk func(pid int)
	walk = func(pid int) {
		for _, k := range kids[pid] {
			total += k.rssKB
			count++
			walk(k.pid)
		}
	}
	for _, p := range all {
		if p.pid == rootPid {
			total += p.rssKB
			count++
		}
		if isWebKit(p) && !webkitBefore[p.pid] {
			total += p.rssKB
			count++
		}
	}
	walk(rootPid)
	return total / 1024, count
}

type run struct {
	Run       int                `json:"run"`
	MarksMs   map[string]float64 `json:"marksMs"`
	RSSMb     map[string]float64 `json:"rssMb"`
	Processes int                `json:"processes"`
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

func main() {
	exe := flag.String("exe", "", "path to the app binary")
	runs := flag.Int("runs", 7, "number of launches")
	organism := flag.Bool("organism", false, "also let the page switch to the Organism view once (RS_BENCH=1) and report rs-switch-start / rs-organism-ready")
	waitFor := flag.String("marks", "rs-shell-ready", "comma-separated marks to wait for (in order)")
	flag.Parse()
	if *exe == "" {
		fmt.Fprintln(os.Stderr, "usage: bench -exe <binary> [-runs N] [-marks a,b]")
		os.Exit(2)
	}
	marks := strings.Split(*waitFor, ",")
	var results []run
	for i := 1; i <= *runs; i++ {
		before := map[int]bool{}
		for _, p := range processes() {
			if isWebKit(p) {
				before[p.pid] = true
			}
		}
		spawn := time.Now()
		cmd := exec.Command(*exe)
		cmd.Env = append(os.Environ(), "RS_BACKGROUND=1", "RS_METRICS=1")
		if *organism {
			cmd.Env = append(cmd.Env, "RS_BENCH=1")
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		stdout, _ := cmd.StdoutPipe()
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		r := run{Run: i, MarksMs: map[string]float64{}, RSSMb: map[string]float64{}}
		sc := bufio.NewScanner(stdout)
		deadline := time.AfterFunc(90*time.Second, func() { _ = cmd.Process.Kill() })
		next := 0
		for next < len(marks) && sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "RS_MARK ") {
				continue
			}
			var name string
			var pageEpoch float64
			for _, kv := range strings.Fields(line)[1:] {
				k, v, _ := strings.Cut(kv, "=")
				switch k {
				case "name":
					name = v
				case "page_epoch_ms":
					pageEpoch, _ = strconv.ParseFloat(v, 64)
				}
			}
			if name != marks[next] {
				continue
			}
			r.MarksMs[name] = pageEpoch - float64(spawn.UnixMilli())
			time.Sleep(1500 * time.Millisecond) // let it settle before sampling memory
			mb, n := memory(cmd.Process.Pid, before)
			r.RSSMb[name], r.Processes = mb, n
			next++
		}
		deadline.Stop()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		_ = cmd.Wait()
		results = append(results, r)
		time.Sleep(1500 * time.Millisecond)
	}
	warm := results
	if len(results) > 1 {
		warm = results[1:] // run 1 also pays the operating system's cold-cache cost
	}
	med := map[string]float64{}
	for _, m := range marks {
		var ts, rs []float64
		for _, r := range warm {
			ts = append(ts, r.MarksMs[m])
			rs = append(rs, r.RSSMb[m])
		}
		med[m+"_ms"] = median(ts)
		med[m+"_rssMb"] = median(rs)
	}
	var procs []float64
	for _, r := range warm {
		procs = append(procs, float64(r.Processes))
	}
	med["processes"] = median(procs)
	out := map[string]any{"runs": results, "firstRunMs": results[0].MarksMs, "median": med}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}
