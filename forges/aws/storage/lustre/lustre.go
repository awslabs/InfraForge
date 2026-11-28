// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package lustre 

import (
	"fmt"
	"log"
	"strings"

	"github.com/awslabs/InfraForge/core/config"
	"github.com/awslabs/InfraForge/core/interfaces"
	"github.com/awslabs/InfraForge/core/security"
	"github.com/awslabs/InfraForge/core/utils/aws"
	"github.com/awslabs/InfraForge/forges/aws/storage/utils"
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsfsx"
	"github.com/aws/jsii-runtime-go"
)

type LustreInstanceConfig struct {
	config.BaseInstanceConfig
	AzIndex                  int      `json:"azIndex,omitempty"`
	DataCompressionType      string   `json:"dataCompressionType,omitempty"`
	DeploymentType           string   `json:"deploymentType,omitempty"`
	StorageType              string   `json:"storageType,omitempty"`
	FileSystemVersion        string   `json:"fileSystemVersion,omitempty"`
	PerUnitStorageThroughput float64  `json:"perUnitStorageThroughput,omitempty"`
	RemovalPolicy            string   `json:"removalPolicy,omitempty"`
	StorageCapacityGiB       int      `json:"storageCapacityGiB,omitempty"`
	// FileSystemId 非空表示复用一个已存在的文件系统，而不是新建。此时上面所有
	// 创建参数（部署类型、存储类型、容量、吞吐、removalPolicy 等）都不适用，会被忽略。
	FileSystemId string `json:"fileSystemId,omitempty"`
	// DnsName / MountName 默认由 fsx:DescribeFileSystems 自动查出，无需填写。
	// 留作显式覆盖，用于查不到的情形（例如跨账号共享的文件系统）。
	DnsName   string `json:"dnsName,omitempty"`
	MountName string `json:"mountName,omitempty"`
}

type LustreForge struct {
        lustre     awsfsx.LustreFileSystem
        // existing 存放复用的已有文件系统。CDK 的
        // LustreFileSystem_FromLustreFileSystemAttributes 返回的是 IFileSystem
        // 接口而不是 LustreFileSystem，所以不能塞进上面那个字段；分开存也让
        // GetLustreFileSystem() 的签名保持不变（新建路径的行为一字不改）。
        existing   awsfsx.IFileSystem
        properties map[string]interface{}
}

func (l *LustreForge) Create(ctx *interfaces.ForgeContext) interface{} {
	lustreInstance, ok := (*ctx.Instance).(*LustreInstanceConfig)
	if !ok {
		// 处理类型断言失败的情况
		return nil
	}
	fileSystemName := "FsxLustreFileSystem-"+lustreInstance.GetID()

	// 复用已有文件系统：与新建互斥，提前返回，不触碰下面任何创建参数。
	if lustreInstance.FileSystemId != "" {
		return l.createFromExisting(ctx, lustreInstance, fileSystemName)
	}

	// 新建参数写错就终止合成。下面的 parse* 对不认识的值都静默回落到默认值，
	// 其中 removalPolicy 的默认是 DESTROY —— 把 "retain" 拼成 "retian" 会让删栈时
	// 连带删掉文件系统和数据，且合成、部署都不会有任何提示。
	if err := validateCreationEnums(lustreInstance); err != nil {
		log.Fatalf("Lustre forge %q: %v", lustreInstance.GetID(), err)
	}

	var perUnitStorageThroughput *float64

	deploymentType := parseDeploymentType(lustreInstance.DeploymentType)
	storageType := parseStorageType(lustreInstance.StorageType)
	if deploymentType ==  awsfsx.LustreDeploymentType_PERSISTENT_1 || deploymentType == awsfsx.LustreDeploymentType_PERSISTENT_2 {
		throughput := lustreInstance.PerUnitStorageThroughput
		if throughput == 0 {
			throughput = defaultPerUnitStorageThroughput(deploymentType, storageType)
		}
		perUnitStorageThroughput = &throughput
	} else {
		perUnitStorageThroughput = nil
	}

	storageCapacityGiB := lustreInstance.StorageCapacityGiB
	if storageCapacityGiB == 0 {
		storageCapacityGiB = defaultStorageCapacityGiB
	}

        lustreConfiguration := &awsfsx.LustreConfiguration{
                DeploymentType: deploymentType,
		DataCompressionType: parseDataCompressionType(lustreInstance.DataCompressionType),
		PerUnitStorageThroughput: perUnitStorageThroughput,
        }

	// 使用统一的子网选择函数
	selectedSubnet := aws.SelectSubnetByAzIndex(lustreInstance.AzIndex, ctx.VPC, ctx.SubnetType)

	fileSystemVersion := utils.ParseLustreVersion(lustreInstance.FileSystemVersion)

	fileSystem := awsfsx.NewLustreFileSystem(ctx.Stack, jsii.String(fileSystemName), &awsfsx.LustreFileSystemProps{
		LustreConfiguration:   lustreConfiguration,
		StorageCapacityGiB:    jsii.Number(storageCapacityGiB),
		StorageType:           storageType,
		Vpc:                   ctx.VPC,
		VpcSubnet:             selectedSubnet,
		SecurityGroup:         ctx.SecurityGroups.Default,
		FileSystemTypeVersion: fileSystemVersion,
                RemovalPolicy:         parseRemovalPolicy(lustreInstance.RemovalPolicy),
        })

	l.lustre = fileSystem
	
	// 保存 Lustre 属性
	if l.properties == nil {
		l.properties = make(map[string]interface{})
	}
	l.properties["fileSystemId"] = fileSystem.FileSystemId()
	l.properties["dnsName"] = fileSystem.DnsName()
	l.properties["mountName"] = fileSystem.MountName()
	l.properties["mountPoint"] = "/" + lustreInstance.GetID()  // 挂载点
	l.properties["storageCapacityGiB"] = storageCapacityGiB

        return l
}

// createFromExisting 复用一个已存在的 FSx for Lustre 文件系统，而不是新建。
//
// 与新建路径的区别在于 dnsName / mountName 从哪来。CDK 的
// LustreFileSystem_FromLustreFileSystemAttributes 只接受 dnsName、fileSystemId
// 和 securityGroup，返回的 IFileSystem 接口仅有 FileSystemId()；而挂载必须用
// MountName（FSx 创建时随机生成，如 "sf3mfbmv"，无法从文件系统 ID 推导），
// forges/aws/eks/storage_drivers.go 建 PersistentVolume 要读它。
//
// 因此这里向 AWS 查实（合成期调 SDK 是本项目既有做法：AMI 解析、可用区、
// Secrets Manager 口令复用都是如此），而不是要求使用者手抄 —— 抄错 mountName
// 会得到一个能创建、但永远挂不上的卷。容量同样查实，用于 PV/PVC 的声明值。
//
// 查询失败就终止合成。刻意不回落到默认值：猜出来的挂载名会让问题推迟到部署后
// 才暴露，比在这里报错难查得多。
func (l *LustreForge) createFromExisting(ctx *interfaces.ForgeContext, lustreInstance *LustreInstanceConfig, fileSystemName string) interface{} {
	dnsName := lustreInstance.DnsName
	mountName := lustreInstance.MountName
	storageCapacityGiB := lustreInstance.StorageCapacityGiB

	// 配置里显式给齐了就不查（例如跨账号共享、本账号查不到的文件系统）。
	if dnsName == "" || mountName == "" || storageCapacityGiB == 0 {
		info, err := aws.DescribeLustreFileSystem(lustreInstance.FileSystemId)
		if err != nil {
			log.Fatalf("Lustre forge %q: cannot reuse file system %s: %v\n"+
				"Either grant fsx:DescribeFileSystems, or set dnsName, mountName and "+
				"storageCapacityGiB explicitly in the configuration.",
				lustreInstance.GetID(), lustreInstance.FileSystemId, err)
		}

		if info.Lifecycle != "AVAILABLE" {
			fmt.Printf("Warning: Lustre file system %s is in state %s, not AVAILABLE\n",
				info.FileSystemId, info.Lifecycle)
		}

		if dnsName == "" {
			dnsName = info.DnsName
		}
		if mountName == "" {
			mountName = info.MountName
		}
		if storageCapacityGiB == 0 {
			storageCapacityGiB = info.StorageCapacityGiB
		}
	}

	if mountName == "" {
		log.Fatalf("Lustre forge %q: file system %s has no mount name; "+
			"set mountName in the configuration",
			lustreInstance.GetID(), lustreInstance.FileSystemId)
	}

	fileSystem := awsfsx.LustreFileSystem_FromLustreFileSystemAttributes(ctx.Stack,
		jsii.String(fileSystemName), &awsfsx.FileSystemAttributes{
			DnsName:       jsii.String(dnsName),
			FileSystemId:  jsii.String(lustreInstance.FileSystemId),
			SecurityGroup: ctx.SecurityGroups.Default,
		})

	l.existing = fileSystem

	if l.properties == nil {
		l.properties = make(map[string]interface{})
	}
	l.properties["fileSystemId"] = jsii.String(lustreInstance.FileSystemId)
	l.properties["dnsName"] = jsii.String(dnsName)
	l.properties["mountName"] = jsii.String(mountName)
	l.properties["mountPoint"] = "/" + lustreInstance.GetID()
	l.properties["storageCapacityGiB"] = storageCapacityGiB
	l.properties["isExisting"] = true

	return l
}

func (l *LustreForge) CreateOutputs(ctx *interfaces.ForgeContext) {
	lustreInstance, ok := (*ctx.Instance).(*LustreInstanceConfig)
	if !ok {
		// 处理类型断言失败的情况
		return
	}

	awscdk.NewCfnOutput(ctx.Stack, jsii.String("LustreFileSystem"+lustreInstance.GetID()), &awscdk.CfnOutputProps{
		Value:       l.fileSystemId(),
		Description: jsii.String("Lustre File System ID"),
	})
}

// fileSystemId 返回文件系统 ID，不区分新建与复用 —— 复用路径下 l.lustre 是 nil，
// 直接取它会在合成期 panic。
func (l *LustreForge) fileSystemId() *string {
	if l.existing != nil {
		return l.existing.FileSystemId()
	}
	return l.lustre.FileSystemId()
}

// 获取 Lustre 文件系统
func (l *LustreForge) GetLustreFileSystem() awsfsx.LustreFileSystem {
    return l.lustre
}

// 获取存储容量
func (l *LustreForge) GetStorageCapacityGiB() int {
    if capacity, ok := l.properties["storageCapacityGiB"].(int); ok {
        return capacity
    }
    return 0
}

func (l *LustreForge) ConfigureRules(ctx *interfaces.ForgeContext) {
	// 为 Lustre 配置特定的入站规则
	// 打开 Lustre 端口 988, 1018-1023
	// 使用安全的方法添加规则，避免重复
	security.AddTcpIngressRule(ctx.SecurityGroups.Default, ctx.SecurityGroups.Public, 988, "Allow Lustre access from public subnet")
	security.AddTcpRangeIngressRule(ctx.SecurityGroups.Default, ctx.SecurityGroups.Public, 1018, 1023, "Allow Lustre access from public subnet")
	security.AddTcpIngressRule(ctx.SecurityGroups.Default, ctx.SecurityGroups.Private, 988, "Allow Lustre access from private subnet")
	security.AddTcpRangeIngressRule(ctx.SecurityGroups.Default, ctx.SecurityGroups.Private, 1018, 1023, "Allow Lustre access from private subnet")

	// 为 Lustre 配置特定的入站规则
	// 打开 Lustre 端口 988, 1018-1023
        //defaultSG.AddIngressRule(publicSG, awsec2.Port_TcpRange(jsii.Number(988), jsii.Number(988)), jsii.String("Allow Lustre access from public subnet"), nil)
        //defaultSG.AddIngressRule(publicSG, awsec2.Port_TcpRange(jsii.Number(1018), jsii.Number(1023)), jsii.String("Allow Lustre access from public subnet"), nil)
        //defaultSG.AddIngressRule(privateSG, awsec2.Port_TcpRange(jsii.Number(988), jsii.Number(988)), jsii.String("Allow Lustre access from private subnet"), nil)
        //defaultSG.AddIngressRule(privateSG, awsec2.Port_TcpRange(jsii.Number(1018), jsii.Number(1023)), jsii.String("Allow Lustre access from private subnet"), nil)

}

func (l *LustreForge) MergeConfigs(defaults config.InstanceConfig, instance config.InstanceConfig) config.InstanceConfig {
	// 从默认配置中复制基本字段
	merged := defaults.(*LustreInstanceConfig)

	// 从实例配置中覆盖基本字段
        lustreInstance := instance.(*LustreInstanceConfig)
	if instance != nil {
		if lustreInstance.GetID() != "" {
			merged.ID = lustreInstance.GetID()
		}
		if lustreInstance.Type != "" {
			merged.Type = lustreInstance.GetType()
		}
		if lustreInstance.Subnet != "" {
			merged.Subnet = lustreInstance.GetSubnet()
		}
		if lustreInstance.SecurityGroup != "" {
			merged.SecurityGroup = lustreInstance.GetSecurityGroup()
		}
	}

	if lustreInstance.AzIndex > 0 {
		merged.AzIndex = lustreInstance.AzIndex
	}

	if lustreInstance.StorageCapacityGiB > 0 {
		merged.StorageCapacityGiB = lustreInstance.StorageCapacityGiB
	}
	if lustreInstance.DataCompressionType != "" {
		merged.DataCompressionType = lustreInstance.DataCompressionType
	}
	if lustreInstance.DeploymentType != "" {
		merged.DeploymentType = lustreInstance.DeploymentType
	}
	if lustreInstance.RemovalPolicy != "" {
		merged.RemovalPolicy = lustreInstance.RemovalPolicy
	}
	if lustreInstance.FileSystemVersion != "" {
		merged.FileSystemVersion = lustreInstance.FileSystemVersion
	}
	if lustreInstance.StorageType != "" {
		merged.StorageType = lustreInstance.StorageType
	}
	// 复用已有文件系统的三个字段。MergeConfigs 是逐字段显式搬运的，漏掉一个
	// 就等于该字段永远读不到实例里的值 —— 配置写了也不生效，且不会有任何报错。
	if lustreInstance.FileSystemId != "" {
		merged.FileSystemId = lustreInstance.FileSystemId
	}
	if lustreInstance.DnsName != "" {
		merged.DnsName = lustreInstance.DnsName
	}
	if lustreInstance.MountName != "" {
		merged.MountName = lustreInstance.MountName
	}
	if lustreInstance.PerUnitStorageThroughput > 0 { 
		merged.PerUnitStorageThroughput = lustreInstance.PerUnitStorageThroughput
	}

	return merged
}

func parseDeploymentType(input string) awsfsx.LustreDeploymentType {
	// 将输入转换为小写
	lowered := strings.ToLower(input)

	// 移除所有非字母数字字符
	cleaned := strings.ReplaceAll(lowered, "_", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")

	// 将已知的变体转换为目标格式
	switch cleaned {
	case "scratch1": 
		return awsfsx.LustreDeploymentType_SCRATCH_1
	case "scratch2":
		return awsfsx.LustreDeploymentType_SCRATCH_2
	case "persistent1":
		return awsfsx.LustreDeploymentType_PERSISTENT_1
	case "persistent2":
		return awsfsx.LustreDeploymentType_PERSISTENT_2
	default:
		return awsfsx.LustreDeploymentType_SCRATCH_2
	}
}

// defaultStorageCapacityGiB 是未指定容量时的回落值，也是 SCRATCH_2 与
// PERSISTENT 系列 SSD 的最小有效容量。
const defaultStorageCapacityGiB = 1200

// defaultPerUnitStorageThroughput 返回 PERSISTENT 部署类型在未指定吞吐时的默认值。
//
// 只接受**解析后**的类型，不再按配置里的原始字符串比对。原先的实现在 MergeConfigs
// 里 switch 字符串字面量（只认 "PERSISTENT_2" 和 "persistent2"），而
// parseDeploymentType 会先删掉 `_`、`-` 再比，于是 "persistent-2" 这类等价写法被
// 两处理解成不同的东西：类型解析成 PERSISTENT_2，吞吐却落到 0，CDK 随后报
// "perUnitStorageThroughput must be 125, 250, 500 or 1000"。
//
// 取值依据 FSx 对各组合的合法值：
//   - PERSISTENT_1 SSD: 50 / 100 / 200
//   - PERSISTENT_1 HDD: 12 / 40
//   - PERSISTENT_2 SSD: 125 / 250 / 500 / 1000（HDD 不支持）
// 这里取每组的最小值，与 FSx 控制台的默认一致。
func defaultPerUnitStorageThroughput(deploymentType awsfsx.LustreDeploymentType, storageType awsfsx.StorageType) float64 {
	switch deploymentType {
	case awsfsx.LustreDeploymentType_PERSISTENT_1:
		if storageType == awsfsx.StorageType_HDD {
			return 12
		}
		return 50
	case awsfsx.LustreDeploymentType_PERSISTENT_2:
		return 125
	default:
		// SCRATCH 系列不接受这个参数，调用方不会走到这里。
		return 0
	}
}

// normalizeEnum 与各 parse* 函数的归一化方式一致：转小写，去掉 `_` 和 `-`。
// 刻意不 TrimSpace：parse* 不去空格，" retain " 在那边会落到默认的 DESTROY，
// 这里必须同样判为不认识，否则校验放行而解析出另一个值。
func normalizeEnum(input string) string {
	cleaned := strings.ToLower(input)
	cleaned = strings.ReplaceAll(cleaned, "_", "")
	return strings.ReplaceAll(cleaned, "-", "")
}

// validateCreationEnums 检查新建文件系统用到的枚举字段。空值表示「用默认值」，
// 不报错；非空但不在合法取值内就报错。合法取值必须与对应 parse* 的 case 保持一致，
// TestValidateCreationEnumsMatchesParsers 锁住这一点。
func validateCreationEnums(inst *LustreInstanceConfig) error {
	checks := []struct {
		field   string
		value   string
		allowed []string
	}{
		{"deploymentType", inst.DeploymentType, []string{"scratch1", "scratch2", "persistent1", "persistent2"}},
		{"storageType", inst.StorageType, []string{"ssd", "hdd", "intelligenttiering"}},
		{"dataCompressionType", inst.DataCompressionType, []string{"none", "lz4"}},
		{"removalPolicy", inst.RemovalPolicy, []string{"destroy", "retain"}},
		{"fileSystemVersion", inst.FileSystemVersion, []string{"2.10", "2.12", "2.15"}},
	}
	for _, c := range checks {
		if c.value == "" {
			continue
		}
		n := normalizeEnum(c.value)
		// "destory" 是早先出货配置里的拼写错误（18 个配置文件都带着它），照着复制的
		// 客户配置里普遍存在。它一直被当作 destroy 处理，所以这里按 destroy 放行并提示，
		// 不让这些配置升级后突然合成失败。
		if c.field == "removalPolicy" && n == "destory" {
			fmt.Printf("Warning: removalPolicy %q is a misspelling of \"destroy\" and is treated as destroy; "+
				"please correct it in the configuration\n", c.value)
			continue
		}
		ok := false
		for _, a := range c.allowed {
			if n == a {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("%s %q is not recognised; valid values: %s",
				c.field, c.value, strings.Join(c.allowed, ", "))
		}
	}
	return nil
}

func parseDataCompressionType(input string) awsfsx.LustreDataCompressionType {
	// 将输入转换为小写
	lowered := strings.ToLower(input)

	// 移除所有非字母数字字符
	cleaned := strings.ReplaceAll(lowered, "_", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")

	// 将已知的变体转换为目标格式
	switch cleaned {
	case "none": 
		return awsfsx.LustreDataCompressionType_NONE
	case "lz4":
		return awsfsx.LustreDataCompressionType_LZ4
	default:
		return awsfsx.LustreDataCompressionType_NONE
	}
}

func parseStorageType(input string) awsfsx.StorageType {
	lowered := strings.ToLower(input)
	cleaned := strings.ReplaceAll(lowered, "_", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")

	switch cleaned {
	case "ssd":
		return awsfsx.StorageType_SSD
	case "hdd":
		return awsfsx.StorageType_HDD
	case "intelligenttiering":
		return awsfsx.StorageType_INTELLIGENT_TIERING
	default:
		return awsfsx.StorageType_SSD
	}
}

func parseRemovalPolicy(input string) awscdk.RemovalPolicy {
	// 将输入转换为小写
	lowered := strings.ToLower(input)

	// 移除所有非字母数字字符
	cleaned := strings.ReplaceAll(lowered, "_", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")

	// 将已知的变体转换为目标格式
	switch cleaned {
	case "destroy": 
		return awscdk.RemovalPolicy_DESTROY
	case "retain": 
		return awscdk.RemovalPolicy_RETAIN
	default:
		return awscdk.RemovalPolicy_DESTROY
	}
}
func (l *LustreForge) GetProperties() map[string]interface{} {
	return l.properties
}
