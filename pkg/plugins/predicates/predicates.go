/*
自定义Predicate策略实现
Predicate用于过滤不合适的节点
*/
package predicates

import (
	"context"
	"fmt"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/kubernetes/pkg/scheduler/framework"
)

// CustomPredicateOptions 自定义Predicate配置
type CustomPredicateOptions struct {
	// 是否启用资源检查
	EnableResourceCheck bool
	// 是否启用标签检查
	EnableLabelCheck bool
	// 必需标签键值对
	RequiredLabels map[string]string
	// 排除的节点标签键
	ExcludeLabelKeys []string
}

// RegisterPredicate 注册Predicate函数
type RegisterPredicate struct {
	Name     string
	Function framework.FilterFunc
	Weight   int32
	Enabled  bool
}

// RegisterCustomPredicates 注册所有自定义Predicate
func RegisterCustomPredicates(reg map[string]framework.RegisterPredicateFunc) {
	// 注册资源检查Predicate
	reg["CustomResourceCheck"] = customResourceCheckFactory()

	// 注册标签检查Predicate
	reg["CustomLabelCheck"] = customLabelCheckFactory()

	// 注册污点容忍Predicate
	reg["CustomTaintCheck"] = customTaintCheckFactory()

	// 注册亲和性Predicate
	reg["CustomAffinityCheck"] = customAffinityCheckFactory()
}

// customResourceCheckFactory 创建资源检查Predicate
func customResourceCheckFactory() framework.RegisterPredicateFunc {
	return func(registry runtime.Object, weight int32) (framework.Predicate, error) {
		return &CustomResourceCheck{
			name: "CustomResourceCheck",
		}, nil
	}
}

// CustomResourceCheck 自定义资源检查
type CustomResourceCheck struct {
	name string
}

// Name 返回Predicate名称
func (p *CustomResourceCheck) Name() string {
	return p.name
}

// Filter 过滤不满足资源要求的节点
func (p *CustomResourceCheck) Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status {
	node := nodeInfo.Node()
	if node == nil {
		return framework.NewStatus(framework.Unschedulable, "节点信息为空")
	}

	// 检查CPU资源
	cpuMilli := nodeInfo.Allocatable.MilliCPU
	cpuRequested := getPodCPURequest(pod)
	if cpuRequested > cpuMilli {
		return framework.NewStatus(framework.Unschedulable,
			fmt.Sprintf("CPU资源不足: 请求 %dm, 可用 %dm", cpuRequested, cpuMilli))
	}

	// 检查内存资源
	memory := nodeInfo.Allocatable.Memory
	memoryRequested := getPodMemoryRequest(pod)
	if memoryRequested > memory {
		return framework.NewStatus(framework.Unschedulable,
			fmt.Sprintf("内存资源不足: 请求 %dMi, 可用 %dMi", memoryRequested/1024/1024, memory/1024/1024))
	}

	// 检查存储资源
	storage := nodeInfo.Allocatable.StorageEphemeral
	storageRequested := getPodStorageRequest(pod)
	if storageRequested > storage {
		return framework.NewStatus(framework.Unschedulable,
			fmt.Sprintf("存储资源不足: 请求 %dMi, 可用 %dMi", storageRequested/1024/1024, storage/1024/1024))
	}

	return nil
}

// getPodCPURequest 获取Pod的CPU请求(单位: millicores)
func getPodCPURequest(pod *v1.Pod) int64 {
	var cpu int64
	for _, container := range pod.Spec.Containers {
		if container.Resources.Requests.Cpu() != nil {
			cpu += container.Resources.Requests.Cpu().MilliValue()
		}
	}
	return cpu
}

// getPodMemoryRequest 获取Pod的内存请求(单位: bytes)
func getPodMemoryRequest(pod *v1.Pod) int64 {
	var memory int64
	for _, container := range pod.Spec.Containers {
		if container.Resources.Requests.Memory() != nil {
			memory += container.Resources.Requests.Memory().Value()
		}
	}
	return memory
}

// getPodStorageRequest 获取Pod的存储请求(单位: bytes)
func getPodStorageRequest(pod *v1.Pod) int64 {
	var storage int64
	for _, container := range pod.Spec.Containers {
		if container.Resources.Requests.StorageEphemeral() != nil {
			storage += container.Resources.Requests.StorageEphemeral().Value()
		}
	}
	return storage
}

// customLabelCheckFactory 创建标签检查Predicate
func customLabelCheckFactory() framework.RegisterPredicateFunc {
	return func(registry runtime.Object, weight int32) (framework.Predicate, error) {
		return &CustomLabelCheck{
			name: "CustomLabelCheck",
		}, nil
	}
}

// CustomLabelCheck 自定义标签检查
type CustomLabelCheck struct {
	name string
}

// Name 返回Predicate名称
func (p *CustomLabelCheck) Name() string {
	return p.name
}

// Filter 过滤不满足标签要求的节点
func (p *CustomLabelCheck) Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status {
	node := nodeInfo.Node()
	if node == nil {
		return framework.NewStatus(framework.Unschedulable, "节点信息为空")
	}

	// 检查Pod是否指定了节点标签要求
	if pod.Spec.NodeSelector != nil {
		for key, value := range pod.Spec.NodeSelector {
			if nodeValue, ok := node.Labels[key]; !ok || nodeValue != value {
				return framework.NewStatus(framework.Unschedulable,
					fmt.Sprintf("节点缺少标签: %s=%s", key, value))
			}
		}
	}

	// 检查节点是否有禁用标签
	excludeKeys := []string{"node.kubernetes.io/exclude-gpu", "node.kubernetes.io/exclude-fpga"}
	for _, key := range excludeKeys {
		if value, ok := node.Labels[key]; ok && value == "true" {
			return framework.NewStatus(framework.Unschedulable,
				fmt.Sprintf("节点被排除: 标签 %s=true", key))
		}
	}

	return nil
}

// customTaintCheckFactory 创建污点检查Predicate
func customTaintCheckFactory() framework.RegisterPredicateFunc {
	return func(registry runtime.Object, weight int32) (framework.Predicate, error) {
		return &CustomTaintCheck{
			name: "CustomTaintCheck",
		}, nil
	}
}

// CustomTaintCheck 自定义污点检查
type CustomTaintCheck struct {
	name string
}

// Name 返回Predicate名称
func (p *CustomTaintCheck) Name() string {
	return p.name
}

// Filter 检查污点容忍
func (p *CustomTaintCheck) Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status {
	node := nodeInfo.Node()
	if node == nil {
		return framework.NewStatus(framework.Unschedulable, "节点信息为空")
	}

	// 检查节点的污点
	for _, taint := range node.Spec.Taints {
		// 跳过NoScheduleEffect的污点(调度时不检查)
		if taint.Effect == v1.TaintEffectNoSchedule {
			// 检查Pod是否有匹配的toleration
			if !podToleratesTaint(pod, taint) {
				return framework.NewStatus(framework.Unschedulable,
					fmt.Sprintf("节点有不可容忍的污点: %s", taint.ToString()))
			}
		}
	}

	return nil
}

// podToleratesTaint 检查Pod是否容忍污点
func podToleratesTaint(pod *v1.Pod, taint v1.Taint) bool {
	for _, toleration := range pod.Spec.Tolerations {
		if toleration.ToleratesTaint(&taint) {
			return true
		}
	}
	return false
}

// customAffinityCheckFactory 创建亲和性检查Predicate
func customAffinityCheckFactory() framework.RegisterPredicateFunc {
	return func(registry runtime.Object, weight int32) (framework.Predicate, error) {
		return &CustomAffinityCheck{
			name: "CustomAffinityCheck",
		}, nil
	}
}

// CustomAffinityCheck 自定义亲和性检查
type CustomAffinityCheck struct {
	name string
}

// Name 返回Predicate名称
func (p *CustomAffinityCheck) Name() string {
	return p.name
}

// Filter 检查节点亲和性
func (p *CustomAffinityCheck) Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status {
	node := nodeInfo.Node()
	if node == nil {
		return framework.NewStatus(framework.Unschedulable, "节点信息为空")
	}

	// 检查节点亲和性要求
	if pod.Spec.Affinity != nil && pod.Spec.Affinity.NodeAffinity != nil {
		nodeAffinity := pod.Spec.Affinity.NodeAffinity

		// 检查requiredDuringSchedulingIgnoredDuringExecution
		if nodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
			for _, term := range nodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms {
				if !nodeSelectorTermMatches(node, term) {
					return framework.NewStatus(framework.Unschedulable,
						"节点不满足节点亲和性要求")
				}
			}
		}
	}

	return nil
}

// nodeSelectorTermMatches 检查节点是否匹配节点选择器 term
func nodeSelectorTermMatches(node *v1.Node, term v1.NodeSelectorTerm) bool {
	// 检查matchExpressions
	for _, expr := range term.MatchExpressions {
		value, ok := node.Labels[expr.Key]
		if !ok {
			return false
		}

		switch expr.Operator {
		case v1.NodeSelectorOpIn:
			if !containsString(value, expr.Values) {
				return false
			}
		case v1.NodeSelectorOpNotIn:
			if containsString(value, expr.Values) {
				return false
			}
		case v1.NodeSelectorOpExists:
			return true
		case v1.NodeSelectorOpDoesNotExist:
			return false
		}
	}

	// 检查matchFields
	for _, field := range term.MatchFields {
		switch field.Operator {
		case v1.NodeSelectorOpIn:
			if !containsString(node.Name, field.Values) {
				return false
			}
		case v1.NodeSelectorOpNotIn:
			if containsString(node.Name, field.Values) {
				return false
			}
		}
	}

	return true
}

// containsString 检查切片是否包含指定字符串
func containsString(s string, list []string) bool {
	for _, item := range list {
		if s == item {
			return true
		}
	}
	return false
}
