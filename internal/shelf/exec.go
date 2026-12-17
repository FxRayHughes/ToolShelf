package shelf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Limit captured package-manager logs. Keep consuming the pipe at the limit.
type capture struct {
	bytes.Buffer
	max int
}

func (b *capture) Write(p []byte) (int, error) {
	n := len(p)
	if left := b.max - b.Len(); left > 0 {
		b.Buffer.Write(p[:min(n, left)])
	}
	return n, nil
}

type operation struct {
	ctx          context.Context
	report       func(int)
	nodeOutdated bool
}

var idle = operation{ctx: context.Background()}

func execute(limit time.Duration, manager string, args ...string) (string, error) {
	return idle.execute(limit, manager, args...)
}
func (op operation) execute(limit time.Duration, manager string, args ...string) (string, error) {
	switch manager {
	case "mise":
		return op.runExternal(limit, "mise", args...)
	case "go", "npm", "pnpm":
		if hasProgram("mise") {
			return op.runExternal(limit, "mise", append([]string{"exec", "--", manager}, args...)...)
		}
		if manager == "go" {
			return op.runExternal(limit, manager, args...)
		}
		return op.nativeNode(limit, manager, args...)
	default:
		return op.platformExec(limit, manager, args...)
	}
}

func hasProgram(name string) bool { _, err := findProgram(name); return err == nil }

func (op operation) runExternal(limit time.Duration, program string, args ...string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path, err := findProgram(program)
	if err != nil {
		return "", err
	}
	options, err := networkAttempts(sourceFor(program, args), program, args)
	if err != nil {
		return "", err
	}
	return op.attempts(options, false, func(option networkAttempt) (string, error) {
		ctx, cancel := context.WithTimeout(op.ctx, limit)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, option.args...)
		cmd.Dir = home
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "MISE_COLOR=0", "npm_config_color=false", "npm_config_update_notifier=false", "GIT_TERMINAL_PROMPT=0")
		if program == "mise" && len(args) > 0 && args[0] == "exec" {
			cmd.Env = append(cmd.Env, "MISE_AUTO_INSTALL=0", "MISE_NOT_FOUND_AUTO_INSTALL=0", "MISE_EXEC_AUTO_INSTALL=0")
		}
		configureProcess(cmd)
		cmd.Env = append(cmd.Env, option.env...)
		cmd.WaitDelay = 2 * time.Second
		out, stderr := &capture{max: 16 << 20}, &capture{max: 32 << 10}
		// Use writers, not embedded Buffer.ReadFrom, so max applies to pipe copies.
		cmd.Stdout = trackProgress(writer{out}, op.report)
		cmd.Stderr = trackProgress(writer{stderr}, op.report)
		err := cmd.Run()
		if op.ctx.Err() != nil && err != nil {
			return "", op.ctx.Err()
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s 操作超时（%s），请刷新并核对状态", program, limit)
		}
		text := strings.TrimSpace(out.String())
		// npm and pnpm use exit 1 for a successful check with outdated packages.
		var exit *exec.ExitError
		if op.nodeOutdated && errors.As(err, &exit) && exit.ExitCode() == 1 && out.Len() < out.max && json.Valid(out.Bytes()) {
			return text, nil
		}
		if err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = text
			}
			if len(msg) > 4096 {
				msg = msg[:4096] + "…"
			}
			return "", fmt.Errorf("%s: %w %s", program, err, msg)
		}
		if text == "" {
			text = strings.TrimSpace(stderr.String())
		}
		if out.Len() >= out.max {
			return "", errors.New("命令输出超过 16 MiB，请使用终端核对完整结果")
		}
		return text, nil
	})
}

type writer struct{ c *capture }

func (w writer) Write(p []byte) (int, error) { return w.c.Write(p) }
