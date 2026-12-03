// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package parallelcluster

import (
	"fmt"
	"log"
	"strconv"
	"strings"


	"github.com/awslabs/InfraForge/core/config"
	"github.com/awslabs/InfraForge/core/interfaces"
	"github.com/awslabs/InfraForge/core/security"
	"github.com/awslabs/InfraForge/core/utils/list"
	"github.com/awslabs/InfraForge/core/utils/types"
	"github.com/awslabs/InfraForge/core/utils/aws"
	"github.com/awslabs/InfraForge/core/partition"
	"github.com/awslabs/InfraForge/core/dependency"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsec2"
	//"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/jsii-runtime-go"
)

// ParallelClusterInstanceConfig defines the configuration for a ParallelCluster instance
type ParallelClusterInstanceConfig struct {
	config.BaseInstanceConfig
	// Required parameters
	KeyName            string `json:"keyName"`
	// ExistingKeyName 引用账号里已有的 key pair（名称原样使用），栈不创建也不删除它；
	// 优先于 keyName。规则见 aws.ResolveKeyPair。
	ExistingKeyName string `json:"existingKeyName,omitempty"`

	// Optional parameters with defaults
	ClusterName        string `json:"clusterName"`
	Version            string `json:"version"`
	HeadNodeType       string `json:"headNodeType"`
	ComputeNodeType    string `json:"computeNodeType"`
	AzIndex            int    `json:"azIndex"`
	OsType             string `json:"osType"`
	DiskSize           int    `json:"diskSize,omitempty"`
	DiskIops           int    `json:"diskIops,omitempty"`
	DiskThroughput     int    `json:"diskThroughput,omitempty"`
	DiskType           string `json:"diskType,omitempty"`
	
	// CPU节点存储配置
	CpuNodeDiskSize       int    `json:"cpuNodeDiskSize,omitempty"`
	CpuNodeDiskIops       int    `json:"cpuNodeDiskIops,omitempty"`
	CpuNodeDiskThroughput int    `json:"cpuNodeDiskThroughput,omitempty"`
	CpuNodeDiskType       string `json:"cpuNodeDiskType,omitempty"`
	
	// GPU节点存储配置
	GpuNodeDiskSize       int    `json:"gpuNodeDiskSize,omitempty"`
	GpuNodeDiskIops       int    `json:"gpuNodeDiskIops,omitempty"`
	GpuNodeDiskThroughput int    `json:"gpuNodeDiskThroughput,omitempty"`
	GpuNodeDiskType       string `json:"gpuNodeDiskType,omitempty"`
	
	MinSize            int    `json:"minSize,omitempty"`
	MaxSize            int    `json:"maxSize,omitempty"`
	UserDataToken      string `json:"userDataToken"`
	UserDataScriptPath string `json:"userDataScriptPath"`
	
	// Compute resource configuration
	DisableSimultaneousMultithreading *bool  `json:"disableSimultaneousMultithreading,omitempty"`
	AllocationStrategy                string `json:"allocationStrategy,omitempty"`
	SpotAllocationStrategy            string `json:"spotAllocationStrategy,omitempty"`
	ScalingStrategy                   string `json:"scalingStrategy,omitempty"`

	// EFA configuration for CPU queue (逗号分隔，按分组位置对应)
	EnableEfa          string `json:"enableEfa,omitempty"`

	// Placement group configuration for CPU queue (逗号分隔，按分组位置对应)
	PlacementGroupEnabled string `json:"placementGroupEnabled,omitempty"`

	// Database configuration for Slurm accounting (auto-enabled if RDS dependency exists)
	DatabaseName          string `json:"databaseName,omitempty"`  // 数据库名称，需要手动指定
	PlacementGroupId      string `json:"placementGroupId,omitempty"`
	PgAzIndex            string `json:"pgAzIndex,omitempty"` // 逗号分隔，按分组位置对应；兼容字段，建议改用 computeAzIndex

	// 计算队列所在的可用区。写法与 computeNodeType 一致：分号分组，组内逗号列出 AZ，
	// 例如 "1;1,2"；组数比值多时沿用最后一组。0 或不写表示跨所有 AZ（加入本字段之前
	// 的行为）；开了放置组的组始终单 AZ。
	// 与 azIndex 分开，是因为头节点子网建好后 pcluster 不允许再改，而计算队列
	// 的子网可以在更新时调整 —— 想换计算节点 AZ 时只改这个字段。
	// 规则见 resolveQueueAzs。
	ComputeAzIndex    string `json:"computeAzIndex,omitempty"`
	GpuComputeAzIndex string `json:"gpuComputeAzIndex,omitempty"`

	// Spot queue configuration (逗号分隔，按分组位置对应)
	DisableCpuSpotQueue string `json:"disableCpuSpotQueue,omitempty"`
	DisableGpuSpotQueue string `json:"disableGpuSpotQueue,omitempty"`

	// GPU queue configuration
	EnableGpuQueue     *bool  `json:"enableGpuQueue,omitempty"`
	GpuInstanceType    string `json:"gpuInstanceType,omitempty"`
	GpuMinSize         int    `json:"gpuMinSize,omitempty"`
	GpuMaxSize         int    `json:"gpuMaxSize,omitempty"`

	// spot 队列每个计算资源的 MaxCount。不写时沿用 maxSize / gpuMaxSize（改动前的行为）。
	// spot 队列的 MinCount 固定为 0：spot 节点随时可能被回收，不适合常驻。
	SpotMaxSize    int `json:"spotMaxSize,omitempty"`
	GpuSpotMaxSize int `json:"gpuSpotMaxSize,omitempty"`
	
	// EFA configuration for GPU queue (逗号分隔，按分组位置对应)
	GpuEnableEfa       string `json:"gpuEnableEfa,omitempty"`

	// Placement group configuration for GPU queue (逗号分隔，按分组位置对应)
	GpuPlacementGroupEnabled string `json:"gpuPlacementGroupEnabled,omitempty"`
	GpuPgAzIndex            string `json:"gpuPgAzIndex,omitempty"`

	// NICE DCV configuration
	EnableDcv          *bool  `json:"enableDcv,omitempty"`
	DcvPort            int    `json:"dcvPort,omitempty"`

	// Timeout settings
	HeadNodeBootstrapTimeout   int `json:"headNodeBootstrapTimeout,omitempty"`
	
	// 端口配置
	AllowedPorts     string `json:"allowedPorts,omitempty"`      // 允许的端口配置
	AllowedPortsIpv6 string `json:"allowedPortsIpv6,omitempty"`  // IPv6端口配置
	ComputeNodeBootstrapTimeout int `json:"computeNodeBootstrapTimeout,omitempty"`

	// Custom AMI configuration
	CustomAmi          string `json:"customAmi,omitempty"`          // 自定义 AMI ID
	ComputeCustomAmi   string `json:"computeCustomAmi,omitempty"`   // 计算节点自定义 AMI ID

	// Additional configuration
	Policies  string `json:"policies,omitempty"`
	DependsOn string `json:"dependsOn"`

	// Tags: 扁平字符串格式 "Key1=Value1,Key2=Value2"
	Tags        string `json:"tags,omitempty"`        // 集群顶层 tags，应用于所有资源（含 HeadNode）
	CpuNodeTags string `json:"cpuNodeTags,omitempty"` // CPU 队列 tags（cpu / cpu-spot）
	GpuNodeTags string `json:"gpuNodeTags,omitempty"` // GPU 队列 tags（gpu / gpu-spot）
}

// ParallelClusterForge implements the Forge interface for AWS ParallelCluster
// defaultParallelClusterVersion 是配置未写 version 时使用的 ParallelCluster 版本。
// 3.16.3 已实测部署通过；其自定义资源模板在 cn-north-1、cn-northwest-1、us-east-1、
// ap-northeast-1 均可下载，参数（AdditionalIamPolicies、CustomBucket、CustomLambdaRole）
// 与 3.14.2 相同。
const defaultParallelClusterVersion = "3.16.3"

type ParallelClusterForge struct {
	cluster awscdk.CustomResource
}

// Create implements the Forge interface
func (f *ParallelClusterForge) Create(ctx *interfaces.ForgeContext) interface{} {
	pcInstance, ok := (*ctx.Instance).(*ParallelClusterInstanceConfig)
	if !ok {
		fmt.Printf("Error: Failed to cast instance to ParallelClusterInstanceConfig\n")
		return nil
	}

	if pcInstance.KeyName == "" {
		pcInstance.KeyName = "pcluster"
	}

	// 头节点 SSH 用的 key：existingKeyName 引用已有 key（不创建），否则由栈创建
	// <keyName>-linux-<region>（与原来一致）。
	sshKeyName := pcInstance.ExistingKeyName
	if sshKeyName == "" {
		aws.CreateOrGetKeyPair(ctx.Stack, pcInstance.KeyName, "Linux")
		sshKeyName = fmt.Sprintf("%s-linux-%s", pcInstance.KeyName, partition.DefaultRegion)
	}
	//keyPair := aws.CreateOrGetKeyPair(ctx.Stack, pcInstance.KeyName, "Linux")

	// 获取当前区域的所有可用区
	// 移除未使用的 availabilityZones 变量
	// availabilityZones := ctx.VPC.AvailabilityZones()

	// 创建子网选择对象
	headNodeSelection := &awsec2.SubnetSelection{
		SubnetType: ctx.SubnetType,
	}

	computeNodeSelection := &awsec2.SubnetSelection{
		SubnetType: awsec2.SubnetType_PRIVATE_WITH_EGRESS,
	}

	// 使用 VPC 的 SelectSubnets 方法获取子网
	selectedHeadNodeSubnets := ctx.VPC.SelectSubnets(headNodeSelection)
	selectedComputeNodeSubnets := ctx.VPC.SelectSubnets(computeNodeSelection)

	// 获取子网切片
	headNodeSubnets := selectedHeadNodeSubnets.Subnets
	computeNodeSubnets := selectedComputeNodeSubnets.Subnets

	// 首先解引用指针，获取切片
	subnets := *computeNodeSubnets

	// 创建一个字符串切片来存储所有子网 ID
	computeNodeSubnetIds := make([]string, len(subnets))
	for i, subnet := range subnets {
		computeNodeSubnetIds[i] = *subnet.SubnetId()  // 假设 SubnetId() 返回 *string
	}

	// 确保有可用的子网
	if len(*headNodeSubnets) == 0 {
		// 处理没有子网的情况

		panic("No subnets available for head node")
	}

	// 使用统一的子网选择函数选择头节点子网
	headNodeSubnet := aws.SelectSubnetByAzIndex(pcInstance.AzIndex, ctx.VPC, ctx.SubnetType)

	// 这里我们使用传入的sg作为头节点安全组，使用ctx.Dependencies中的private安全组作为计算节点安全组
	// 假设ctx.Dependencies中包含了securityGroups
	var computeNodeSg awsec2.SecurityGroup
	if privateSg, ok := ctx.Dependencies["private"].(awsec2.SecurityGroup); ok {
		computeNodeSg = privateSg
	} else {
		// 如果没有找到预定义的私有安全组，则使用传入的sg作为备选
		computeNodeSg = ctx.SecurityGroups.Default
	}

	// Create the ParallelCluster provider stack
	providerStack := awscdk.NewNestedStack(ctx.Stack, jsii.String(fmt.Sprintf("%s-provider", pcInstance.ID)), &awscdk.NestedStackProps{})

	/*
	// Create the provider resource
	providerResource := awscdk.NewCfnCustomResource(providerStack, jsii.String(fmt.Sprintf("%s-provider-resource", pcInstance.ID)), &awscdk.CfnCustomResourceProps{
		ServiceToken: jsii.String(fmt.Sprintf(
			"https://${AWS::Region}-aws-parallelcluster.s3.${AWS::Region}.${AWS::URLSuffix}/parallelcluster/%s/templates/custom_resource/cluster.yaml",
			pcInstance.Version,
		)),
		ServiceTimeout: jsii.Number(1800),
	})
	*/

	// 不写 version 时 URL 会拼成 .../parallelcluster//templates/...，部署时才失败。
	if pcInstance.Version == "" {
		pcInstance.Version = defaultParallelClusterVersion
	}

	// 创建Provider Stack作为嵌套堆栈
	var templateUrl string
	if partition.DefaultPartition == "aws-cn" {
		templateUrl = fmt.Sprintf(
			"https://%s-aws-parallelcluster.s3.%s.amazonaws.com.cn/parallelcluster/%s/templates/custom_resource/cluster.yaml",
			partition.DefaultRegion,
			partition.DefaultRegion,
			pcInstance.Version,
		)
	} else {
		templateUrl = fmt.Sprintf(
			"https://%s-aws-parallelcluster.s3.%s.amazonaws.com/parallelcluster/%s/templates/custom_resource/cluster.yaml",
			partition.DefaultRegion,
			partition.DefaultRegion,
			pcInstance.Version,
		)
	}

	// Create ParallelCluster provider resource with Lambda execution role
	// AdditionalIamPolicies are attached to the Lambda role (not HeadNode) to allow:
	// - AmazonSSMManagedInstanceCore: Required for ParallelCluster operations
	// - IAMFullAccess: Required to attach/detach IAM policies to HeadNode role
	// - AmazonEC2FullAccess: Required to tag EC2 instances/volumes when cluster Tags are specified
	providerResource := awscdk.NewCfnStack(providerStack, jsii.String(fmt.Sprintf("%s-provider-resource", pcInstance.ID)), &awscdk.CfnStackProps{
		TemplateUrl: jsii.String(templateUrl),
		Parameters: &map[string]*string{
			"AdditionalIamPolicies": jsii.String(fmt.Sprintf("arn:%s:iam::aws:policy/AmazonSSMManagedInstanceCore,arn:%s:iam::aws:policy/IAMFullAccess,arn:%s:iam::aws:policy/AmazonEC2FullAccess,arn:%s:iam::aws:policy/SecretsManagerReadWrite", partition.DefaultPartition, partition.DefaultPartition, partition.DefaultPartition, partition.DefaultPartition)),
		},
	})

	// Create IAM role for ParallelCluster
	/*
	clusterRole := awsiam.NewRole(ctx.Stack, jsii.String(fmt.Sprintf("%s-role", pcInstance.ID)), &awsiam.RoleProps{
		AssumedBy: awsiam.NewServicePrincipal(jsii.String("ec2.amazonaws.com"), &awsiam.ServicePrincipalOpts{}),
		ManagedPolicies: &[]awsiam.IManagedPolicy{
			awsiam.ManagedPolicy_FromAwsManagedPolicyName(jsii.String("AmazonSSMManagedInstanceCore")),
		},
		Description: jsii.String("Role for ParallelCluster instances"),
	})


	if pcInstance.AdditionalPolicies != "" {
		aws.AddManagedPolicies(clusterRole, pcInstance.AdditionalPolicies)
	}
	*/

	// Create the cluster configuration
	clusterConfig := map[string]interface{}{
		"Image": buildImageConfig(pcInstance),
		"HeadNode": map[string]interface{}{
			"InstanceType": pcInstance.HeadNodeType,
			"Networking": map[string]interface{}{
				"SubnetId": headNodeSubnet.SubnetId(),
				"SecurityGroups": []string{*ctx.SecurityGroups.Default.SecurityGroupId()}, // 使用传入的安全组
			},
			"Ssh": map[string]interface{}{
				"KeyName": sshKeyName,
			},
			"Iam": map[string]interface{}{
				"AdditionalIamPolicies": buildAdditionalIamPolicies(pcInstance.Policies, types.GetBoolValue(pcInstance.EnableDcv, false), partition.DefaultPartition),
			},
			"LocalStorage": map[string]interface{}{
				"RootVolume": buildVolumeConfig(
					pcInstance.DiskSize,
					pcInstance.DiskIops,
					pcInstance.DiskThroughput,
					pcInstance.DiskType,
				),
			},
		},
		"Scheduling": map[string]interface{}{
			"Scheduler": "slurm",
			"SlurmQueues": getSlurmQueues(pcInstance, computeNodeSubnetIds, computeNodeSg, ctx),
		},
	}
	
	// 头节点的 OnNodeConfigured：与计算队列一致，只有给了 userDataToken 才下发。
	// 原先这里写在字面量里、不加判断，没有 token 时会输出 Script: "" 与 Args: [""]，
	// 而 pcluster 要求 Script 是 s3:// 或 https:// 地址。
	if pcInstance.UserDataToken != "" {
		headNode := clusterConfig["HeadNode"].(map[string]interface{})
		headNode["CustomActions"] = map[string]interface{}{
			"OnNodeConfigured": map[string]interface{}{
				"Script": getOnNodeConfiguredScriptPath(pcInstance),
				"Args":   []string{pcInstance.UserDataToken},
			},
		}
	}

	// 添加集群顶层 Tags（应用于 HeadNode 和所有计算节点）
	if pcInstance.Tags != "" {
		clusterConfig["Tags"] = parseTagsToList(pcInstance.Tags)
	}

	// 添加 ScalingStrategy 配置
	if pcInstance.ScalingStrategy != "" {
		scheduling := clusterConfig["Scheduling"].(map[string]interface{})
		scheduling["ScalingStrategy"] = pcInstance.ScalingStrategy
	}
	
	// 添加 NICE DCV 配置
	if types.GetBoolValue(pcInstance.EnableDcv, false) {
		dcvConfig := map[string]interface{}{
			"Enabled": true,
		}
		
		// 设置 DCV 端口
		if pcInstance.DcvPort > 1024 {
			dcvConfig["Port"] = pcInstance.DcvPort
		} else {
			dcvConfig["Port"] = 8443 // 默认端口
		}
		
		// DCV 通过 allowedPorts 参数控制访问，不需要单独的 IP 配置
		// 用户需要在 allowedPorts 中包含 DCV 端口（通常是 8443）
		
		// 将 DCV 配置添加到 HeadNode 配置中
		headNode := clusterConfig["HeadNode"].(map[string]interface{})
		headNode["Dcv"] = dcvConfig
	}

	// Add timeout settings if provided
	if pcInstance.HeadNodeBootstrapTimeout > 0 || pcInstance.ComputeNodeBootstrapTimeout > 0 {
		timeouts := make(map[string]interface{})
		
		if pcInstance.HeadNodeBootstrapTimeout > 0 {
			timeouts["HeadNodeBootstrapTimeout"] = pcInstance.HeadNodeBootstrapTimeout
		}
		
		if pcInstance.ComputeNodeBootstrapTimeout > 0 {
			timeouts["ComputeNodeBootstrapTimeout"] = pcInstance.ComputeNodeBootstrapTimeout
		}
		
		if len(timeouts) > 0 {
			clusterConfig["DevSettings"] = map[string]interface{}{
				"Timeouts": timeouts,
			}
		}
	}


	magicToken, err := dependency.GetDependencyInfo(pcInstance.DependsOn)
	//fmt.Printf("*** MagicToken = %s", magicToken)
	if err != nil {
		fmt.Printf("Error getting dependency info: %v\n", err)
	}

	// 处理Directory Service配置
	dsProperties, err := dependency.ExtractDependencyProperties(magicToken, "DS")
	if err == nil {
		directoryConfig := buildDirectoryConfig(dsProperties)
		if directoryConfig != nil {
			clusterConfig["DirectoryService"] = directoryConfig
		}
	}

	// 处理RDS数据库配置
	rdsProperties, err := dependency.ExtractDependencyProperties(magicToken, "RDS")
	if err == nil {
		databaseConfig := buildDatabaseConfig(rdsProperties, pcInstance.DatabaseName)
		if databaseConfig != nil {
			// Database配置应该在Scheduling.SlurmSettings下
			scheduling := clusterConfig["Scheduling"].(map[string]interface{})
			if slurmSettings, ok := scheduling["SlurmSettings"].(map[string]interface{}); ok {
				slurmSettings["Database"] = databaseConfig
			} else {
				scheduling["SlurmSettings"] = map[string]interface{}{
					"Database": databaseConfig,
				}
			}
		}
	}

	addEfsToClusterConfig(clusterConfig, magicToken)

	addLustreToClusterConfig(clusterConfig, magicToken)

	// Create the ParallelCluster custom resource
	//serviceTokenRef := providerResource.GetAtt(jsii.String("ServiceToken"), awscdk.ResolutionTypeHint_STRING)
	serviceTokenRef := providerResource.GetAtt(jsii.String("Outputs.ServiceToken"), awscdk.ResolutionTypeHint_STRING)

	// 生成一个有效的集群名称
	clusterName := pcInstance.ClusterName
	if clusterName == "" {
		// 确保生成的名称以字母开头，只包含字母、数字和连字符
		clusterName = fmt.Sprintf("%s", pcInstance.ID)
	}

	f.cluster = awscdk.NewCustomResource(ctx.Stack, jsii.String(pcInstance.ID), &awscdk.CustomResourceProps{
		ServiceToken: serviceTokenRef.ToString(),
		Properties: &map[string]interface{}{
			"ClusterName":          clusterName,
			"ClusterConfiguration": clusterConfig,
		},
	})

	// Add dependency on the provider stack
	f.cluster.Node().AddDependency(providerStack)

	return f.cluster
}

// ConfigureRules implements the Forge interface
func (f *ParallelClusterForge) ConfigureRules(ctx *interfaces.ForgeContext) {
	// 检查是否有自定义端口配置
	if ctx.Instance != nil {
		pcInstance, ok := (*ctx.Instance).(*ParallelClusterInstanceConfig)
		if ok && (pcInstance.AllowedPorts != "" || pcInstance.AllowedPortsIpv6 != "") {
			// 使用通用端口规则处理函数
			security.ApplyPortRules(ctx.SecurityGroups.Public, pcInstance.AllowedPorts, pcInstance.AllowedPortsIpv6, ctx.DualStack)
			
			// ParallelCluster 特有的内部通信规则
			security.AddAllTrafficIngressRule(ctx.SecurityGroups.Private, ctx.SecurityGroups.Private, "Allow all traffic within private security group")
			security.AddAllTrafficIngressRule(ctx.SecurityGroups.Private, ctx.SecurityGroups.Public, "Allow all traffic from head node to compute nodes")
			security.AddAllTrafficIngressRule(ctx.SecurityGroups.Public, ctx.SecurityGroups.Private, "Allow all traffic from compute nodes to head node")
			security.ConfigureEFASecurityRules(ctx.SecurityGroups.Private, "parallelcluster")
			return
		}
	}

}

// CreateOutputs implements the Forge interface
func (f *ParallelClusterForge) CreateOutputs(ctx *interfaces.ForgeContext) {
	pcInstance, ok := (*ctx.Instance).(*ParallelClusterInstanceConfig)
	if !ok || f.cluster == nil {
		return
	}

	// Export the head node IP
	awscdk.NewCfnOutput(ctx.Stack, jsii.String(fmt.Sprintf("%s-head-node-ip", pcInstance.ID)), &awscdk.CfnOutputProps{
		Value:       f.cluster.GetAtt(jsii.String("headNode.privateIpAddress")).ToString(),
		Description: jsii.String(fmt.Sprintf("The private IP address of the ParallelCluster Head Node for %s", pcInstance.ID)),
	})

	// Export the head node instance ID
	awscdk.NewCfnOutput(ctx.Stack, jsii.String(fmt.Sprintf("%s-head-node-id", pcInstance.ID)), &awscdk.CfnOutputProps{
		Value:       f.cluster.GetAtt(jsii.String("headNode.instanceId")).ToString(),
		Description: jsii.String(fmt.Sprintf("The Instance ID of the ParallelCluster Head Node for %s", pcInstance.ID)),
	})

	// Export the System Manager URL
	awscdk.NewCfnOutput(ctx.Stack, jsii.String(fmt.Sprintf("%s-ssm-url", pcInstance.ID)), &awscdk.CfnOutputProps{
		Value: jsii.String(fmt.Sprintf(
			"https://%s.console.aws.amazon.com/systems-manager/session-manager/%s?region=%s",
			partition.DefaultRegion,
			*f.cluster.GetAtt(jsii.String("headNode.instanceId")).ToString(),
			partition.DefaultRegion,
		)),
		Description: jsii.String(fmt.Sprintf("URL to access the Head Node via System Manager for %s", pcInstance.ID)),
	})

	// Export validation messages
	awscdk.NewCfnOutput(ctx.Stack, jsii.String(fmt.Sprintf("%s-validation-messages", pcInstance.ID)), &awscdk.CfnOutputProps{
		Value:       f.cluster.GetAtt(jsii.String("validationMessages")).ToString(),
		Description: jsii.String(fmt.Sprintf("Any warnings from cluster create or update operations for %s", pcInstance.ID)),
	})

	// 生成一个有效的集群名称
	clusterName := pcInstance.ClusterName
	if clusterName == "" {
		// 确保生成的名称以字母开头，只包含字母、数字和连字符
		clusterName = fmt.Sprintf("%s", pcInstance.ID)
	}

	// Export cluster name
	awscdk.NewCfnOutput(ctx.Stack, jsii.String(fmt.Sprintf("%s-cluster-name", pcInstance.ID)), &awscdk.CfnOutputProps{
		Value:       jsii.String(fmt.Sprintf("%s", clusterName)),
		Description: jsii.String(fmt.Sprintf("ParallelCluster name for %s", pcInstance.ID)),
	})
}

// MergeConfigs implements the Forge interface
func (f *ParallelClusterForge) MergeConfigs(defaults config.InstanceConfig, instance config.InstanceConfig) config.InstanceConfig {
	// 从默认配置中复制基本字段
	merged := defaults.(*ParallelClusterInstanceConfig)

	// 从实例配置中覆盖基本字段
	parallelClusterInstance := instance.(*ParallelClusterInstanceConfig)
	if instance != nil {
		if parallelClusterInstance.GetID() != "" {
			merged.ID = parallelClusterInstance.GetID()
		}
		if parallelClusterInstance.Type != "" {
			merged.Type = parallelClusterInstance.GetType()
		}
		if parallelClusterInstance.Subnet != "" {
			merged.Subnet = parallelClusterInstance.GetSubnet()
		}
		if parallelClusterInstance.SecurityGroup != "" {
			merged.SecurityGroup = parallelClusterInstance.GetSecurityGroup()
		}
	}

	// keyName / existingKeyName 作为一个整体：实例写了任一个就整体替换 defaults 的选择
	merged.KeyName, merged.ExistingKeyName = aws.MergeKeyChoice(merged.KeyName, merged.ExistingKeyName,
		parallelClusterInstance.KeyName, parallelClusterInstance.ExistingKeyName)

	if parallelClusterInstance.Version != "" {
		merged.Version = parallelClusterInstance.Version
	}

	if parallelClusterInstance.HeadNodeType != "" {
		merged.HeadNodeType = parallelClusterInstance.HeadNodeType
	}

	if parallelClusterInstance.AzIndex != 0 {
		merged.AzIndex = parallelClusterInstance.AzIndex
	}

	if parallelClusterInstance.ComputeNodeType != "" {
		merged.ComputeNodeType = parallelClusterInstance.ComputeNodeType
	}

	if parallelClusterInstance.OsType != "" {
		merged.OsType = parallelClusterInstance.OsType
	}

	if parallelClusterInstance.ClusterName != "" {
		merged.ClusterName = parallelClusterInstance.ClusterName
	}

	if parallelClusterInstance.UserDataToken != "" {
		merged.UserDataToken = parallelClusterInstance.UserDataToken
	}

	if parallelClusterInstance.UserDataScriptPath != "" {
		merged.UserDataScriptPath = parallelClusterInstance.UserDataScriptPath
	}

	if parallelClusterInstance.DiskSize != 0 {
		merged.DiskSize = parallelClusterInstance.DiskSize
	}

	if parallelClusterInstance.DiskIops != 0 {
		merged.DiskIops = parallelClusterInstance.DiskIops
	}

	if parallelClusterInstance.DiskThroughput != 0 {
		merged.DiskThroughput = parallelClusterInstance.DiskThroughput
	}

	if parallelClusterInstance.DiskType != "" {
		merged.DiskType = parallelClusterInstance.DiskType
	}

	// CPU节点存储配置
	if parallelClusterInstance.CpuNodeDiskSize != 0 {
		merged.CpuNodeDiskSize = parallelClusterInstance.CpuNodeDiskSize
	}

	if parallelClusterInstance.CpuNodeDiskIops != 0 {
		merged.CpuNodeDiskIops = parallelClusterInstance.CpuNodeDiskIops
	}

	if parallelClusterInstance.CpuNodeDiskThroughput != 0 {
		merged.CpuNodeDiskThroughput = parallelClusterInstance.CpuNodeDiskThroughput
	}

	if parallelClusterInstance.CpuNodeDiskType != "" {
		merged.CpuNodeDiskType = parallelClusterInstance.CpuNodeDiskType
	}

	// GPU节点存储配置
	if parallelClusterInstance.GpuNodeDiskSize != 0 {
		merged.GpuNodeDiskSize = parallelClusterInstance.GpuNodeDiskSize
	}

	if parallelClusterInstance.GpuNodeDiskIops != 0 {
		merged.GpuNodeDiskIops = parallelClusterInstance.GpuNodeDiskIops
	}

	if parallelClusterInstance.GpuNodeDiskThroughput != 0 {
		merged.GpuNodeDiskThroughput = parallelClusterInstance.GpuNodeDiskThroughput
	}

	if parallelClusterInstance.GpuNodeDiskType != "" {
		merged.GpuNodeDiskType = parallelClusterInstance.GpuNodeDiskType
	}

	if parallelClusterInstance.MinSize != 0 {
		merged.MinSize = parallelClusterInstance.MinSize
	}

	if parallelClusterInstance.MaxSize != 0 {
		merged.MaxSize = parallelClusterInstance.MaxSize
	}
	
	// 合并新添加的字段
	merged.DisableSimultaneousMultithreading = parallelClusterInstance.DisableSimultaneousMultithreading
	
	if parallelClusterInstance.AllocationStrategy != "" {
		merged.AllocationStrategy = parallelClusterInstance.AllocationStrategy
	}
	
	if parallelClusterInstance.SpotAllocationStrategy != "" {
		merged.SpotAllocationStrategy = parallelClusterInstance.SpotAllocationStrategy
	}
	
	if parallelClusterInstance.ScalingStrategy != "" {
		merged.ScalingStrategy = parallelClusterInstance.ScalingStrategy
	}

	// 合并 EFA 配置 (CPU 队列)
	if parallelClusterInstance.EnableEfa != "" {
		merged.EnableEfa = parallelClusterInstance.EnableEfa
	}

	// 合并 CPU 队列的放置组配置
	if parallelClusterInstance.PlacementGroupEnabled != "" {
		merged.PlacementGroupEnabled = parallelClusterInstance.PlacementGroupEnabled
	}

	if parallelClusterInstance.PlacementGroupId != "" {
		merged.PlacementGroupId = parallelClusterInstance.PlacementGroupId
	}

	if parallelClusterInstance.PgAzIndex != "" {
		merged.PgAzIndex = parallelClusterInstance.PgAzIndex
	}

	// computeAzIndex / gpuComputeAzIndex：MergeConfigs 是逐字段搬运的，漏搬就等于
	// 配置写了也读不到，且不会报错（lustre 的 fileSystemId 就这样失效过）。
	if parallelClusterInstance.ComputeAzIndex != "" {
		merged.ComputeAzIndex = parallelClusterInstance.ComputeAzIndex
	}
	if parallelClusterInstance.GpuComputeAzIndex != "" {
		merged.GpuComputeAzIndex = parallelClusterInstance.GpuComputeAzIndex
	}

	if parallelClusterInstance.Policies != "" {
		merged.Policies = parallelClusterInstance.Policies
	}

	if parallelClusterInstance.DependsOn != "" {
		merged.DependsOn = parallelClusterInstance.DependsOn
	}

	if parallelClusterInstance.HeadNodeBootstrapTimeout > 1200 {
		merged.HeadNodeBootstrapTimeout = parallelClusterInstance.HeadNodeBootstrapTimeout
	}

	if parallelClusterInstance.ComputeNodeBootstrapTimeout > 1200 {
		merged.ComputeNodeBootstrapTimeout = parallelClusterInstance.ComputeNodeBootstrapTimeout
	}

	if parallelClusterInstance.DisableCpuSpotQueue != "" {
		merged.DisableCpuSpotQueue = parallelClusterInstance.DisableCpuSpotQueue
	}

	if parallelClusterInstance.DisableGpuSpotQueue != "" {
		merged.DisableGpuSpotQueue = parallelClusterInstance.DisableGpuSpotQueue
	}

	if parallelClusterInstance.EnableGpuQueue != nil {
		merged.EnableGpuQueue = parallelClusterInstance.EnableGpuQueue
	}

	if parallelClusterInstance.GpuInstanceType != "" {
		merged.GpuInstanceType = parallelClusterInstance.GpuInstanceType
	}

	if parallelClusterInstance.GpuMinSize != 0 {
		merged.GpuMinSize = parallelClusterInstance.GpuMinSize
	}

	if parallelClusterInstance.GpuMaxSize != 0 {
		merged.GpuMaxSize = parallelClusterInstance.GpuMaxSize
	}

	if parallelClusterInstance.SpotMaxSize != 0 {
		merged.SpotMaxSize = parallelClusterInstance.SpotMaxSize
	}
	if parallelClusterInstance.GpuSpotMaxSize != 0 {
		merged.GpuSpotMaxSize = parallelClusterInstance.GpuSpotMaxSize
	}
	
	// 合并 GPU 队列的 EFA 配置
	if parallelClusterInstance.GpuEnableEfa != "" {
		merged.GpuEnableEfa = parallelClusterInstance.GpuEnableEfa
	}

	// 合并 GPU 队列的放置组配置
	if parallelClusterInstance.GpuPlacementGroupEnabled != "" {
		merged.GpuPlacementGroupEnabled = parallelClusterInstance.GpuPlacementGroupEnabled
	}

	if parallelClusterInstance.GpuPgAzIndex != "" {
		merged.GpuPgAzIndex = parallelClusterInstance.GpuPgAzIndex
	}

	if parallelClusterInstance.EnableDcv != nil {
		merged.EnableDcv = parallelClusterInstance.EnableDcv
	}

	if parallelClusterInstance.DcvPort > 0 {
		merged.DcvPort = parallelClusterInstance.DcvPort
	}

	if parallelClusterInstance.DcvPort != 0 {
		merged.DcvPort = parallelClusterInstance.DcvPort
	}

	// 合并自定义 AMI 配置
	if parallelClusterInstance.CustomAmi != "" {
		merged.CustomAmi = parallelClusterInstance.CustomAmi
	}

	if parallelClusterInstance.ComputeCustomAmi != "" {
		merged.ComputeCustomAmi = parallelClusterInstance.ComputeCustomAmi
	}

	if parallelClusterInstance.Tags != "" {
		merged.Tags = parallelClusterInstance.Tags
	}

	if parallelClusterInstance.CpuNodeTags != "" {
		merged.CpuNodeTags = parallelClusterInstance.CpuNodeTags
	}

	if parallelClusterInstance.GpuNodeTags != "" {
		merged.GpuNodeTags = parallelClusterInstance.GpuNodeTags
	}

	return merged
}

// 解析 magic_token
// buildDirectoryConfig 根据DS属性构建DirectoryService配置
func buildDirectoryConfig(dsProperties map[string]interface{}) map[string]interface{} {
	domainName, _ := dsProperties["name"].(string)
	secretARN, _ := dsProperties["secretARN"].(string)
	shortName, _ := dsProperties["shortName"].(string)

	if domainName == "" || secretARN == "" || shortName == "" {
		return nil
	}

	// 处理DNS IP地址
	ldapUrls := []string{}
	if dnsIPs, ok := dsProperties["attrDnsIpAddresses"].([]interface{}); ok {
		for _, ip := range dnsIPs {
			if ipStr, ok := ip.(string); ok {
				ldapUrls = append(ldapUrls, fmt.Sprintf("ldap://%s", ipStr))
			}
		}
	}

	// 构造域名组件
	domainComponents := []string{}
	for _, part := range strings.Split(domainName, ".") {
		domainComponents = append(domainComponents, fmt.Sprintf("DC=%s", part))
	}
	dcPath := strings.Join(domainComponents, ",")

	// 构造DomainReadOnlyUser
	domainReadOnlyUser := fmt.Sprintf("CN=ReadOnlyUser,OU=Users,OU=%s,%s", shortName, dcPath)

	return map[string]interface{}{
		"GenerateSshKeysForUsers": true,
		"DomainName":             dcPath,
		"DomainAddr":             strings.Join(ldapUrls, ","),
		"PasswordSecretArn":      secretARN,
		"DomainReadOnlyUser":     domainReadOnlyUser,
		"AdditionalSssdConfigs": map[string]interface{}{
			"ldap_auth_disable_tls_never_use_in_production": "True",
			"ldap_id_mapping": "False",
		},
	}
}

// buildDatabaseConfig 根据RDS属性构建Database配置
func buildDatabaseConfig(rdsProperties map[string]interface{}, databaseName string) map[string]interface{} {
	uri, _ := rdsProperties["endpoint"].(string)
	username, _ := rdsProperties["username"].(string)
	secretArn, _ := rdsProperties["secretArn"].(string)

	if uri == "" || username == "" || secretArn == "" {
		return nil
	}

	databaseConfig := map[string]interface{}{
		"Uri":               uri,
		"UserName":          username,
		"PasswordSecretArn": secretArn,
	}

	// 只有明确指定了databaseName才添加，否则使用默认
	if databaseName != "" {
		databaseConfig["DatabaseName"] = databaseName
	}

	return databaseConfig
}

func addEfsToClusterConfig(clusterConfig map[string]interface{}, magicTokenStr string) error {
	efsProperties, err := dependency.ExtractDependencyProperties(magicTokenStr, "EFS")
	if err != nil {
		return err
	}

	efsConfig := buildEfsConfig(efsProperties)
	if efsConfig == nil {
		return fmt.Errorf("failed to build EFS config")
	}

	// 添加SharedStorage配置
	sharedStorage, ok := clusterConfig["SharedStorage"].([]map[string]interface{})
	if !ok {
		sharedStorage = []map[string]interface{}{}
	}

	sharedStorage = append(sharedStorage, efsConfig)
	clusterConfig["SharedStorage"] = sharedStorage

	return nil
}

func addLustreToClusterConfig(clusterConfig map[string]interface{}, magicTokenStr string) error {
	lustreProperties, err := dependency.ExtractDependencyProperties(magicTokenStr, "LUSTRE")
	if err != nil {
		return err
	}

	lustreConfig := buildLustreConfig(lustreProperties)
	if lustreConfig == nil {
		return fmt.Errorf("failed to build Lustre config")
	}

	// 添加SharedStorage配置
	sharedStorage, ok := clusterConfig["SharedStorage"].([]map[string]interface{})
	if !ok {
		sharedStorage = []map[string]interface{}{}
	}

	sharedStorage = append(sharedStorage, lustreConfig)
	clusterConfig["SharedStorage"] = sharedStorage

	return nil
}

// buildEfsConfig 根据EFS属性构建EFS配置
func buildEfsConfig(efsProperties map[string]interface{}) map[string]interface{} {
	fileSystemId, _ := efsProperties["fileSystemId"].(string)
	mountPoint, _ := efsProperties["mountPoint"].(string)

	if fileSystemId == "" || mountPoint == "" {
		return nil
	}

	return map[string]interface{}{
		"MountDir":    mountPoint,
		"Name":        "efs",
		"StorageType": "Efs",
		"EfsSettings": map[string]interface{}{
			"FileSystemId": fileSystemId,
		},
	}
}

// buildLustreConfig 根据Lustre属性构建Lustre配置
func buildLustreConfig(lustreProperties map[string]interface{}) map[string]interface{} {
	fileSystemId, _ := lustreProperties["fileSystemId"].(string)
	mountPoint, _ := lustreProperties["mountPoint"].(string)

	if fileSystemId == "" || mountPoint == "" {
		return nil
	}

	return map[string]interface{}{
		"MountDir":    mountPoint,
		"Name":        "InfraForgeFsx",
		"StorageType": "FsxLustre",
		"FsxLustreSettings": map[string]interface{}{
			"FileSystemId": fileSystemId,
		},
	}
}

// 解析magicToken JSON字符串
func getOnNodeConfiguredScriptPath(pcInstance *ParallelClusterInstanceConfig) string {
	// If no token is provided, return empty string
	if pcInstance.UserDataToken == "" {
		return ""
	}

	// If a custom script path directory is provided, use it to construct the full path
	if pcInstance.UserDataScriptPath != "" {
		return fmt.Sprintf("%s/user_data_%s.sh", pcInstance.UserDataScriptPath, pcInstance.UserDataToken)
	}

	// Otherwise use the default path with the token
	return fmt.Sprintf("https://aws-hpc-builder.s3.amazonaws.com/project/user_data/user_data_%s.sh", pcInstance.UserDataToken)
}

// buildAdditionalIamPolicies 构建 IAM 策略列表
func buildAdditionalIamPolicies(policies string, enableDcv bool, partition string) []map[string]interface{} {
	policyList := []map[string]interface{}{}
	addedPolicies := make(map[string]bool)

	// 如果启用 DCV，自动添加 SSM 策略（DCV 需要 SSM 支持）
	if enableDcv {
		ssmPolicy := fmt.Sprintf("arn:%s:iam::aws:policy/AmazonSSMManagedInstanceCore", partition)
		policyList = append(policyList, map[string]interface{}{
			"Policy": ssmPolicy,
		})
		addedPolicies[ssmPolicy] = true
		addedPolicies["AmazonSSMManagedInstanceCore"] = true
	}

	// 添加用户指定的策略
	if policies != "" {
		policyNames := strings.Split(policies, ",")
		for _, policyName := range policyNames {
			policyName = strings.TrimSpace(policyName)
			if policyName == "" {
				continue
			}
			
			// Build full ARN for the policy
			var policyArn string
			if strings.HasPrefix(policyName, "arn:") {
				policyArn = policyName
			} else if strings.Contains(policyName, "/") {
				// service-role/PolicyName format
				policyArn = fmt.Sprintf("arn:%s:iam::aws:policy/%s", partition, policyName)
			} else {
				// Simple policy name
				policyArn = fmt.Sprintf("arn:%s:iam::aws:policy/%s", partition, policyName)
			}
			
			// 避免重复添加
			if !addedPolicies[policyArn] && !addedPolicies[policyName] {
				policyList = append(policyList, map[string]interface{}{
					"Policy": policyArn,
				})
				addedPolicies[policyArn] = true
				addedPolicies[policyName] = true
			}
		}
	}

	return policyList
}

// buildVolumeConfig 构建存储卷配置
func buildVolumeConfig(size, iops, throughput int, volumeType string) map[string]interface{} {
	config := map[string]interface{}{
		"Size": size,
	}
	
	// 只有明确指定了 VolumeType 才设置，否则使用 ParallelCluster 默认值
	if volumeType != "" {
		config["VolumeType"] = volumeType
	}
	
	// 只有明确指定了 IOPS 才设置（大于 0）
	if iops > 0 {
		config["Iops"] = iops
	}
	
	// 只有明确指定了 Throughput 才设置（大于 0）
	if throughput > 0 {
		config["Throughput"] = throughput
	}
	
	return config
}


// parseTagsToList 将扁平字符串 "Key1=Value1,Key2=Value2" 转换为 PCluster Tags 列表格式
func parseTagsToList(tagsStr string) []map[string]interface{} {
	tags := []map[string]interface{}{}
	for _, kv := range strings.Split(tagsStr, ",") {
		parts := strings.SplitN(strings.TrimSpace(kv), "=", 2)
		if len(parts) == 2 && parts[0] != "" {
			tags = append(tags, map[string]interface{}{
				"Key":   parts[0],
				"Value": parts[1],
			})
		}
	}
	return tags
}


// 辅助函数
func getValueOrDefault(value, defaultValue int) int {
	if value > 0 {
		return value
	}
	return defaultValue
}

func getStringOrDefault(value, defaultValue string) string {
	if value != "" {
		return value
	}
	return defaultValue
}

// buildImageConfig 构建镜像配置
func buildImageConfig(pcInstance *ParallelClusterInstanceConfig) map[string]interface{} {
	imageConfig := map[string]interface{}{
		"Os": pcInstance.OsType,
	}
	
	// 如果指定了自定义 AMI，使用自定义 AMI
	if pcInstance.CustomAmi != "" {
		imageConfig["CustomAmi"] = pcInstance.CustomAmi
	}
	
	return imageConfig
}

// getComputeCustomAmi 获取计算节点自定义 AMI，如果没有指定则继承头节点的
func getComputeCustomAmi(pcInstance *ParallelClusterInstanceConfig) string {
	if pcInstance.ComputeCustomAmi != "" {
		return pcInstance.ComputeCustomAmi
	}
	// 如果没有指定计算节点自定义 AMI，继承头节点的
	return pcInstance.CustomAmi
}

// resolveQueueAzs 决定第 group 组计算队列放在哪些可用区。
//
// 写法与 computeNodeType 一致：分号分组，组内逗号列出 AZ（从 1 开始）。例如
// "1;1,2" 表示第 1 组在 AZ1、第 2 组在 AZ1 与 AZ2；"1;0" 表示第 2 组跨所有 AZ；
// 组数比值多时沿用最后一组。组内的先后顺序会保留 —— pcluster 的 prioritized 类
// 分配策略按 SubnetIds 的顺序给子网排优先级。
//
// 返回 (azs, allSubnets, err)：allSubnets 为 true 表示跨所有 AZ（用全部计算子网），
// 否则用 azs 里各 AZ 的子网。azs 只有一个元素且为 0 时，沿用 SelectSubnetIdByAzIndex
// 的默认选择（与改动前放置组路径在 azIndex 为 0 时的行为一致）。
//
// 每组的决定次序，前者优先：
//  1. computeAzIndex 的这一组 —— 计算队列专用。
//  2. pgAzIndex 的这一组      —— 兼容字段，逗号逐组取值，只在本组开了放置组时读取。
//  3. 未开放置组 —— 跨所有 AZ。不写与写 0 等价，都是加入 computeAzIndex 之前的行为，
//     所以老配置升级后队列子网不变。开了放置组时回落到 azIndex（同样是旧行为）。
//
// 下列情形直接报错，而不是悄悄选一个（list.GetInt 解析失败会静默回落到默认值，
// 用在这里就会把队列放到没人要的 AZ）：
//   - 某个值不是非负整数，或 0 与其他 AZ 写在同一组；
//   - 开了放置组却列了多个 AZ，或写 0 要跨 AZ（放置组不能跨 AZ）——
//     但为兼容改动前的语义，放置组下单独的 0 按「跟随 azIndex」处理；
//   - 开了 EFA 却列了多个 AZ（pcluster：EFA 不支持跨可用区）。0 与不写等价，都是旧
//     行为，不报错 —— 否则照默认配置写 "0" 的 EFA 组会突然合成失败；
//   - 开了放置组，computeAzIndex 与 pgAzIndex 都给了非零值且不相等。
func resolveQueueAzs(field string, group int, computeAz, pgAz string, pgEnabled, efaEnabled bool, azIndex int) ([]int, bool, error) {
	raw := list.SplitGet(computeAz, ";", group)
	computeSet := raw != ""

	var azs []int
	explicitAll := false
	if computeSet {
		seen := map[int]bool{}
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return nil, false, fmt.Errorf("%s: group %d has value %q, want non-negative AZ numbers "+
					"separated by commas (0 = all AZs), groups separated by semicolons", field, group+1, raw)
			}
			if n == 0 {
				explicitAll = true
				continue
			}
			if !seen[n] {
				seen[n] = true
				azs = append(azs, n)
			}
		}
		if explicitAll && len(azs) > 0 {
			return nil, false, fmt.Errorf("%s: group %d has value %q; 0 means all AZs and cannot be combined "+
				"with specific AZs", field, group+1, raw)
		}
	}

	if pgEnabled {
		if len(azs) > 1 {
			return nil, false, fmt.Errorf("%s: group %d lists AZs %v but has a placement group enabled; "+
				"a placement group cannot span availability zones", field, group+1, azs)
		}
		pg := list.GetInt(pgAz, group, 0)
		if len(azs) == 1 && pg > 0 && azs[0] != pg {
			return nil, false, fmt.Errorf("%s: group %d asks for AZ %d but the placement group AZ (pgAzIndex) is %d; "+
				"set only one of them, or make them equal", field, group+1, azs[0], pg)
		}
		switch {
		case len(azs) == 1:
			return azs, false, nil
		case pg > 0:
			return []int{pg}, false, nil
		default:
			return []int{azIndex}, false, nil
		}
	}

	if efaEnabled && len(azs) > 1 {
		return nil, false, fmt.Errorf("%s: group %d spans multiple availability zones but has EFA enabled; "+
			"EFA is not supported across availability zones", field, group+1)
	}

	if computeSet && !explicitAll {
		return azs, false, nil
	}
	return nil, true, nil
}

// queueSubnetIds 把 resolveQueueAzs 的结果换成子网列表；配置有误时终止合成。
func queueSubnetIds(field string, group int, computeAz, pgAz string, pgEnabled, efaEnabled bool,
	pcInstance *ParallelClusterInstanceConfig, computeNodeSubnetIds []string, ctx *interfaces.ForgeContext) []string {
	azs, allSubnets, err := resolveQueueAzs(field, group, computeAz, pgAz, pgEnabled, efaEnabled, pcInstance.AzIndex)
	if err != nil {
		log.Fatalf("ParallelCluster forge %q: %v", pcInstance.GetID(), err)
	}
	if allSubnets {
		return computeNodeSubnetIds
	}

	// computeAzIndex 列了多个 AZ 时逐个校验：SelectSubnetIdByAzIndex 遇到 VPC 里不存在
	// 的 AZ 只打一行警告、回落到第一个子网，多个 AZ 就可能悄悄塌成同一个子网，而 pcluster
	// 要求同一队列的子网各在不同 AZ。单个 AZ 保持原有行为不变。
	subnetIds := make([]string, 0, len(azs))
	seen := map[string]int{}
	for _, az := range azs {
		id := aws.SelectSubnetIdByAzIndex(az, ctx.VPC, awsec2.SubnetType_PRIVATE_WITH_EGRESS)
		if prev, dup := seen[id]; dup && len(azs) > 1 {
			// 子网 ID 在合成期是 CDK token（形如 ${Token[...]}），打出来没有信息量，所以不打。
			log.Fatalf("ParallelCluster forge %q: %s: group %d lists AZ %d and AZ %d, which resolve to the same "+
				"subnet; at least one of them has no private subnet in this VPC (AZ numbers start at 1)",
				pcInstance.GetID(), field, group+1, prev, az)
		}
		seen[id] = az
		subnetIds = append(subnetIds, id)
	}
	return subnetIds
}

// validatePerGroupBools 检查按组布尔字段（逗号逐组取值）的每个元素。list.GetBool 只认
// "true"（不区分大小写），其余一律当 false —— "ture"、"yes"、"1" 都会悄悄变成 false，
// 例如 disableCpuSpotQueue 拼错后 spot 队列照样生成，enableEfa 拼错后 EFA 静默关闭。
func validatePerGroupBools(pcInstance *ParallelClusterInstanceConfig) error {
	fields := []struct {
		name  string
		value string
	}{
		{"enableEfa", pcInstance.EnableEfa},
		{"placementGroupEnabled", pcInstance.PlacementGroupEnabled},
		{"disableCpuSpotQueue", pcInstance.DisableCpuSpotQueue},
		{"gpuEnableEfa", pcInstance.GpuEnableEfa},
		{"gpuPlacementGroupEnabled", pcInstance.GpuPlacementGroupEnabled},
		{"disableGpuSpotQueue", pcInstance.DisableGpuSpotQueue},
	}
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		for i, part := range strings.Split(f.value, ",") {
			part = strings.TrimSpace(part)
			if !strings.EqualFold(part, "true") && !strings.EqualFold(part, "false") {
				return fmt.Errorf("%s: group %d has value %q, want true or false (one value per group, "+
					"separated by commas)", f.name, i+1, part)
			}
		}
	}
	return nil
}

// getSlurmQueues 函数用于根据配置生成Slurm队列配置
func getSlurmQueues(pcInstance *ParallelClusterInstanceConfig, computeNodeSubnetIds []string, computeNodeSg awsec2.SecurityGroup, ctx *interfaces.ForgeContext) []map[string]interface{} {
	if err := validatePerGroupBools(pcInstance); err != nil {
		log.Fatalf("ParallelCluster forge %q: %v", pcInstance.GetID(), err)
	}

	// 处理逗号分隔的实例类型列表
	getInstancesConfig := func(instanceTypeStr string) []map[string]interface{} {
		instanceTypes := strings.Split(instanceTypeStr, ",")
		instances := make([]map[string]interface{}, len(instanceTypes))
		
		for i, instanceType := range instanceTypes {
			instances[i] = map[string]interface{}{
				"InstanceType": strings.TrimSpace(instanceType),
			}
		}
		
		return instances
	}

	// 创建计算资源配置（支持多实例类型）
	createComputeResources := func(instanceType string, minSize, maxSize int, disableSMT *bool, queueType string) []map[string]interface{} {
		instanceTypes := strings.Split(instanceType, ",")
		computeResources := []map[string]interface{}{}

		// 1. 如果有多个实例类型，创建混合资源
		if len(instanceTypes) > 1 {
			mixedComputeResource := map[string]interface{}{
				"Name":                              "auto",
				"Instances":                         getInstancesConfig(instanceType),
				"MinCount":                          minSize,
				"MaxCount":                          maxSize,
				"DisableSimultaneousMultithreading": disableSMT,
			}
			computeResources = append(computeResources, mixedComputeResource)
		}

		// 2. 为每个实例类型创建单独资源
		for _, instType := range instanceTypes {
			instType = strings.TrimSpace(instType)
			if instType == "" {
				continue
			}

			instanceFamily := strings.Split(instType, ".")[0]

			singleComputeResource := map[string]interface{}{
				"Name":                              instanceFamily,
				"Instances":                         getInstancesConfig(instType),
				"MinCount":                          0,
				"MaxCount":                          maxSize,
				"DisableSimultaneousMultithreading": disableSMT,
			}
			computeResources = append(computeResources, singleComputeResource)
		}

		// 3. 如果只有一个实例类型，也创建主资源
		if len(instanceTypes) == 1 {
			instType := strings.TrimSpace(instanceTypes[0])

			mainComputeResource := map[string]interface{}{
				"Name":                              "auto",
				"Instances":                         getInstancesConfig(instType),
				"MinCount":                          minSize,
				"MaxCount":                          maxSize,
				"DisableSimultaneousMultithreading": disableSMT,
			}
			computeResources = append(computeResources, mainComputeResource)
		}

		return computeResources
	}

	// 创建 ComputeSettings 配置
	createComputeSettings := func(queueType string) map[string]interface{} {
		// 根据队列类型确定存储配置
		var diskSize, diskIops, diskThroughput int
		var diskType string
		
		switch queueType {
		case "cpu", "cpu-spot":
			diskSize = getValueOrDefault(pcInstance.CpuNodeDiskSize, pcInstance.DiskSize)
			diskIops = getValueOrDefault(pcInstance.CpuNodeDiskIops, pcInstance.DiskIops)
			diskThroughput = getValueOrDefault(pcInstance.CpuNodeDiskThroughput, pcInstance.DiskThroughput)
			diskType = getStringOrDefault(pcInstance.CpuNodeDiskType, pcInstance.DiskType)
		case "gpu", "gpu-spot":
			diskSize = getValueOrDefault(pcInstance.GpuNodeDiskSize, pcInstance.DiskSize)
			diskIops = getValueOrDefault(pcInstance.GpuNodeDiskIops, pcInstance.DiskIops)
			diskThroughput = getValueOrDefault(pcInstance.GpuNodeDiskThroughput, pcInstance.DiskThroughput)
			diskType = getStringOrDefault(pcInstance.GpuNodeDiskType, pcInstance.DiskType)
		default:
			diskSize = pcInstance.DiskSize
			diskIops = pcInstance.DiskIops
			diskThroughput = pcInstance.DiskThroughput
			diskType = pcInstance.DiskType
		}

		// 只有当配置了存储参数时才返回 ComputeSettings
		if diskSize > 0 || diskIops > 0 || diskThroughput > 0 || diskType != "" {
			return map[string]interface{}{
				"LocalStorage": map[string]interface{}{
					"RootVolume": buildVolumeConfig(diskSize, diskIops, diskThroughput, diskType),
				},
			}
		}
		
		return nil
	}


	// 按 ; 分组，每组生成一对 cpu / cpu-spot 队列
	queues := []map[string]interface{}{}
	cpuGroups := strings.Split(pcInstance.ComputeNodeType, ";")

	for idx, instanceTypeGroup := range cpuGroups {
		instanceTypeGroup = strings.TrimSpace(instanceTypeGroup)

		// 队列命名：第 0 组保持 cpu / cpu-spot，后续为 cpu-1 / cpu-1-spot
		queueName := "cpu"
		spotQueueName := "cpu-spot"
		if idx > 0 {
			queueName = fmt.Sprintf("cpu-%d", idx)
			spotQueueName = fmt.Sprintf("cpu-%d-spot", idx)
		}

		// 按位置取对应组的配置
		groupTags := list.GetGroup(pcInstance.CpuNodeTags, idx)
		efaEnabled := list.GetBool(pcInstance.EnableEfa, idx, false)
		pgEnabled := list.GetBool(pcInstance.PlacementGroupEnabled, idx, false)

		// 构建当前分组的网络配置
		cpuSubnetIds := queueSubnetIds("computeAzIndex", idx, pcInstance.ComputeAzIndex, pcInstance.PgAzIndex,
			pgEnabled, efaEnabled, pcInstance, computeNodeSubnetIds, ctx)

		cpuNetworkingConfig := map[string]interface{}{
			"SubnetIds":      cpuSubnetIds,
			"SecurityGroups": []string{*computeNodeSg.SecurityGroupId()},
		}
		if pgEnabled {
			placementGroup := map[string]interface{}{"Enabled": true}
			if pcInstance.PlacementGroupId != "" {
				placementGroup["Id"] = pcInstance.PlacementGroupId
			}
			cpuNetworkingConfig["PlacementGroup"] = placementGroup
		}

		// 按需队列
		cpuComputeResources := createComputeResources(
			instanceTypeGroup,
			pcInstance.MinSize,
			pcInstance.MaxSize,
			pcInstance.DisableSimultaneousMultithreading,
			"cpu",
		)
		if efaEnabled {
			for i := range cpuComputeResources {
				cpuComputeResources[i]["Efa"] = map[string]interface{}{"Enabled": true}
			}
		}
		cpuQueue := map[string]interface{}{
			"Name":             queueName,
			"ComputeResources": cpuComputeResources,
			"Networking":       cpuNetworkingConfig,
		}
		if computeSettings := createComputeSettings("cpu"); computeSettings != nil {
			cpuQueue["ComputeSettings"] = computeSettings
		}
		if pcInstance.UserDataToken != "" {
			cpuQueue["CustomActions"] = map[string]interface{}{
				"OnNodeConfigured": map[string]interface{}{
					"Script": getOnNodeConfiguredScriptPath(pcInstance),
					"Args":   []string{pcInstance.UserDataToken},
				},
			}
		}
		if pcInstance.AllocationStrategy != "" {
			cpuQueue["AllocationStrategy"] = pcInstance.AllocationStrategy
		}
		if computeAmi := getComputeCustomAmi(pcInstance); computeAmi != "" {
			cpuQueue["Image"] = map[string]interface{}{"CustomAmi": computeAmi}
		}
		if groupTags != "" {
			cpuQueue["Tags"] = parseTagsToList(groupTags)
		}
		queues = append(queues, cpuQueue)

		// Spot 队列（可通过 disableCpuSpotQueue 禁用，适用于不支持 spot 的实例如 hpc8a）
		if !list.GetBool(pcInstance.DisableCpuSpotQueue, idx, false) {
			cpuSpotMaxSize := pcInstance.MaxSize
			if pcInstance.SpotMaxSize > 0 {
				cpuSpotMaxSize = pcInstance.SpotMaxSize
			}
			cpuSpotComputeResources := createComputeResources(
				instanceTypeGroup,
				0,
				cpuSpotMaxSize,
				pcInstance.DisableSimultaneousMultithreading,
				"cpu-spot",
			)
			if efaEnabled {
				for i := range cpuSpotComputeResources {
					cpuSpotComputeResources[i]["Efa"] = map[string]interface{}{"Enabled": true}
				}
			}
			cpuSpotQueue := map[string]interface{}{
				"Name":             spotQueueName,
				"ComputeResources": cpuSpotComputeResources,
				"Networking":       cpuNetworkingConfig,
				"CapacityType":     "SPOT",
			}
			if computeSettings := createComputeSettings("cpu-spot"); computeSettings != nil {
				cpuSpotQueue["ComputeSettings"] = computeSettings
			}
			if pcInstance.UserDataToken != "" {
				cpuSpotQueue["CustomActions"] = map[string]interface{}{
					"OnNodeConfigured": map[string]interface{}{
						"Script": getOnNodeConfiguredScriptPath(pcInstance),
						"Args":   []string{pcInstance.UserDataToken},
					},
				}
			}
			if pcInstance.SpotAllocationStrategy != "" {
				cpuSpotQueue["AllocationStrategy"] = pcInstance.SpotAllocationStrategy
			} else if pcInstance.AllocationStrategy != "" {
				cpuSpotQueue["AllocationStrategy"] = pcInstance.AllocationStrategy
			}
			if computeAmi := getComputeCustomAmi(pcInstance); computeAmi != "" {
				cpuSpotQueue["Image"] = map[string]interface{}{"CustomAmi": computeAmi}
			}
			if groupTags != "" {
				cpuSpotQueue["Tags"] = parseTagsToList(groupTags)
			}
			queues = append(queues, cpuSpotQueue)
		}
	}

	// 如果启用了 GPU 队列，按 ; 分组生成多对 gpu / gpu-spot 队列
	if types.GetBoolValue(pcInstance.EnableGpuQueue, false) {
		gpuInstanceTypeStr := pcInstance.GpuInstanceType
		if gpuInstanceTypeStr == "" {
			gpuInstanceTypeStr = "g4dn.xlarge"
		}

		gpuMinSize := pcInstance.GpuMinSize
		gpuMaxSize := pcInstance.GpuMaxSize
		if gpuMaxSize == 0 {
			gpuMaxSize = 4
		}


		// 按 ; 分组
		gpuGroups := strings.Split(gpuInstanceTypeStr, ";")

		for idx, instanceTypeGroup := range gpuGroups {
			instanceTypeGroup = strings.TrimSpace(instanceTypeGroup)

			queueName := "gpu"
			spotQueueName := "gpu-spot"
			if idx > 0 {
				queueName = fmt.Sprintf("gpu-%d", idx)
				spotQueueName = fmt.Sprintf("gpu-%d-spot", idx)
			}

			groupTags := list.GetGroup(pcInstance.GpuNodeTags, idx)
			gpuEfaEnabled := list.GetBool(pcInstance.GpuEnableEfa, idx, false)
			gpuPgEnabled := list.GetBool(pcInstance.GpuPlacementGroupEnabled, idx, false)

			// 构建当前分组的 GPU 网络配置
			gpuSubnetIds := queueSubnetIds("gpuComputeAzIndex", idx, pcInstance.GpuComputeAzIndex, pcInstance.GpuPgAzIndex,
				gpuPgEnabled, gpuEfaEnabled, pcInstance, computeNodeSubnetIds, ctx)

			gpuNetworkingConfig := map[string]interface{}{
				"SubnetIds":      gpuSubnetIds,
				"SecurityGroups": []string{*computeNodeSg.SecurityGroupId()},
			}
			if gpuPgEnabled {
				gpuNetworkingConfig["PlacementGroup"] = map[string]interface{}{"Enabled": true}
			}

			// 按需队列
			gpuComputeResources := createComputeResources(
				instanceTypeGroup,
				gpuMinSize,
				gpuMaxSize,
				pcInstance.DisableSimultaneousMultithreading,
				"gpu",
			)
			if gpuEfaEnabled {
				for i := range gpuComputeResources {
					gpuComputeResources[i]["Efa"] = map[string]interface{}{"Enabled": true}
				}
			}
			gpuQueue := map[string]interface{}{
				"Name":             queueName,
				"ComputeResources": gpuComputeResources,
				"Networking":       gpuNetworkingConfig,
			}
			if computeSettings := createComputeSettings("gpu"); computeSettings != nil {
				gpuQueue["ComputeSettings"] = computeSettings
			}
			if pcInstance.UserDataToken != "" {
				gpuQueue["CustomActions"] = map[string]interface{}{
					"OnNodeConfigured": map[string]interface{}{
						"Script": getOnNodeConfiguredScriptPath(pcInstance),
						"Args":   []string{pcInstance.UserDataToken},
					},
				}
			}
			if pcInstance.AllocationStrategy != "" {
				gpuQueue["AllocationStrategy"] = pcInstance.AllocationStrategy
			}
			if computeAmi := getComputeCustomAmi(pcInstance); computeAmi != "" {
				gpuQueue["Image"] = map[string]interface{}{"CustomAmi": computeAmi}
			}
			if groupTags != "" {
				gpuQueue["Tags"] = parseTagsToList(groupTags)
			}
			queues = append(queues, gpuQueue)

			// Spot 队列（可通过 disableGpuSpotQueue 禁用，适用于不支持 spot 的实例）
			if !list.GetBool(pcInstance.DisableGpuSpotQueue, idx, false) {
				gpuSpotMaxSize := gpuMaxSize
				if pcInstance.GpuSpotMaxSize > 0 {
					gpuSpotMaxSize = pcInstance.GpuSpotMaxSize
				}
				gpuSpotComputeResources := createComputeResources(
					instanceTypeGroup,
					0,
					gpuSpotMaxSize,
					pcInstance.DisableSimultaneousMultithreading,
					"gpu-spot",
				)
				if gpuEfaEnabled {
					for i := range gpuSpotComputeResources {
						gpuSpotComputeResources[i]["Efa"] = map[string]interface{}{"Enabled": true}
					}
				}
				gpuSpotQueue := map[string]interface{}{
					"Name":             spotQueueName,
					"ComputeResources": gpuSpotComputeResources,
					"Networking":       gpuNetworkingConfig,
					"CapacityType":     "SPOT",
				}
				if computeSettings := createComputeSettings("gpu-spot"); computeSettings != nil {
					gpuSpotQueue["ComputeSettings"] = computeSettings
				}
				if pcInstance.UserDataToken != "" {
					gpuSpotQueue["CustomActions"] = map[string]interface{}{
						"OnNodeConfigured": map[string]interface{}{
							"Script": getOnNodeConfiguredScriptPath(pcInstance),
							"Args":   []string{pcInstance.UserDataToken},
						},
					}
				}
				if pcInstance.SpotAllocationStrategy != "" {
					gpuSpotQueue["AllocationStrategy"] = pcInstance.SpotAllocationStrategy
				} else if pcInstance.AllocationStrategy != "" {
					gpuSpotQueue["AllocationStrategy"] = pcInstance.AllocationStrategy
				}
				if computeAmi := getComputeCustomAmi(pcInstance); computeAmi != "" {
					gpuSpotQueue["Image"] = map[string]interface{}{"CustomAmi": computeAmi}
				}
				if groupTags != "" {
					gpuSpotQueue["Tags"] = parseTagsToList(groupTags)
				}
				queues = append(queues, gpuSpotQueue)
			}
		}
	}

	return queues
}
