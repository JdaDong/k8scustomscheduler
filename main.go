/*
Custom Kubernetes Scheduler
主程序入口
*/
package main

import (
	"fmt"
	"os"

	"k8s.io/component-base/version"
	"k8s.io/kubernetes/cmd/kube-scheduler/app"
	"github.com/yourname/k8scustomscheduler/pkg/scheduler"
	"github.com/yourname/k8scustomscheduler/pkg/framework"
)

func main() {
	// 打印版本信息
	fmt.Printf("Custom Kubernetes Scheduler v%s\n", version.Get().GitVersion)

	// 创建调度器选项
	command := app.NewSchedulerCommand(
		app.WithPlugin(framework.Name, framework.New),
	)

	// 设置命令行参数
	pflag.CommandLine = app.NewViperConfigFlags()
	pflag.Parse()

	// 运行调度器
	if err := command.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "调度器执行失败: %v\n", err)
		os.Exit(1)
	}
}
