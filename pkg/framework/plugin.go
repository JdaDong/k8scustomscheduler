/*
调度器框架插件定义
*/
package framework

import (
	"github.com/yourname/k8scustomscheduler/pkg/plugins/predicates"
	"github.com/yourname/k8scustomscheduler/pkg/plugins/priorities"
	"k8s.io/kubernetes/pkg/scheduler/framework"
)

const Name = "custom-scheduler"

// New 创建调度器框架插件
func New(plArgs runtime.Object, handle framework.Handle) (framework.Plugin, error) {
	return &CustomSchedulerFramework{
		handle: handle,
	}, nil
}

// CustomSchedulerFramework 自定义调度器框架
type CustomSchedulerFramework struct {
	handle framework.Handle
}

// RegisterPlugins 注册所有自定义插件
func RegisterPlugins(predicateRegistry map[string]framework.RegisterPredicateFunc, priorityRegistry map[string]framework.RegisterPriorityFunc) {
	// 注册自定义Predicate插件
	predicates.RegisterCustomPredicates(predicateRegistry)

	// 注册自定义Priority插件
	priorities.RegisterCustomPriorities(priorityRegistry)
}
