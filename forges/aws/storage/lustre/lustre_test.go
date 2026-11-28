// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package lustre

import (
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"

	"github.com/aws/aws-cdk-go/awscdk/v2/awsfsx"
	"github.com/awslabs/InfraForge/core/config"
)

// TestMergeConfigsCarriesReuseFields 锁住一个会静默失效的坑。
//
// MergeConfigs 是逐字段显式搬运的：实例里的某个字段若没在这里被搬一次，配置写了
// 也永远读不到，而且不会有任何报错 —— 2026-11-27 加复用支持时就踩了这一下，
// fileSystemId 写在配置里却仍然新建了文件系统，排查到 MergeConfigs 才找到原因。
//
// 这个测试按真实调用方式（core/manager/forgemanager.go 调 MergeConfigs(defaults,
// instance)）验证三个复用字段确实到达 merged 配置。
func TestMergeConfigsCarriesReuseFields(t *testing.T) {
	forge := &LustreForge{}

	defaults := &LustreInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "fsx", Type: "LUSTRE"},
		DeploymentType:     "scratch2",
	}
	instance := &LustreInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "fsx"},
		FileSystemId:       "fs-05bdf3317d154b5a7",
		DnsName:            "fs-05bdf3317d154b5a7.fsx.cn-northwest-1.amazonaws.com",
		MountName:          "sf3mfbmv",
	}

	merged, ok := forge.MergeConfigs(defaults, instance).(*LustreInstanceConfig)
	if !ok {
		t.Fatalf("MergeConfigs returned %T, want *LustreInstanceConfig", merged)
	}

	cases := []struct {
		field string
		got   string
		want  string
	}{
		{"FileSystemId", merged.FileSystemId, instance.FileSystemId},
		{"DnsName", merged.DnsName, instance.DnsName},
		{"MountName", merged.MountName, instance.MountName},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("merged.%s = %q, want %q — the field is not carried over in "+
				"MergeConfigs, so setting it in the configuration has no effect",
				c.field, c.got, c.want)
		}
	}
}

// TestMergeConfigsLeavesReuseFieldsEmptyByDefault 确认不写复用字段时它们保持为空，
// 也就是 Create 仍然走新建路径。空字符串是「不复用」的唯一判据（lustre.go 的
// FileSystemId != "" 分支），所以这里不能被 defaults 或别处悄悄填上值。
func TestMergeConfigsLeavesReuseFieldsEmptyByDefault(t *testing.T) {
	forge := &LustreForge{}

	defaults := &LustreInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "fsx", Type: "LUSTRE"},
		DeploymentType:     "scratch2",
		StorageCapacityGiB: 1200,
	}
	instance := &LustreInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "fsx"},
	}

	merged := forge.MergeConfigs(defaults, instance).(*LustreInstanceConfig)

	if merged.FileSystemId != "" {
		t.Errorf("merged.FileSystemId = %q, want empty so Create builds a new file system",
			merged.FileSystemId)
	}
	if merged.DnsName != "" || merged.MountName != "" {
		t.Errorf("merged.DnsName = %q, merged.MountName = %q, want both empty",
			merged.DnsName, merged.MountName)
	}
}

// TestMergeConfigsKeepsDefaultsForCreationFields 锁住一个有生产影响的坑。
//
// 2026-11-27：客户配置里 defaults.perUnitStorageThroughput = 250（PERSISTENT_2），
// 部署出来却是 125 —— 整整少一半吞吐，而且没有任何报错。原因是 MergeConfigs 里
// 这三个字段都带一个 else 分支：实例块没写该字段时，它不是保留 defaults 的值，
// 而是把 merged 覆盖成硬编码常量（125/50、"SSD"、1200）。
//
// defaults 的值在进入 MergeConfigs 时已经在 merged 里了，实例没覆盖就该原样保留；
// 默认值属于 Create 的职责（那里按解析后的类型决定，见
// defaultPerUnitStorageThroughput）。
func TestMergeConfigsKeepsDefaultsForCreationFields(t *testing.T) {
	forge := &LustreForge{}

	defaults := &LustreInstanceConfig{
		BaseInstanceConfig:       config.BaseInstanceConfig{ID: "fsx", Type: "LUSTRE"},
		DeploymentType:           "persistent2",
		StorageType:              "hdd",
		StorageCapacityGiB:       6000,
		PerUnitStorageThroughput: 250,
	}
	// 实例块只给 id —— 出货配置就是这个形状。
	instance := &LustreInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "fsx"},
	}

	merged := forge.MergeConfigs(defaults, instance).(*LustreInstanceConfig)

	if merged.PerUnitStorageThroughput != 250 {
		t.Errorf("merged.PerUnitStorageThroughput = %v, want 250 — defaults must survive "+
			"when the instance does not override it (a hardcoded 125 silently halved a "+
			"customer's throughput)", merged.PerUnitStorageThroughput)
	}
	if merged.StorageType != "hdd" {
		t.Errorf("merged.StorageType = %q, want \"hdd\" — not clobbered to SSD", merged.StorageType)
	}
	if merged.StorageCapacityGiB != 6000 {
		t.Errorf("merged.StorageCapacityGiB = %d, want 6000 — not clobbered to 1200",
			merged.StorageCapacityGiB)
	}
}

// TestDefaultPerUnitStorageThroughput 覆盖默认吞吐的取值，重点是它按**解析后**的
// 类型判断。原先的实现 switch 配置里的原始字符串，只认 "PERSISTENT_2" 和
// "persistent2"；而 parseDeploymentType 会先删掉 `_` 和 `-`，所以 "persistent-2"
// 被类型解析接受、却拿不到吞吐默认值，合成期报 "must be 125, 250, 500 or 1000, got: 0"。
func TestDefaultPerUnitStorageThroughput(t *testing.T) {
	cases := []struct {
		name       string
		deployment awsfsx.LustreDeploymentType
		storage    awsfsx.StorageType
		want       float64
	}{
		{"persistent1 ssd", awsfsx.LustreDeploymentType_PERSISTENT_1, awsfsx.StorageType_SSD, 50},
		{"persistent1 hdd", awsfsx.LustreDeploymentType_PERSISTENT_1, awsfsx.StorageType_HDD, 12},
		{"persistent2 ssd", awsfsx.LustreDeploymentType_PERSISTENT_2, awsfsx.StorageType_SSD, 125},
		{"scratch2", awsfsx.LustreDeploymentType_SCRATCH_2, awsfsx.StorageType_SSD, 0},
	}
	for _, c := range cases {
		if got := defaultPerUnitStorageThroughput(c.deployment, c.storage); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestDeploymentTypeSpellingVariantsAgree 确认 parseDeploymentType 接受的每种写法，
// 都能在 defaultPerUnitStorageThroughput 里拿到非零的默认吞吐。两处对同一个值理解
// 不一致，就会合成出 perUnitStorageThroughput=0 而被 CDK 拒绝。
func TestDeploymentTypeSpellingVariantsAgree(t *testing.T) {
	for _, spelling := range []string{
		"persistent2", "PERSISTENT_2", "persistent-2", "Persistent2", "PERSISTENT-2",
		"persistent1", "PERSISTENT_1", "persistent-1",
	} {
		parsed := parseDeploymentType(spelling)
		if parsed != awsfsx.LustreDeploymentType_PERSISTENT_1 &&
			parsed != awsfsx.LustreDeploymentType_PERSISTENT_2 {
			t.Fatalf("%q parsed to %v, expected a PERSISTENT type — fix the test's premise",
				spelling, parsed)
		}
		if got := defaultPerUnitStorageThroughput(parsed, awsfsx.StorageType_SSD); got == 0 {
			t.Errorf("%q: default throughput is 0, which CDK rejects; the spelling is "+
				"accepted by parseDeploymentType but not by the throughput default",
				spelling)
		}
	}
}

// TestValidateCreationEnums 锁住「新建参数写错就报错」。最要紧的是 removalPolicy：
// 解析器对不认识的值回落到 DESTROY，"retian" 会让删栈时连数据一起删掉（已实测，
// 改动前合成出 DeletionPolicy: Delete 且无任何提示）。
func TestValidateCreationEnums(t *testing.T) {
	bad := []LustreInstanceConfig{
		{RemovalPolicy: "retian"},
		{RemovalPolicy: " retain "}, // parse* 不去空格，会落到 DESTROY，所以这里也必须拒绝
		{DeploymentType: "persistant2"},
		{StorageType: "hhd"},
		{DataCompressionType: "zstd"},
		{FileSystemVersion: "2.16"},
	}
	for _, inst := range bad {
		inst := inst
		if err := validateCreationEnums(&inst); err == nil {
			t.Errorf("%+v: expected an error — the parser would silently fall back to a default", inst)
		}
	}

	good := LustreInstanceConfig{
		RemovalPolicy: "RETAIN", DeploymentType: "persistent-2", StorageType: "Intelligent_Tiering",
		DataCompressionType: "LZ4", FileSystemVersion: "2.15",
	}
	if err := validateCreationEnums(&good); err != nil {
		t.Errorf("valid spellings rejected: %v", err)
	}
	// 早先出货配置里的拼写错误，客户配置里普遍存在：放行（按 destroy 处理）而不是报错。
	if err := validateCreationEnums(&LustreInstanceConfig{RemovalPolicy: "destory"}); err != nil {
		t.Errorf("legacy misspelling \"destory\" must stay accepted, got %v", err)
	}
	if got := parseRemovalPolicy("destory"); got != awscdk.RemovalPolicy_DESTROY {
		t.Errorf("parseRemovalPolicy(destory) = %v, want DESTROY", got)
	}
	if err := validateCreationEnums(&LustreInstanceConfig{}); err != nil {
		t.Errorf("empty values must mean defaults, got %v", err)
	}
}

// TestValidateCreationEnumsMatchesParsers 确认校验放行的每个值，解析器都识别为对应的
// 那个值，而不是碰巧落到默认分支。两边的取值表一旦不同步，就会「校验通过、解析错了」。
func TestValidateCreationEnumsMatchesParsers(t *testing.T) {
	if got := parseRemovalPolicy("retain"); got != awscdk.RemovalPolicy_RETAIN {
		t.Errorf("parseRemovalPolicy(retain) = %v", got)
	}
	for in, want := range map[string]awsfsx.LustreDeploymentType{
		"scratch1": awsfsx.LustreDeploymentType_SCRATCH_1, "scratch2": awsfsx.LustreDeploymentType_SCRATCH_2,
		"persistent1": awsfsx.LustreDeploymentType_PERSISTENT_1, "persistent2": awsfsx.LustreDeploymentType_PERSISTENT_2,
	} {
		if got := parseDeploymentType(in); got != want {
			t.Errorf("parseDeploymentType(%s) = %v, want %v", in, got, want)
		}
	}
	for in, want := range map[string]awsfsx.StorageType{
		"ssd": awsfsx.StorageType_SSD, "hdd": awsfsx.StorageType_HDD, "intelligenttiering": awsfsx.StorageType_INTELLIGENT_TIERING,
	} {
		if got := parseStorageType(in); got != want {
			t.Errorf("parseStorageType(%s) = %v, want %v", in, got, want)
		}
	}
	if got := parseDataCompressionType("lz4"); got != awsfsx.LustreDataCompressionType_LZ4 {
		t.Errorf("parseDataCompressionType(lz4) = %v", got)
	}
}
