# Kubernetes Custom Scheduler

一个功能完整的自定义 Kubernetes 调度器，基于 Kubernetes 调度框架实现。

## 功能特性

### Predicate 策略 (过滤阶段)
- **CustomResourceCheck**: 检查节点的 CPU、内存、存储资源是否满足 Pod 需求
- **CustomLabelCheck**: 检查节点的标签是否符合 Pod 的节点选择器要求
- **CustomTaintCheck**: 检查 Pod 是否容忍节点的污点
- **CustomAffinityCheck**: 检查节点亲和性规则

### Priority 策略 (打分阶段)
- **CustomResourceBalancing**: 根据节点资源使用率打分，资源越充裕得分越高
- **CustomLabelMatching**: 根据节点标签与 Pod 需求的匹配程度打分
- **CustomLoadBalancing**: 根据节点当前负载打分，负载越低得分越高
- **CustomZoneAwareness**: 区域感知调度，优先将 Pod 调度到资源充足且与其他 Pod 不同可用区的节点

## 项目结构

```
k8scustomscheduler/
├── main.go                           # 主程序入口
├── go.mod                            # Go 模块定义
├── pkg/
│   ├── framework/
│   │   └── plugin.go                  # 调度器框架插件定义
│   ├── plugins/
│   │   ├── predicates/
│   │   │   └── predicates.go          # 自定义 Predicate 实现
│   │   └── priorities/
│   │       └── priorities.go          # 自定义 Priority 实现
│   └── scheduler/
│       └── scheduler.go              # 调度器核心实现
└── deploy/
    ├── custom-scheduler-configmap.yaml    # 调度器配置
    ├── custom-scheduler-rbac.yaml          # RBAC 权限配置
    ├── custom-scheduler-deployment.yaml    # 调度器 Deployment
    └── sample-pod.yaml                    # 示例 Pod
```

## 快速开始

### 前置要求
- Kubernetes 1.28+
- Go 1.21+
- Docker (用于构建镜像)

### 构建调度器

```bash
# 克隆项目
git clone https://github.com/yourname/k8scustomscheduler.git
cd k8scustomscheduler

# 下载依赖
go mod tidy

# 构建
go build -o custom-scheduler ./main.go
```

### 构建 Docker 镜像

```bash
# 构建镜像
docker build -t your-registry/custom-scheduler:v1.0.0 .

# 推送镜像
docker push your-registry/custom-scheduler:v1.0.0
```

### 部署到 Kubernetes

```bash
# 1. 应用 RBAC 配置
kubectl apply -f deploy/custom-scheduler-rbac.yaml

# 2. 应用调度器配置
kubectl apply -f deploy/custom-scheduler-configmap.yaml

# 3. 部署调度器
kubectl apply -f deploy/custom-scheduler-deployment.yaml

# 4. 验证调度器状态
kubectl get pods -n kube-system -l app=custom-scheduler
```

## 使用自定义调度器

### 创建使用自定义调度器的 Pod

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: my-app
spec:
  # 指定使用 custom-scheduler
  schedulerName: custom-scheduler
  containers:
    - name: my-app
      image: my-app:latest
      resources:
        requests:
          cpu: "100m"
          memory: "128Mi"
```

### 查看 Pod 调度结果

```bash
# 查看 Pod 事件
kubectl describe pod <pod-name>

# 查看 Pod 被哪个调度器调度
kubectl get pod <pod-name> -o jsonpath='{.spec.schedulerName}'
```

## 自定义配置

### 修改 Predicate/Priority 策略

编辑 `pkg/plugins/predicates/predicates.go` 和 `pkg/plugins/priorities/priorities.go` 文件来自定义调度策略。

### 修改调度器配置

编辑 `deploy/custom-scheduler-configmap.yaml` 文件来修改调度器配置：

```yaml
apiVersion: kubescheduler.config.k8s.io/v1
kind: SchedulerConfiguration
profiles:
  - schedulerName: custom-scheduler
    plugins:
      filter:
        enabled:
          - name: CustomResourceCheck
          - name: CustomLabelCheck
      score:
        enabled:
          - name: CustomResourceBalancing
            weight: 50
```

## 扩展开发

### 添加新的 Predicate

1. 在 `pkg/plugins/predicates/predicates.go` 中实现新的 Predicate：

```go
type CustomPredicate struct {
    name string
}

func (p *CustomPredicate) Name() string {
    return p.name
}

func (p *CustomPredicate) Filter(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodeInfo *framework.NodeInfo) *framework.Status {
    // 实现过滤逻辑
    return nil
}
```

2. 在 `RegisterCustomPredicates` 函数中注册新的 Predicate

### 添加新的 Priority

1. 在 `pkg/plugins/priorities/priorities.go` 中实现新的 Priority：

```go
func CustomPriority(ctx context.Context, state *framework.CycleState, pod *v1.Pod, nodes []*v1.Node) (framework.NodePluginScores, error) {
    scores := make([]framework.NodeScore, 0, len(nodes))
    // 实现打分逻辑
    return framework.NodePluginScores{NodeScores: scores}, nil
}
```

2. 在 `RegisterCustomPriorities` 函数中注册新的 Priority

## 测试

```bash
# 运行单元测试
go test ./pkg/plugins/... -v

# 运行集成测试
go test ./pkg/scheduler/... -v -integration
```

## License

MIT License
# k8scustomscheduler
# k8scustomscheduler
