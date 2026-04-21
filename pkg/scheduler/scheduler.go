/*
自定义调度器核心实现
*/
package scheduler

import (
	"context"
	"fmt"
	"time"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/events"
	"k8s.io/klog/v2"
	"k8s.io/kubernetes/pkg/scheduler"
	"k8s.io/kubernetes/pkg/scheduler/apis/config"
	"k8s.io/kubernetes/pkg/scheduler/apis/config/scheme"
	"k8s.io/kubernetes/pkg/scheduler/framework"
	"k8s.io/kubernetes/pkg/scheduler/profile"
)

// CustomScheduler 自定义调度器
type CustomScheduler struct {
	clientset       kubernetes.Interface
	informerFactory informers.SharedInformerFactory
	scheduler       *scheduler.Scheduler
	profile         *config.KubeSchedulerProfile
}

// NewCustomScheduler 创建自定义调度器
func NewCustomScheduler(clientset kubernetes.Interface, configFile string) (*CustomScheduler, error) {
	// 加载调度器配置
	schedulerConfig, err := loadSchedulerConfig(configFile)
	if err != nil {
		return nil, fmt.Errorf("加载调度器配置失败: %w", err)
	}

	// 创建调度器
	sched, err := scheduler.New(
		clientset,
		informerFactory,
		profile.NewRecorderFactory(eventBroadcaster),
		schedulerConfig,
		scheduler.WithProfiles(schedulerConfig.Profiles),
		scheduler.WithAlgorithmSource(schedulerConfig.AlgorithmSource),
	)
	if err != nil {
		return nil, fmt.Errorf("创建调度器失败: %w", err)
	}

	return &CustomScheduler{
		clientset:       clientset,
		informerFactory: informerFactory,
		scheduler:       sched,
		profile:         schedulerConfig.Profiles[0],
	}, nil
}

// loadSchedulerConfig 加载调度器配置
func loadSchedulerConfig(configFile string) (*config.KubeSchedulerConfiguration, error) {
	if configFile == "" {
		// 使用默认配置
		return getDefaultConfig(), nil
	}

	// 从文件加载配置
	data, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	// 解码配置
	configObj, _, err := scheme.Codecs.UniversalDecoder().Decode(data, nil)
	if err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	schedulerConfig, ok := configObj.(*config.KubeSchedulerConfiguration)
	if !ok {
		return nil, fmt.Errorf("配置类型错误: 期望 *config.KubeSchedulerConfiguration, 实际 %T", configObj)
	}

	return schedulerConfig, nil
}

// getDefaultConfig 获取默认配置
func getDefaultConfig() *config.KubeSchedulerConfiguration {
	return &config.KubeSchedulerConfiguration{
		AlgorithmSource: config.SchedulerAlgorithmSource{
			Provider: "CustomScheduler",
		},
		Profiles: []config.KubeSchedulerProfile{
			{
				SchedulerName: "custom-scheduler",
				Plugins: &config.Plugins{
					Filter: config.PluginSet{
						Enabled: []config.Plugin{
							{Name: "CustomResourceCheck"},
							{Name: "CustomLabelCheck"},
							{Name: "CustomTaintCheck"},
							{Name: "CustomAffinityCheck"},
						},
					},
					Score: config.PluginSet{
						Enabled: []config.Plugin{
							{Name: "CustomResourceBalancing", Weight: 50},
							{Name: "CustomLabelMatching", Weight: 30},
							{Name: "CustomLoadBalancing", Weight: 20},
						},
					},
				},
			},
		},
	}
}

// Run 启动调度器
func (s *CustomScheduler) Run(ctx context.Context) error {
	// 启动 informer factory
	s.informerFactory.Start(ctx.Done())
	s.informerFactory.WaitForCacheSync(ctx.Done())

	// 启动调度器
	go s.scheduler.Run(ctx)

	klog.Info("自定义调度器已启动")
	<-ctx.Done()
	klog.Info("自定义调度器已停止")
	return nil
}

// SchedulePod 调度Pod
func (s *CustomScheduler) SchedulePod(ctx context.Context, pod *v1.Pod) (*framework.NodeName, *framework.Status) {
	return s.scheduler.SchedulePod(ctx, pod)
}

// UnreservePod 取消预留
func (s *CustomScheduler) UnreservePod(ctx context.Context, pod *v1.Pod) {
	s.scheduler.UnreservePod(ctx, pod)
}
