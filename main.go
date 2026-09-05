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
	args := os.Args[1:]

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-k":
			if i+1 >= len(args) {
				fatal("-k requires a port")
			}
			i++
			killPort = parsePort(args[i])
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

	headers := []string{"Proto", "Port", "Address", "PID/Process"}
	width := make([]int, 4)
	for i, h := range headers {
		width[i] = len(h)
	}
	cells := func(r Row) []string {
		return []string{r.Proto, strconv.Itoa(r.Port), r.Addr, r.PidProc}
	}
	for _, r := range rows {
		for i, c := range cells(r) {
			if len(c) > width[i] {
				width[i] = len(c)
			}
		}
	}

	line := "+"
	for _, w := range width {
		line += repeat('-', w+2) + "+"
	}
	fmt.Println(line)
	printRow(width, headers)
	fmt.Println(line)
	for _, r := range rows {
		printRow(width, cells(r))
	}
	fmt.Println(line)
}

func printRow(width []int, c []string) {
	fmt.Printf("| %-*s | %-*s | %-*s | %-*s |\n",
		width[0], c[0], width[1], c[1], width[2], c[2], width[3], c[3])
}

func usage() {
	fmt.Println(`ports — list listening sockets or kill the process on a port

Usage:
  ports           list all listening TCP/UDP sockets
  ports -k PORT   send SIGTERM to the process listening on PORT
  ports -h        this help`)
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
