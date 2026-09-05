//go:build linux

// Linux/Android: parse /proc directly. No external tools, no cgo.
//
// Socket → PID mapping walks /proc/<pid>/fd and matches "socket:[inode]".
// On Android 10+ and hardened kernels, non-root callers may be blocked from
// reading other processes' /proc/net and /proc/*/fd (SELinux, hidepid,
// qtaguid): ports still lists what it can see and shows "-" for the PID.
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

const (
	tcpListen = 0x0A // TCP_LISTEN
	tcpClose  = 0x07 // state of a bound, unconnected UDP socket
)

type procFile struct {
	path  string
	proto string
	// wantState is the sk_state that means "listening" for this proto.
	wantState int
}

func listRows() ([]Row, error) {
	files := []procFile{
		{"/proc/net/tcp", "tcp", tcpListen},
		{"/proc/net/tcp6", "tcp6", tcpListen},
		{"/proc/net/udp", "udp", tcpClose},
		{"/proc/net/udp6", "udp6", tcpClose},
	}

	type entry struct {
		row   Row
		inode string
	}
	var entries []entry
	wantInodes := map[string]bool{}
	seen := map[string]bool{}

	for _, f := range files {
		fh, err := os.Open(f.path)
		if err != nil {
			continue // proto not available (e.g. no IPv6)
		}
		sc := bufio.NewScanner(fh)
		sc.Scan() // header
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 10 {
				continue
			}
			st, err := strconv.ParseInt(fields[3], 16, 0)
			if err != nil || int(st) != f.wantState {
				continue
			}
			addr, port, ok := parseHexAddr(fields[1])
			if !ok || port == 0 {
				continue
			}
			inode := fields[9]

			key := f.proto + "\t" + strconv.Itoa(port) + "\t" + addr
			if seen[key] {
				continue
			}
			seen[key] = true

			entries = append(entries, entry{
				row:   Row{Proto: f.proto, Port: port, Addr: addr, PidProc: "-"},
				inode: inode,
			})
			if inode != "0" {
				wantInodes[inode] = true
			}
		}
		fh.Close()
	}

	inodePid := mapInodesToProc(wantInodes)
	rows := make([]Row, 0, len(entries))
	for _, e := range entries {
		if pp, ok := inodePid[e.inode]; ok {
			e.row.PidProc = pp
		}
		rows = append(rows, e.row)
	}
	return rows, nil
}

// parseHexAddr decodes "0100007F:1F90" (v4) or a 32-hex v6 address.
func parseHexAddr(s string) (addr string, port int, ok bool) {
	i := strings.IndexByte(s, ':')
	if i < 0 {
		return "", 0, false
	}
	hexIP, hexPort := s[:i], s[i+1:]
	p, err := strconv.ParseInt(hexPort, 16, 32)
	if err != nil {
		return "", 0, false
	}

	var ip net.IP
	switch len(hexIP) {
	case 8:
		ip = decodeLE(hexIP)
	case 32:
		b := make([]byte, 0, 16)
		for w := 0; w < 32; w += 8 {
			b = append(b, decodeLE(hexIP[w:w+8])...)
		}
		ip = net.IP(b)
	default:
		return "", 0, false
	}
	if ip == nil {
		return "", 0, false
	}

	a := ip.String()
	if ip.IsUnspecified() { // 0.0.0.0 or ::
		a = "*"
	}
	return a, int(p), true
}

// decodeLE turns 8 hex chars (one little-endian 32-bit word) into 4 bytes.
func decodeLE(h string) []byte {
	if len(h) != 8 {
		return nil
	}
	out := make([]byte, 4)
	for i := 0; i < 4; i++ {
		v, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return nil
		}
		out[3-i] = byte(v) // reverse: little-endian → network order
	}
	return out
}

// mapInodesToProc walks /proc/<pid>/fd and returns inode → "pid/name".
func mapInodesToProc(want map[string]bool) map[string]string {
	result := map[string]string{}
	if len(want) == 0 {
		return result
	}
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return result
	}
	for _, p := range procs {
		if !p.IsDir() {
			continue
		}
		pid := p.Name()
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		fdDir := "/proc/" + pid + "/fd"
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue // no permission to inspect this process
		}
		var name string
		for _, fd := range fds {
			link, err := os.Readlink(fdDir + "/" + fd.Name())
			if err != nil {
				continue
			}
			if !strings.HasPrefix(link, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")
			if !want[inode] {
				continue
			}
			if name == "" {
				name = procName(pid)
			}
			result[inode] = fmt.Sprintf("%s/%s", pid, name)
		}
	}
	return result
}

func procName(pid string) string {
	if b, err := os.ReadFile("/proc/" + pid + "/comm"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "?"
}
