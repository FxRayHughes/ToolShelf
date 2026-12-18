package shelf

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

type Task struct {
	ID       int    `json:"id"`
	Manager  string `json:"manager"`
	Action   string `json:"action"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Status   string `json:"status"`
	Output   string `json:"output"`
	Progress int    `json:"progress"` // -1 means the manager hasn't reported a percentage.
	share    *ShareRequest
	adoption string
	takeover *takeoverRequest
	storage  *storageRequest
}

type job struct {
	task   Task
	done   chan struct{}
	output string
	err    error
	cancel context.CancelFunc
}

// One process-wide queue protects the shared global package configuration.
// Snapshots never wait on subprocesses. A running job stays at pending[0].
type taskQueue struct {
	mu       sync.Mutex
	next     int
	history  []Task
	pending  []*job
	shutdown chan struct{}
	working  bool
	perform  func(context.Context, Task, func(int)) (string, error)
}

func (q *taskQueue) drain() <-chan struct{} {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shutdown == nil {
		q.shutdown = make(chan struct{})
		if len(q.pending) == 0 {
			close(q.shutdown)
		}
	}
	return q.shutdown
}

func (q *taskQueue) snapshot() []Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	result := make([]Task, 0, len(q.history)+len(q.pending))
	result = append(result, q.history...)
	for _, j := range q.pending {
		result = append(result, j.task)
	}
	// A queued withdrawal can finish before a job with a lower ID.
	slices.SortFunc(result, func(a, b Task) int { return a.ID - b.ID })
	return result
}

func (q *taskQueue) submit(manager, action, name, version string) (*job, error) {
	return q.submitTask(manager, action, name, version, nil)
}

func (q *taskQueue) submitTask(manager, action, name, version string, share *ShareRequest) (*job, error) {
	return q.submitBound(manager, action, name, version, share, "")
}

func (q *taskQueue) submitBound(manager, action, name, version string, share *ShareRequest, adoption string) (*job, error) {
	return q.submitManaged(manager, action, name, version, share, adoption, nil)
}
func (q *taskQueue) submitManaged(manager, action, name, version string, share *ShareRequest, adoption string, req *takeoverRequest) (*job, error) {
	return q.submitRequest(manager, action, name, version, share, adoption, req, nil)
}
func (q *taskQueue) submitRequest(manager, action, name, version string, share *ShareRequest, adoption string, req *takeoverRequest, move *storageRequest) (*job, error) {
	switch action {
	case "relocate":
		if move == nil {
			return nil, errors.New("需要预览存储位置 / Storage preview required")
		}
	case "takeover":
		if req == nil {
			return nil, errors.New("请先预览迁移 / Preview required")
		}
	case "share":
		if share == nil {
			return nil, errors.New("缺少来源环境")
		}
	case "install", "update", "remove", "use", "download", "clean":
	default:
		return nil, errors.New("不支持的操作")
	}
	if manager == "" || len(manager) > 64 || len(name) > 240 || len(version) > 256 || (action != "clean" && name == "") || strings.ContainsAny(manager+name+version, "\r\n\x00") {
		return nil, errors.New("无效的任务参数")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shutdown != nil {
		return nil, errors.New("应用正在退出，已停止接收任务")
	}
	if manager == "toolshelf" {
		for _, pending := range q.pending {
			if pending.task.Manager == manager {
				return nil, errors.New("应用更新已在队列中 / App update already queued")
			}
		}
	}
	if adoption != "" {
		for _, j := range q.pending {
			if j.task.adoption == adoption {
				return nil, errors.New("此文件已有更新任务 / Already queued")
			}
		}
	}
	q.next++
	j := &job{task: Task{ID: q.next, Manager: manager, Action: action, Name: name, Version: version, Status: "queued", Progress: -1, share: share}, done: make(chan struct{})}
	j.task.adoption = adoption
	j.task.takeover = req
	j.task.storage = move
	q.pending = append(q.pending, j)
	if !q.working {
		q.working = true
		go q.worker()
	}
	return j, nil
}

// Compare the visible state under the queue lock: a stale withdrawal must
// never terminate an operation which has started since the last UI poll.
func (q *taskQueue) cancel(id int, expectedStatus string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, j := range q.pending {
		if j.task.ID != id {
			continue
		}
		if j.task.Status != expectedStatus {
			return errors.New("任务状态已变化，请刷新后重试 / Task state changed")
		}
		switch expectedStatus {
		case "queued":
			q.finishLocked(i, "", context.Canceled)
		case "running":
			j.task.Status = "stopping"
			j.cancel()
		default:
			return errors.New("任务正在停止 / Task is already stopping")
		}
		return nil
	}
	return errors.New("任务已结束或不存在 / Task is no longer pending")
}

func (q *taskQueue) finishLocked(i int, output string, err error) {
	j := q.pending[i]
	j.output, j.err = output, err
	switch {
	case errors.Is(err, context.Canceled):
		j.task.Status, j.task.Output = "cancelled", output
	case err != nil:
		j.task.Status, j.task.Output = "error", err.Error()
	default:
		j.task.Status, j.task.Output, j.task.Progress = "done", output, 100
	}
	// Bound data returned on every polling request, preserving the log tail.
	if len(j.task.Output) > 16384 {
		j.task.Output = "…" + strings.ToValidUTF8(j.task.Output[len(j.task.Output)-16384:], "�")
	}
	const retained = 100
	if len(q.history) == retained {
		q.history = q.history[1:]
	}
	q.history = append(q.history, j.task)
	q.pending = slices.Delete(q.pending, i, i+1)
	close(j.done)
	if len(q.pending) == 0 && q.shutdown != nil {
		close(q.shutdown)
	}
}

func (q *taskQueue) worker() {
	q.mu.Lock()
	defer q.mu.Unlock()
	defer func() { q.working = false }()
	for len(q.pending) > 0 {
		j := q.pending[0]
		ctx, cancel := context.WithCancel(context.Background())
		j.cancel = cancel
		j.task.Status = "running"
		task := j.task
		q.mu.Unlock()
		output, err := q.invoke(ctx, task, func(percent int) {
			q.mu.Lock()
			defer q.mu.Unlock()
			if j.task.Status == "running" {
				j.task.Progress = max(-1, min(99, percent))
			}
		})
		cancel()
		q.mu.Lock()
		q.finishLocked(0, output, err)
	}
}

func (q *taskQueue) invoke(ctx context.Context, t Task, report func(int)) (output string, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("任务异常: %v", failure)
		}
	}()
	return q.perform(ctx, t, report)
}
