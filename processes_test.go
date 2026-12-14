package main

import "testing"

func TestEnvFromPS(t *testing.T) {
	line := "claude --append-system-prompt CLAUDE_CONFIG_DIR=/no A=1 CLAUDE_CONFIG_DIR=/a b/.claude HOME=/h"
	if got := envFromPS(line, "CLAUDE_CONFIG_DIR"); got != "/a b/.claude" {
		t.Fatalf("got %q", got)
	}
	if got := envFromPS(line, "MISSING"); got != "" {
		t.Fatalf("got %q", got)
	}
}
