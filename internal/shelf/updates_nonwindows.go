//go:build !windows

package shelf

import "errors"

func platformUpdates(_ string, _ runner) (map[string]Update, error) {
	return nil, errors.New("该来源不支持预览更新版本")
}
