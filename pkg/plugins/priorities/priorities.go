/*
自定义Priority策略实现
Priority用于对通过Predicate的节点进行打分排序
*/
package priorities

import (
	"context"
	"fmt"
	"math"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/kubernetes/pkg/scheduler/framework"
)

// RegisterPriority 注册Priority函数
type RegisterPriority struct {
	Name     string
	Function framework.PriorityFunction
	Weight   int32
	Enabled  bool
}

// RegisterCustomPriorities 注册所有自定义Priority
func RegisterCustomPriorities(reg map[string]framework.RegisterPriorityFunc) {
	// 注册资源均衡Priority
	reg["CustomResourceBalancing"] = customResourceBalancingFactory()

	// 注册标签匹配Priority
	reg["CustomLabelMatching"] = customLabelMatchingFactory()

	// 注册负载均衡Priority
	reg["CustomLoadBalancing"] = customLoadBalancingFactory()

	// 注册区域感知Priority
	reg["CustomZoneAwareness"] = customZoneAwarenessFactory()
}

// customResourceBalancingFactory 创建资源均衡Priority
func customResourceBalancingFactory() framework.RegisterPriorityFunc {
	return func(registry runtime.Object, weight int32) (framework.PriorityFunction, error) {
		return customResourceBalancingPriority, nil
	}
}

// customResourceBalancingPriority 资源均衡打分
// 计算节点的资源使用率，使用率越低得分越高
func customResourceBalancingPriority(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error) {
	// 计算每个节点的得分
	scores := make([]framework.NodeScore, 0, len(nodes))

	// 统计资源总量用于归一化
	var totalCPU int64
	var totalMemory int64
	var maxScore int64 = math.MaxInt64

	for _, node := range nodes {
		totalCPU += node.Status.Allocatable.Cpu().MilliValue()
		totalMemory += node.Status.Allocatable.Memory().Value()
	}

	for _, node := range nodes {
		nodeCPU := node.Status.Allocatable.Cpu().MilliValue()
		nodeMemory := node.Status.Allocatable.Memory().Value()

		// 计算CPU使用率
		cpuUsage := 0.0
		if totalCPU > 0 {
			cpuUsage = float64(nodeCPU) / float64(totalCPU)
		}

		// 计算内存使用率
		memoryUsage := 0.0
		if totalMemory > 0 {
			memoryUsage = float64(nodeMemory) / float64(totalMemory)
		}

		// 资源越少得分越高(反向指标)
		score := int64((1 - cpuUsage) * float64(maxScore/2))
		score += int64((1 - memoryUsage) * float64(maxScore/2))

		scores = append(scores, framework.NodeScore{
			Name:  node.Name,
			Score: score,
		})
	}

	return framework.NodePluginScores{
		NodeScores: scores,
	}, nil
}

// customLabelMatchingFactory 创建标签匹配Priority
func customLabelMatchingFactory() framework.RegisterPriorityFunc {
	return func(registry runtime.Object, weight int32) (framework.PriorityFunction, error) {
		return customLabelMatchingPriority, nil
	}
}

// customLabelMatchingPriority 标签匹配打分
// 节点标签与Pod需求匹配度越高得分越高
func customLabelMatchingPriority(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error) {
	scores := make([]framework.NodeScore, 0, len(nodes))

	// 获取Pod的标签选择器
	selector := pod.Spec.NodeSelector

	for _, node := range nodes {
		matchCount := 0
		totalCount := len(selector)

		for key, value := range selector {
			if nodeValue, ok := node.Labels[key]; ok && nodeValue == value {
				matchCount++
			}
		}

		// 计算得分
		var score int64
		if totalCount > 0 {
			score = int64(float64(matchCount) / float64(totalCount) * 100)
		} else {
			score = 100 // 没有标签要求时给满分
		}

		scores = append(scores, framework.NodeScore{
			Name:  node.Name,
			Score: score,
		})
	}

	return framework.NodePluginScores{
		NodeScores: scores,
	}, nil
}

// customLoadBalancingFactory 创建负载均衡Priority
func customLoadBalancingFactory() framework.RegisterPriorityFunc {
	return func(registry runtime.Object, weight int32) (framework.PriorityFunction, error) {
		return customLoadBalancingPriority, nil
	}
}

// customLoadBalancingPriority 负载均衡打分
// 根据节点当前负载情况打分，负载越低得分越高
func customLoadBalancingPriority(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error) {
	scores := make([]framework.NodeScore, 0, len(nodes))

	// 统计最大和最小负载
	var maxLoad int64 = math.MinInt64
	var minLoad int64 = math.MaxInt64

	// 计算每个节点的当前负载(使用CPU和内存请求之和)
	nodeLoads := make(map[string]int64)
	for _, node := range nodes {
		load := calculateNodeLoad(node)
		nodeLoads[node.Name] = load
		if load > maxLoad {
			maxLoad = load
		}
		if load < minLoad {
			minLoad = load
		}
	}

	// 计算得分
	loadRange := maxLoad - minLoad
	if loadRange == 0 {
		loadRange = 1 // 避免除零
	}

	for _, node := range nodes {
		load := nodeLoads[node.Name]
		// 负载越低得分越高
		score := int64(100 - (load-minLoad)*100/loadRange)
		scores = append(scores, framework.NodeScore{
			Name:  node.Name,
			Score: score,
		})
	}

	return framework.NodePluginScores{
		NodeScores: scores,
	}, nil
}

// calculateNodeLoad 计算节点负载
func calculateNodeLoad(node *v1.Node) int64 {
	var cpuLoad int64
	var memoryLoad int64

	// 获取节点上所有Pod的请求
	for _, pod := range node.Status.Pods {
		for _, container := range pod.Spec.Containers {
			if container.Resources.Requests.Cpu() != nil {
				cpuLoad += container.Resources.Requests.Cpu().MilliValue()
			}
			if container.Resources.Requests.Memory() != nil {
				memoryLoad += container.Resources.Requests.Memory().Value()
			}
		}
	}

	// 综合负载(CPU * 1 + Memory * 0.0001)
	return cpuLoad + memoryLoad/10000
}

// customZoneAwarenessFactory 创建区域感知Priority
func customZoneAwarenessFactory() framework.RegisterPriorityFunc {
	return func(registry runtime.Object, weight int32) (framework.PriorityFunction, error) {
		return customZoneAwarenessPriority, nil
	}
}

// customZoneAwarenessPriority 区域感知打分
// 优先将Pod调度到与其它Pod不同区域的节点(提高可用性)
func customZoneAwarenessPriority(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error) {
	scores := make([]framework.NodeScore, 0, len(nodes))

	// 统计每个区域的Pod数量
	zoneCounts := make(map[string]int)
	for _, node := range nodes {
		zone := getNodeZone(node)
		zoneCounts[zone]++
	}

	// 获取Pod所在区域(如果有的话)
	podZone := getPodPreferredZone(pod)

	for _, node := range nodes {
		nodeZone := getNodeZone(node)

		var score int64 = 50 // 默认分数

		// 如果Pod有区域偏好
		if podZone != "" {
			if nodeZone == podZone {
				score = 100 // 同一区域优先
			} else {
				score = 0 // 不同区域
			}
		} else {
			// Pod没有区域偏好时，优先调度到Pod数量少的区域
			if zoneCounts[nodeZone] == 0 {
				score = 100
			} else {
				score = int64(100 - zoneCounts[nodeZone]*10)
				if score < 0 {
					score = 0
				}
			}
		}

		scores = append(scores, framework.NodeScore{
			Name:  node.Name,
			Score: score,
		})
	}

	return framework.NodePluginScores{
		NodeScores: scores,
	}, nil
}

// getNodeZone 获取节点所在区域
func getNodeZone(node *v1.Node) string {
	if zone, ok := node.Labels["topology.kubernetes.io/zone"]; ok {
		return zone
	}
	if zone, ok := node.Labels["failure-domain.beta.kubernetes.io/zone"]; ok {
		return zone
	}
	return "default-zone"
}

// getPodPreferredZone 获取Pod优先调度的区域
func getPodPreferredZone(pod *v1.Pod) string {
	// 从节点选择器获取区域信息
	if pod.Spec.NodeSelector != nil {
		if zone, ok := pod.Spec.NodeSelector["topology.kubernetes.io/zone"]; ok {
			return zone
		}
		if zone, ok := pod.Spec.NodeSelector["failure-domain.beta.kubernetes.io/zone"]; ok {
			return zone
		}
	}
	return ""
}
