// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os"
	
	"github.com/awslabs/InfraForge/core/config"
	"github.com/awslabs/InfraForge/core/manager"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/jsii-runtime-go"
)

var (
	Version   = "dev"
	BuildDate = "unknown"
	GitCommit = "unknown"
)

func main() {
	defer jsii.Close()

	// Parse command line flags
	var showVersion = flag.Bool("version", false, "Show version information")
	flag.Parse()

	if *showVersion {
		fmt.Printf("InfraForge %s\n", Version)
		fmt.Printf("Build Date: %s\n", BuildDate)
		fmt.Printf("Git Commit: %s\n", GitCommit)
		os.Exit(0)
	}

	/*
	// 防止 CDK 重复执行，虽可以提速，但有可能导致资源被清理
	if os.Getenv("CDK_CONTEXT_JSON") != "" {
		return
	}
	*/

	// 加载配置
	infraConfig, err := config.LoadConfig("config.json")
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	// 创建 CDK 应用和堆栈
	app := awscdk.NewApp(nil)
	acknowledgeExpectedValidations(app)
	stack := awscdk.NewStack(app, jsii.String(infraConfig.Global.StackName), &awscdk.StackProps{})

	// 创建 ForgeManager
	forgeManager := manager.NewForgeManager(stack, infraConfig.Global.DualStack)

	// 创建 VPC
	if err := forgeManager.CreateVPC(infraConfig); err != nil {
		fmt.Printf("Error creating VPC: %v\n", err)
		os.Exit(1)
	}

	// 处理所有启用的 forges
	for _, instanceId := range infraConfig.EnabledForges {
		if err := forgeManager.CreateForge(instanceId, infraConfig); err != nil {
			fmt.Printf("Error creating forge %s: %v\n", instanceId, err)
			os.Exit(1)
		}
	}

	// 合成 CloudFormation 模板
	app.Synth(nil)
}

// acknowledgeExpectedValidations 声明「这些模板校验告警是 InfraForge 的有意设计」。
//
// 背景：aws-cdk-lib 2.266.0 起默认启用 CloudFormationValidatePlugin，每次 synth 都会把
// 一组最佳实践规则的违反打印出来。对默认插件而言这些只是告警（error/fatal 会被降级成
// warning 并强制 report.success=true），不会让 synth 失败；但一旦有人打开 context
// @aws-cdk/core:strictCfnValidateErrors，它们就会变成硬失败。
//
// 下面四条在 InfraForge 里都是配置驱动的既定行为，不是缺陷，所以显式 acknowledge：
// 既消掉每次 synth/diff 的噪声（否则会淹没真实差异），也避免将来被 strict 模式卡住。
//
// 刻意不用 CDK_VALIDATION=false 整体关闭校验：那会连同真正该管的新规则一起屏蔽，
// 而且要求每个使用者都记得设环境变量。acknowledge 是逐条生效的，未声明的规则照常报出。
func acknowledgeExpectedValidations(app awscdk.App) {
	awscdk.Validations_Of(app).Acknowledge(
		&awscdk.Acknowledgment{
			Id: jsii.String("CloudFormation-Validate::W2501"),
			Reason: jsii.String("RDS/Grafana 口令按设计以明文写入模板与 Secrets Manager：" +
				"ParallelCluster 的 Slurm accounting 要求 PasswordSecretArn 指向纯文本 secret，" +
				"Grafana 的 Helm values 也需要明文；口令由 GetOrCreateSecretPassword 生成并复用已有 secret。"),
		},
		&awscdk.Acknowledgment{
			Id: jsii.String("CloudFormation-Validate::W2508"),
			Reason: jsii.String("安全组开放范围完全由配置的 allowedPorts/allowedPortsIpv6 决定，" +
				"出货默认放通 22 便于首次登录；要收窄就改配置，不应由模板校验代为决定。"),
		},
		&awscdk.Acknowledgment{
			Id: jsii.String("CloudFormation-Validate::W3010"),
			Reason: jsii.String("azIndex 有意把资源固定到指定可用区：放置组、EFA、FSx Lustre " +
				"以及 HPC 的低延迟要求都需要同 AZ，不能交给 CloudFormation 自动选择。"),
		},
		&awscdk.Acknowledgment{
			Id: jsii.String("CloudFormation-Validate::W9010"),
			Reason: jsii.String("固定 AMI ID 正是 ami-lookup 的目的：合成时解析出当时最新镜像并写死，" +
				"避免后续部署因镜像漂移而替换实例；要锁定版本就把 osImage 填进配置。"),
		},
	)
}
