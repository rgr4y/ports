// ports — list listening TCP/UDP sockets, or kill the process on a port.
//
// Static, dependency-free on Linux/Android (reads /proc directly).
// On macOS it shells out to lsof (Apple provides no /proc and no static libc).
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// Row is one listening socket.
type Row struct {
	Proto   string // "tcp", "tcp6", "udp", "udp6"
	Port    int
	Addr    string // "*" for wildcard binds
	PidProc string // "PID/name" or "-" when unknown
}

func main() {
	killPort := -1
	noColor, forceColor := false, false
	args := os.Args[1:]

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-k":
			if i+1 >= len(args) {
				fatal("-k requires a port")
			}
			i++
			killPort = parsePort(args[i])
		case "--no-color", "--nocolor":
			noColor = true
		case "--color":
			forceColor = true
		case "-h", "--help":
			usage()
			return
		default:
			if p, ok := parseInlineFlag(args[i], "-k"); ok {
				killPort = parsePort(p)
				continue
			}
			fatalf("unknown argument: %s", args[i])
		}
	}

	rows, err := listRows()
	if err != nil {
		fatalf("%v", err)
	}

	if killPort >= 0 {
		killOnPort(killPort, rows)
		return
	}
	initColor(noColor, forceColor)
	printTable(rows)
}

// parseInlineFlag handles "-k=8080" / "-k8080".
func parseInlineFlag(arg, flag string) (string, bool) {
	if len(arg) <= len(flag) || arg[:len(flag)] != flag {
		return "", false
	}
	rest := arg[len(flag):]
	if rest[0] == '=' {
		rest = rest[1:]
	}
	return rest, true
}

func parsePort(s string) int {
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		fatalf("invalid port: %s", s)
	}
	return p
}

func killOnPort(port int, rows []Row) {
	var matched bool
	for _, r := range rows {
		if r.Port != port {
			continue
		}
		matched = true
		if r.PidProc == "-" {
			fmt.Fprintf(os.Stderr, "Port %d: could not determine PID (try running with sudo/root)\n", port)
			continue
		}
		pidStr := r.PidProc
		if idx := indexByte(pidStr, '/'); idx >= 0 {
			pidStr = pidStr[:idx]
		}
		pid, err := strconv.Atoi(pidStr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Port %d: could not parse PID from %q\n", port, r.PidProc)
			continue
		}
		fmt.Printf("Killing PID %d (%s) on port %d...\n", pid, r.PidProc, port)
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to kill PID %d: %v\n", pid, err)
		}
	}
	if !matched {
		fatalf("No process found listening on port %d", port)
	}
}

func printTable(rows []Row) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Port < rows[j].Port })

	headers := [4]string{"Proto", "Port", "Address", "PID/Process"}
	width := make([]int, 4)
	for i, h := range headers {
		width[i] = len(h)
	}
	plainCells := func(r Row) [4]string {
		return [4]string{r.Proto, strconv.Itoa(r.Port), r.Addr, r.PidProc}
	}
	for _, r := range rows {
		for i, c := range plainCells(r) {
			if len(c) > width[i] {
				width[i] = len(c)
			}
		}
	}

	border := "+"
	for _, w := range width {
		border += repeat('-', w+2) + "+"
	}
	line := dim(border)

	fmt.Println(line)
	var hc [4]string
	for i, h := range headers {
		hc[i] = bold(h)
	}
	printRow(width, headers, hc)
	fmt.Println(line)
	for _, r := range rows {
		plain := plainCells(r)
		colored := [4]string{
			protoColored(r.Proto),
			green(plain[1]),
			dim(r.Addr),
			pidProcColored(r.PidProc),
		}
		printRow(width, plain, colored)
	}
	fmt.Println(line)
}

// printRow pads by the *plain* cell width so invisible ANSI codes in `colored`
// don't throw off column alignment.
func printRow(width []int, plain, colored [4]string) {
	var b strings.Builder
	bar := dim("|")
	b.WriteString(bar)
	for i := 0; i < 4; i++ {
		pad := width[i] - len(plain[i])
		if pad < 0 {
			pad = 0
		}
		b.WriteByte(' ')
		b.WriteString(colored[i])
		b.WriteString(repeat(' ', pad))
		b.WriteByte(' ')
		b.WriteString(bar)
	}
	fmt.Println(b.String())
}

// --- color ---

var useColor bool

func initColor(disable, force bool) {
	if force {
		useColor = true
		return
	}
	if disable || os.Getenv("NO_COLOR") != "" {
		useColor = false
		return
	}
	fi, err := os.Stdout.Stat()
	useColor = err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func colorize(s, code string) string {
	if !useColor || code == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func bold(s string) string  { return colorize(s, "1") }
func dim(s string) string   { return colorize(s, "2") }
func green(s string) string { return colorize(s, "1;32") }

// 256-color codes so v6 gets a distinct adjacent hue (not just "faint", which
// tmux and many terminals drop).
var protoCodes = map[string]string{
	"tcp":  "38;5;51",  // cyan
	"tcp6": "38;5;33",  // blue
	"udp":  "38;5;226", // yellow
	"udp6": "38;5;208", // orange
}

func protoColored(p string) string {
	code, ok := protoCodes[p]
	if !ok {
		code = "36"
	}
	return colorize(p, code)
}

func pidProcColored(pp string) string {
	i := strings.IndexByte(pp, '/')
	if i < 0 {
		return dim(pp) // "-"
	}
	return colorize(pp[:i], "35") + "/" + colorize(pp[i+1:], "34") // pid magenta, name blue
}

func usage() {
	fmt.Println(`ports — list listening sockets or kill the process on a port

Usage:
  ports              list all listening TCP/UDP sockets
  ports -k PORT      send SIGTERM to the process listening on PORT
  ports --no-color   disable ANSI color (also honors NO_COLOR)
  ports --color      force color even when piped
  ports -h           this help`)
}

func repeat(c byte, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = c
	}
	return string(b)
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func fatal(msg string)                  { fmt.Fprintln(os.Stderr, msg); os.Exit(1) }
func fatalf(f string, a ...interface{}) { fmt.Fprintf(os.Stderr, f+"\n", a...); os.Exit(1) }
