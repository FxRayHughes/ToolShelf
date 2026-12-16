package shelf

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// An installer may have run scripts or deployed files before returning an
// error. Only retry registry and transport failures during acquisition.
func retryable(err error, download bool) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	text := strings.ToLower(err.Error())
	for _, reason := range []string{"integrity", "checksum", "hash mismatch", "hash verification", "signature", "certificate", "x509:", "permission denied", "access denied", "enospc", "no space left", "postinstall", "preinstall", "lifecycle", "command failed", "script failed", "校验", "签名", "证书"} {
		if strings.Contains(text, reason) {
			return false
		}
	}
	if download {
		return true
	}
	for _, reason := range []string{"econnreset", "econnrefused", "eai_again", "enotfound", "etimedout", "err_pnpm_fetch", "e404", "e502", "e503", "e504", "etarget", "name resolution", "could not resolve", "connection refused", "connection reset", "failed to download", "failed to fetch", "no such host", "network is unreachable", "network request", "unable to load the service index", "nu1301", "下载失败", "无法加载源"} {
		if strings.Contains(text, reason) {
			return true
		}
	}
	return false
}
func (op operation) attempts(options []networkAttempt, download bool, invoke func(networkAttempt) (string, error)) (string, error) {
	var tried []string
	for i, opt := range options {
		if err := op.ctx.Err(); err != nil {
			return "", err
		}
		if i > 0 && op.report != nil {
			op.report(-1)
		}
		result, err := invoke(opt)
		if len(options) > 1 {
			tried = append(tried, opt.label)
		}
		if err == nil {
			if len(tried) > 1 {
				result = strings.Join(tried, " → ") + "\n" + result
			}
			return result, nil
		}
		if op.ctx.Err() != nil {
			return "", op.ctx.Err()
		}
		if i+1 == len(options) || !retryable(err, download) {
			if len(tried) > 1 {
				return "", fmt.Errorf("%s: %w", strings.Join(tried, " → "), err)
			}
			return "", err
		}
	}
	return "", errors.New("没有可用的下载源")
}
