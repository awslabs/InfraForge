// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	
	"github.com/awslabs/InfraForge/core/config"
	"github.com/awslabs/InfraForge/core/manager"
	"github.com/awslabs/InfraForge/core/partition"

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
	stack := awscdk.NewStack(app, jsii.String(infraConfig.Global.StackName), &awscdk.StackProps{
		Env: stackEnvironment(infraConfig),
	})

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

// stackEnvironment 返回堆栈要绑定的账号与区域，拿不到时返回 nil。
//
// 为什么需要绑定：复用已有资源要走 CDK 的 *_FromLookup（目前是 vpc 的 vpcId，
// 见 forges/aws/vpc/vpc.go），那是合成期的 context 查询，CDK 要求堆栈带确切的
// account/region，否则直接 panic StackAccountRegionNotSpecified —— 配置里只要
// 写了 vpcId 就必然失败，与权限和区域无关。
//
// 这些堆栈本来就不是跨环境可移植的：AMI ID 由 ami-lookup 在合成期解析成具体 ID
// 后写死，可用区名由 DescribeAvailabilityZones 查出后写死，ARN 还要按分区
// （aws / aws-cn）拼。声明成 env-agnostic 只是名义上的，绑定账号与区域是把声明
// 对齐到既有事实，而不是新增限制。
//
// 默认返回 nil，只有确实需要时才绑定。这样既修好了 vpcId，又不会让现有配置的
// 模板发生变化：一旦绑定，CDK 会把 AWS::AccountId / AWS::Region 伪参数在合成期
// 解析成字面量（解析后的值完全相同，CloudFormation 不会因此更新任何资源），但
// cdk diff 会显示一大批文字差异，淹没真实改动。需要绑定的两种情形：
//  1. 配置里显式写了 global.accountId 或 global.region —— 使用者主动要求绑定。
//  2. 配置用到了必须做 context 查询的功能（目前是 vpc 的 vpcId）。
//
// 取值次序，前者优先：
//  1. 配置 global.accountId / global.region —— 显式写在配置里，与本项目
//     「用配置描述基础设施」的方式一致，直接运行二进制时也有效。
//  2. 环境变量 CDK_DEFAULT_ACCOUNT / CDK_DEFAULT_REGION —— CDK CLI 执行 app 时
//     必然注入（bootstrap.sh / deploy.sh 都经由 cdk 调用），因此常规部署无需配置。
//  3. 区域再回落到 SDK 已经解析出来的那个（partition.DefaultRegion，由 registry
//     的 init 设定），以免与其余代码用的区域不一致。
//
// 两者缺一就返回 nil，保持原来的 env-agnostic 行为：绝不用空字符串伪造账号，
// 那会合成出一个指向空账号的堆栈，比直接报错更难排查。
func stackEnvironment(infraConfig *config.Config) *awscdk.Environment {
	global := infraConfig.Global

	if global.AccountId == "" && global.Region == "" && !needsContextLookup(infraConfig) {
		return nil
	}

	account := global.AccountId
	if account == "" {
		account = os.Getenv("CDK_DEFAULT_ACCOUNT")
	}

	region := global.Region
	if region == "" {
		region = os.Getenv("CDK_DEFAULT_REGION")
	}
	if region == "" {
		region = partition.DefaultRegion
	}

	if account == "" || region == "" {
		return nil
	}

	return &awscdk.Environment{
		Account: jsii.String(account),
		Region:  jsii.String(region),
	}
}

// needsContextLookup 判断这份配置是否用到了必须做合成期 context 查询的功能。
//
// 目前只有一种：vpc 配置里写了 vpcId（复用已有 VPC，走 Vpc_FromLookup）。
//
// 读取次序与 ForgeManager.CreateVPC 保持一致（core/manager/forgemanager.go）——
// 有 instances 就只看第一个，否则看 defaults。必须一致：若这里判定要绑定而
// CreateVPC 读的是另一处，就会出现「绑定了却仍然 panic」或者反过来。
func needsContextLookup(infraConfig *config.Config) bool {
	forge, ok := infraConfig.Forges["vpc"]
	if !ok {
		return false
	}

	raw := forge.Defaults
	if len(forge.Instances) > 0 {
		raw = forge.Instances[0]
	}

	var probe struct {
		VpcId string `json:"vpcId"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}

	return probe.VpcId != ""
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
