package shelf

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Invoke via -Command to keep Scoop's objects, not its width-dependent table.
// --local reads bucket manifests without fetching or updating the repositories.
const scoopStatusScript = `$ErrorActionPreference='Stop'; $rows=@(& scoop.ps1 status --local 6>$null); if ($LASTEXITCODE -ne 0) {exit 1}; ConvertTo-Json -Compress -InputObject $rows`

func platformUpdates(manager string, cmd runner) (map[string]Update, error) {
	switch manager {
	case "scoop":
		raw, err := cmd(time.Minute, manager, "status", "--local")
		if err != nil {
			return nil, err
		}
		return scoopUpdates(raw)
	case "winget":
		// list is read-only and does not receive the admin-gated --proxy option.
		raw, err := cmd(2*time.Minute, manager, "list", "--upgrade-available", "--source", "winget", "--details", "--output-locale", "en-US", "--disable-interactivity")
		if err != nil {
			return nil, err
		}
		return wingetUpdates(raw)
	default:
		return nil, errors.New("该来源不支持预览更新版本")
	}
}

func scoopUpdates(raw string) (map[string]Update, error) {
	var rows []struct {
		Name    string
		Current string  `json:"Installed Version"`
		Latest  *string `json:"Latest Version"`
		Info    string
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "\ufeff")), &rows); err != nil || rows == nil {
		return nil, errors.New("无法识别 Scoop 本地更新清单")
	}
	result := map[string]Update{}
	for _, row := range rows {
		if row.Name == "" || row.Current == "" || row.Latest == nil {
			return nil, errors.New("Scoop 更新信息不完整")
		}
		if *row.Latest == "" || *row.Latest == row.Current || strings.Contains(row.Info, "Held package") || strings.Contains(row.Info, "Install failed") {
			continue
		}
		result[row.Name] = Update{Current: row.Current, Latest: *row.Latest}
	}
	return result, nil
}

var wingetSummary = regexp.MustCompile(`^([0-9]+) upgrades? available\.$`)

// --details avoids column truncation and display-width ambiguity in CJK names.
// Only consume an ID immediately before Version, and a target following the
// Available Upgrades header. Reject partial output instead of claiming currency.
func wingetUpdates(raw string) (map[string]Update, error) {
	result := map[string]Update{}
	var previous, id, current string
	available, empty := false, false
	count, total := 0, -1
	invalid := errors.New("无法识别 WinGet 更新清单或清单不完整")
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", "\n"), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" {
			continue
		}
		switch {
		case line == "No installed package found matching input criteria." || line == "No available upgrade found.":
			empty = true
		case strings.HasPrefix(line, "Version: "):
			i := strings.LastIndex(previous, "[")
			if id != "" || i < 0 || !strings.HasSuffix(previous, "]") {
				return nil, invalid
			}
			id = previous[i+1 : len(previous)-1]
			current = strings.TrimSpace(strings.TrimPrefix(line, "Version:"))
			if !platformName("winget", id) || current == "" {
				return nil, invalid
			}
		case line == "Available Upgrades:":
			available = true
		case available && strings.HasPrefix(line, "winget [") && strings.HasSuffix(line, "]"):
			latest := strings.TrimSpace(line[len("winget [") : len(line)-1])
			if id == "" || latest == "" || latest == "Unknown" {
				return nil, invalid
			}
			if current != latest {
				result[id] = Update{Current: current, Latest: latest}
			}
			count++
			id, available = "", false
		default:
			if m := wingetSummary.FindStringSubmatch(line); m != nil {
				total, _ = strconv.Atoi(m[1])
			}
		}
		previous = line
	}
	if id != "" || available || count != total && !(empty && count == 0 && total < 0) {
		return nil, invalid
	}
	return result, nil
}
