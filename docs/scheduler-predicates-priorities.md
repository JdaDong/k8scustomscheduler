# Kubernetes 自定义调度器 - 节点筛选与打分实现

## 概述

自定义调度器的核心功能分为两个阶段：
1. **Predicate 过滤阶段** - 过滤不满足条件的节点
2. **Priority 打分阶段** - 对通过的节点进行排序

## 节点筛选 (Predicate) 实现

Predicate 通过 `Filter` 方法过滤不满足条件的节点，返回 `framework.Status` 表示结果。

### 核心接口

```go
type Predicate interface {
    Name() string
    Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status
}
```

### 项目中的 Predicate 实现

| 插件 | 作用 |
|------|------|
| `CustomResourceCheck` | 检查 CPU/内存/存储是否满足 Pod 请求 |
| `CustomLabelCheck` | 检查节点标签是否符合 `nodeSelector` |
| `CustomTaintCheck` | 检查 Pod 是否容忍节点污点 |
| `CustomAffinityCheck` | 检查节点亲和性规则 |

### 资源检查示例

```go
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
```

### 标签检查示例

```go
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
```

---

## 节点打分 (Priority) 实现

Priority 通过 `PriorityFunction` 对通过的节点进行排序，返回得分。

### 核心接口

```go
type PriorityFunction func(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error)
```

### 项目中的 Priority 实现

| 插件 | 作用 | 权重 |
|------|------|------|
| `CustomResourceBalancing` | 资源越多得分越高 | 50 |
| `CustomLabelMatching` | 标签匹配度越高得分越高 | 30 |
| `CustomLoadBalancing` | 当前负载越低得分越高 | 20 |
| `CustomZoneAwareness` | Pod 数量少的区域得分越高 | - |

### 资源均衡打分示例

```go
// customResourceBalancingPriority 资源均衡打分
// 计算节点的资源使用率，使用率越低得分越高
func customResourceBalancingPriority(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error) {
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
```

### 负载均衡打分示例

```go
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
```

### 区域感知打分示例

```go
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
```

---

## 调度流程

```
┌─────────────────────────────────────────────────────────┐
│                      Pod 调度请求                        │
└─────────────────────────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────┐
│  Predicate 过滤阶段 (串行执行)                           │
│  ├─ CustomResourceCheck   → 资源不足? 跳过              │
│  ├─ CustomLabelCheck      → 标签不匹配? 跳过            │
│  ├─ CustomTaintCheck      → 不容忍污点? 跳过            │
│  └─ CustomAffinityCheck   → 亲和性不满足? 跳过          │
└─────────────────────────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────┐
│  Priority 打分阶段 (并行执行，加权求和)                  │
│  ├─ CustomResourceBalancing  × 50                       │
│  ├─ CustomLabelMatching       × 30                       │
│  └─ CustomLoadBalancing      × 20                       │
└─────────────────────────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────┐
│  选择得分最高的节点进行绑定                              │
└─────────────────────────────────────────────────────────┘
```

---

## 文件位置

- **Predicate 实现**: `pkg/plugins/predicates/predicates.go`
- **Priority 实现**: `pkg/plugins/priorities/priorities.go`
- **调度器配置**: `deploy/custom-scheduler-configmap.yaml`
