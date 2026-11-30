package resources

import (
	"context"
	"sync"
)

type resourcePackTask struct {
	pack   string
	cancel context.CancelFunc
}

var resourcePackTasks = struct {
	sync.Mutex
	tasks map[*resourcePackTask]struct{}
}{tasks: make(map[*resourcePackTask]struct{})}

func registerResourcePackTask(ctx context.Context, pack string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	task := &resourcePackTask{pack: pack, cancel: cancel}
	resourcePackTasks.Lock()
	resourcePackTasks.tasks[task] = struct{}{}
	resourcePackTasks.Unlock()
	return ctx, func() {
		resourcePackTasks.Lock()
		delete(resourcePackTasks.tasks, task)
		resourcePackTasks.Unlock()
		cancel()
	}
}

// CancelResourcePack 取消当前进程中指定资源包的 Go 安装。空包名匹配全部任务，调用方应在 wire 层先拒绝空字符串。
func CancelResourcePack(pack string) {
	resourcePackTasks.Lock()
	tasks := make([]*resourcePackTask, 0, len(resourcePackTasks.tasks))
	for task := range resourcePackTasks.tasks {
		if pack == "" || task.pack == pack {
			tasks = append(tasks, task)
		}
	}
	resourcePackTasks.Unlock()
	for _, task := range tasks {
		task.cancel()
	}
}
