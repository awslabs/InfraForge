// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package lustre

import (
	"testing"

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
