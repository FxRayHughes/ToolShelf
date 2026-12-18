package shelf

import "context"

var jobs = &taskQueue{perform: performTask}

func (Service) Enqueue(manager, action, name, version string) (int, error) {
	j, err := jobs.submit(manager, action, name, version)
	if err != nil {
		return 0, err
	}
	return j.task.ID, nil
}

func (Service) Tasks() []Task { return jobs.snapshot() }

// Drain atomically stops admission and signals when all accepted jobs finish.
// It is a package function so it is not callable over the webview bridge.
func Drain() <-chan struct{} { return jobs.drain() }

func (Service) Cancel(id int, expectedStatus string) error { return jobs.cancel(id, expectedStatus) }

func performTask(ctx context.Context, t Task, report func(int)) (string, error) {
	op := operation{ctx: ctx, report: report}
	if t.storage != nil {
		return op.moveStorage(*t.storage)
	}
	if t.takeover != nil {
		return op.takeOver(*t.takeover)
	}
	if t.adoption != "" {
		return op.updateAdopted(t)
	}
	if t.Action == "remove" || t.Action == "update" || t.Action == "install" {
		if e := checkBoundPackage(t); e != nil {
			return "", e
		}
	}
	if t.Manager == "toolshelf" && t.Name == "ToolShelf" && (t.Action == "update" || t.Action == "download") {
		return op.updateApp(t.Version, t.Action == "update")
	}
	check := operation{ctx: ctx}
	switch t.Action {
	case "share":
		return op.shareTool(*t.share)
	case "download":
		return op.download(t.Manager, t.Name, t.Version)
	case "clean":
		return maintainCache(t.Manager, op.cacheCommand)
	default:
		return op.run(t.Manager, t.Action, t.Name, t.Version, func(m string) ([]Item, error) { return inventory(m, check.execute) }, op.execute)
	}
}
