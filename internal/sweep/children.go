package sweep

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/DnzzL/herdr-idle/internal/herdr"
)

// languageServers are language servers whose name carries no generic marker.
var languageServers = map[string]bool{
	"gopls": true, "rust-analyzer": true, "clangd": true, "tsserver": true, "jdtls": true,
}

// withChildren returns the foreground processes, each missing command line
// taken from the OS table (a process that rewrites its title has none in
// herdr), followed by the agent's direct children from that table, whatever
// their group.
func withChildren(foreground []herdr.Process, agentPID int, table []OSProcess) []herdr.Process {
	argv := make(map[int][]string, len(table))
	for _, p := range table {
		argv[p.PID] = p.Argv
	}
	procs := make([]herdr.Process, 0, len(foreground))
	for _, p := range foreground {
		if len(p.Argv) == 0 {
			p.Argv = argv[p.PID]
		}
		procs = append(procs, p)
	}
	for _, p := range table {
		if p.PPID == agentPID {
			procs = append(procs, herdr.Process{PID: p.PID, Argv: p.Argv})
		}
	}
	return procs
}

// busyChild returns the first process, other than the agent itself, that
// is not one of its MCP or language servers: running work (a shell, a dev
// server, a test run) that SIGTERM would cut.
func busyChild(agentPID int, procs []herdr.Process) (herdr.Process, bool) {
	for _, p := range procs {
		if p.PID != agentPID && !isServer(p.Argv) && !isGitMonitor(p.Argv) && !isKeepAwake(p.Argv) {
			return p, true
		}
	}
	return herdr.Process{}, false
}

// isServer reports whether argv runs an MCP or language server. Only the
// file name of each path-like argument counts, so a project directory
// named "mcp-tools" does not make its dev server look like one. A word is
// a run of letters and digits.
//
//   - MCP: a word "mcp" (codebase-memory-mcp, mcp-server-fetch,
//     "cli.js mcp start"), or an @modelcontextprotocol/ package.
//   - Language server: a word "lsp" or "langserver", "language-server" in
//     the name, or a well-known name (gopls, rust-analyzer, …).
func isServer(argv []string) bool {
	for _, arg := range argv {
		arg = strings.ToLower(arg)
		if strings.HasPrefix(arg, "@modelcontextprotocol/") {
			return true
		}
		name := filepath.Base(arg)
		if languageServers[name] || strings.Contains(name, "language-server") {
			return true
		}
		words := strings.FieldsFunc(name, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < '0' || r > '9')
		})
		for _, w := range words {
			if w == "mcp" || w == "lsp" || w == "langserver" {
				return true
			}
		}
	}
	return false
}

// isGitMonitor reports whether argv is git's file system monitor: a cache
// daemon git leaves behind, which holds no work.
func isGitMonitor(argv []string) bool {
	return slices.Contains(argv, "fsmonitor--daemon")
}

// scriptREPL is the interpreter droid's Script tool keeps between calls.
const scriptREPL = "droid-script-runtime"

// withoutIdleREPLs drops droid's script interpreters that run nothing: they
// outlive the script they ran. One with a child is still at work.
func withoutIdleREPLs(procs []herdr.Process, table []OSProcess) []herdr.Process {
	parents := make(map[int]bool, len(table))
	for _, p := range table {
		parents[p.PPID] = true
	}
	return slices.DeleteFunc(procs, func(p herdr.Process) bool {
		return len(p.Argv) > 0 && filepath.Base(p.Argv[0]) == scriptREPL && !parents[p.PID]
	})
}

// isKeepAwake reports whether argv is a bare caffeinate, which Claude Code
// leaves running for minutes after a reply. One wrapping a command is work.
func isKeepAwake(argv []string) bool {
	if len(argv) == 0 || filepath.Base(argv[0]) != "caffeinate" {
		return false
	}
	return !slices.ContainsFunc(argv[1:], func(arg string) bool {
		return !strings.HasPrefix(arg, "-") && strings.Trim(arg, "0123456789") != ""
	})
}
