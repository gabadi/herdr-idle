package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/DnzzL/herdr-idle/internal/sweep"
)

// psProcesses reads the process table with ps(1), the same on macOS and
// Linux. Zombies are left out.
type psProcesses struct{}

func (psProcesses) List(ctx context.Context) ([]sweep.OSProcess, error) {
	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=,stat=,args=").Output()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	var all []sweep.OSProcess
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<20) // args lines can be long
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		// A zombie has finished: it runs nothing.
		if len(f) < 4 || strings.HasPrefix(f[2], "Z") {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		ppid, err := strconv.Atoi(f[1])
		if err != nil {
			continue
		}
		// ps joins argv with spaces; splitting them back is lossy but
		// enough to tell what a process runs.
		all = append(all, sweep.OSProcess{PID: pid, PPID: ppid, Argv: f[3:]})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	return all, nil
}

// Env reads /proc on Linux, and asks ps(1) where there is none (macOS).
func (psProcesses) Env(ctx context.Context, pid int, name string) (string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err == nil {
		for _, kv := range strings.Split(string(b), "\x00") {
			if v, ok := strings.CutPrefix(kv, name+"="); ok {
				return v, nil
			}
		}
		return "", nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read environment of pid %d: %w", pid, err)
	}
	out, err := exec.CommandContext(ctx, "ps", "eww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return "", fmt.Errorf("read environment of pid %d: %w", pid, err)
	}
	return envFromPS(strings.TrimRight(string(out), "\n"), name), nil
}

var nextEnvVar = regexp.MustCompile(` [A-Za-z_][A-Za-z0-9_]*=`)

// envFromPS picks name out of a `ps eww` line: the command, then NAME=value
// pairs joined by spaces. The last match wins, as the environment follows the
// arguments; a value runs to the next NAME=, so it may hold spaces.
func envFromPS(line, name string) string {
	i := strings.LastIndex(line, " "+name+"=")
	if i < 0 {
		return ""
	}
	v := line[i+len(name)+2:]
	if end := nextEnvVar.FindStringIndex(v); end != nil {
		v = v[:end[0]]
	}
	return v
}
