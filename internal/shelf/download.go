package shelf

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type downloadPlan struct {
	program string
	args    []string
	// Cache sources have no standalone file in the working directory.
	cache string
}

type downloadAdapter func(name, version string) (downloadPlan, error)

var downloadSources = map[string]downloadAdapter{
	"npm":  nodeDownload("npm"),
	"pnpm": nodeDownload("pnpm"),
}

func (s Service) Downloads() []string {
	ids := []string{}
	for _, id := range s.Managers() {
		if downloadSources[id] == nil {
			continue
		}
		if (id == "npm" || id == "pnpm") && !hasProgram(id) && !hasProgram("mise") {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

var invalidDownload = errors.New("不支持的下载来源、软件包或版本")

func planDownload(manager, name, version string) (downloadPlan, error) {
	adapter := downloadSources[manager]
	if adapter == nil || name == "" || len(name) > 240 || strings.Contains(name, "..") || strings.HasSuffix(name, ".") || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "\r\n\x00") {
		return downloadPlan{}, invalidDownload
	}
	if version != "" && (len(version) > 128 || !simple.MatchString(version) || strings.Contains(version, "..") || strings.HasSuffix(version, ".")) {
		return downloadPlan{}, invalidDownload
	}
	return adapter(name, version)
}

func nodeDownload(manager string) downloadAdapter {
	return func(name, version string) (downloadPlan, error) {
		if !npmName.MatchString(name) {
			return downloadPlan{}, invalidDownload
		}
		// Explicit tags keep npm from treating a name as a local tarball path.
		if version == "" {
			version = "latest"
		}
		target := name + "@" + version
		if manager == "npm" {
			return downloadPlan{program: manager, args: []string{"pack", "--ignore-scripts", "--pack-destination=.", target}}, nil
		}
		return downloadPlan{program: manager, args: []string{"--config.ignore-scripts=true", "--config.ignore-pnpmfile=true", "store", "add", target}, cache: "pnpm store (pnpm store path)"}, nil
	}
}

func (op operation) download(manager, name, version string) (string, error) {
	plan, err := planDownload(manager, name, version)
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	options, err := networkAttempts(manager, plan.program, plan.args)
	if err != nil {
		return "", err
	}
	return op.attempts(options, true, func(option networkAttempt) (string, error) {
		return performDownload(home, manager, plan, func(dir string, p downloadPlan) (string, error) { return op.downloadAttempt(dir, p, option) })
	})
}

func performDownload(home, manager string, plan downloadPlan, run func(string, downloadPlan) (string, error)) (string, error) {
	root := ""
	if plan.cache == "" {
		if !filepath.IsAbs(home) {
			return "", errors.New("用户目录无效")
		}
		root = filepath.Join(home, "Downloads")
		if err := os.MkdirAll(root, 0700); err != nil {
			return "", err
		}
	}
	// The directory is always fresh and never derived from a package name.
	dir, err := os.MkdirTemp(root, "ToolShelf-"+manager+"-")
	if err != nil {
		return "", err
	}
	// Remove only this empty directory. Never recursively clean files written by a CLI.
	defer os.Remove(dir)
	output, err := run(dir, plan)
	if err != nil {
		return "", err
	}
	if plan.cache != "" {
		return fmt.Sprintf("已预取至缓存 · %s\n%s", plan.cache, output), nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if f, e := entry.Info(); e == nil && f.Mode().IsRegular() && f.Size() > 0 {
			return fmt.Sprintf("下载目录 · %s\n%s", dir, output), nil
		}
	}
	return "", fmt.Errorf("下载命令未生成可用文件：%s", dir)
}

func runDownload(dir string, plan downloadPlan) (string, error) {
	options, err := networkAttempts(sourceFor(plan.program, plan.args), plan.program, plan.args)
	if err != nil {
		return "", err
	}
	return idle.attempts(options, true, func(option networkAttempt) (string, error) { return idle.downloadAttempt(dir, plan, option) })
}
func (op operation) downloadAttempt(dir string, plan downloadPlan, option networkAttempt) (string, error) {
	ctx, cancel := context.WithTimeout(op.ctx, 10*time.Minute)
	defer cancel()
	program, args := plan.program, option.args
	if program == "npm" || program == "pnpm" {
		if hasProgram("mise") {
			args = append([]string{"exec", "--", program}, args...)
			program = "mise"
		} else {
			program, args = downloadNodeProgram(program, args)
		}
	}
	path, err := findProgram(program)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "GIT_TERMINAL_PROMPT=0", "npm_config_ignore_scripts=true", "npm_config_update_notifier=false", "MISE_AUTO_INSTALL=0", "MISE_NOT_FOUND_AUTO_INSTALL=0")
	configureProcess(cmd)
	cmd.Env = append(cmd.Env, option.env...)
	cmd.WaitDelay = 2 * time.Second
	log := writer{&capture{max: 32 << 10}}
	cmd.Stdout = trackProgress(log, op.report)
	cmd.Stderr = cmd.Stdout
	err = cmd.Run()
	text := strings.TrimSpace(log.c.String())
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w %s", plan.program, err, text)
	}
	return text, nil
}
