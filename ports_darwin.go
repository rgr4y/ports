//go:build darwin

// macOS: shell out to lsof/ps. Apple ships no /proc and no static libc, so a
// pure-Go enumerator isn't possible without cgo+libproc (which breaks the
// static story anyway). lsof and ps are always present on macOS.
package main

import (
	"bufio"
	"bytes"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var interpreters = map[string]bool{
	"node": true, "bun": true, "python": true, "python3": true,
	"ruby": true, "perl": true, "deno": true, "tsx": true, "ts-node": true,
}

var appBundleRe = regexp.MustCompile(`/([^/]+)\.app/`)

func listRows() ([]Row, error) {
	pidName := psNames()

	// TCP listeners + all UDP sockets in one pass. UDP has no LISTEN state, so
	// a bound UDP socket is the closest equivalent.
	out, err := exec.Command("lsof", "-P", "-n", "-iTCP", "-sTCP:LISTEN", "-iUDP").Output()
	if err != nil {
		// lsof exits non-zero when some handles are unreadable but still
		// prints usable output; only bail if we got nothing.
		if len(out) == 0 {
			return nil, err
		}
	}

	seen := map[string]bool{}
	var rows []Row
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Scan() // header
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 9 {
			continue
		}
		typ := fields[4]  // IPv4 / IPv6
		node := fields[7] // TCP / UDP

		// NAME is the last field, unless a "(STATE)" trails it (TCP LISTEN).
		nameIdx := len(fields) - 1
		if strings.HasPrefix(fields[nameIdx], "(") {
			nameIdx--
		}
		addrPort := fields[nameIdx]
		if strings.Contains(addrPort, "->") { // connected socket, not a listener
			continue
		}

		addr, port, ok := splitAddrPort(addrPort)
		if !ok {
			continue // e.g. "*:*" — unbound UDP socket
		}

		proto := strings.ToLower(node)
		if typ == "IPv6" {
			proto += "6"
		}

		key := proto + "\t" + strconv.Itoa(port) + "\t" + addr
		if seen[key] {
			continue
		}
		seen[key] = true

		pid := fields[1]
		name := pidName[pid]
		if name == "" {
			name = fields[0]
		}
		rows = append(rows, Row{Proto: proto, Port: port, Addr: addr, PidProc: pid + "/" + name})
	}
	return rows, nil
}

func splitAddrPort(s string) (addr string, port int, ok bool) {
	var host, portStr string
	if strings.HasPrefix(s, "[") { // [ipv6]:port
		i := strings.LastIndex(s, "]:")
		if i < 0 {
			return "", 0, false
		}
		host, portStr = s[1:i], s[i+2:]
	} else {
		i := strings.LastIndexByte(s, ':')
		if i < 0 {
			return "", 0, false
		}
		host, portStr = s[:i], s[i+1:]
	}
	p, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, false
	}
	if i := strings.IndexByte(host, '%'); i >= 0 {
		host = host[:i]
	}
	if host == "" || host == "*" {
		host = "*"
	}
	return host, p, true
}

// psNames maps pid → friendly process name, matching the Perl behaviour:
// .app bundle name when present, else basename, with interpreter scripts
// rendered as "node(server.js)".
func psNames() map[string]string {
	out, err := exec.Command("ps", "-ax", "-o", "pid=,args=").Output()
	if err != nil {
		return map[string]string{}
	}
	result := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimLeft(sc.Text(), " ")
		i := strings.IndexByte(line, ' ')
		if i < 0 {
			continue
		}
		pid, args := line[:i], strings.TrimLeft(line[i+1:], " ")
		if args == "" {
			continue
		}
		result[pid] = friendlyName(args)
	}
	return result
}

func friendlyName(args string) string {
	if m := appBundleRe.FindStringSubmatch(args); m != nil {
		return m[1]
	}
	parts := strings.Fields(args)
	exe := parts[0]
	if i := strings.LastIndexByte(exe, '/'); i >= 0 {
		exe = exe[i+1:]
	}
	if interpreters[exe] && len(parts) > 1 {
		for _, p := range parts[1:] {
			if strings.HasPrefix(p, "-") {
				continue
			}
			script := p
			if i := strings.LastIndexByte(script, '/'); i >= 0 {
				script = script[i+1:]
			}
			return exe + "(" + script + ")"
		}
	}
	return exe
}
