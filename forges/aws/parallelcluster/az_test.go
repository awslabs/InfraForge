// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package parallelcluster

// 注意：本包里既有的 parallelcluster_test.go 自 2025-09 起就编译不过（引用了已不存在
// 的字段和构造函数），所以 `go test ./forges/aws/parallelcluster/` 目前整包失败，与
// 本文件无关。单独跑本文件可用 overlay 把那个旧文件排除掉：
//
//	echo '{"Replace":{"'$PWD'/forges/aws/parallelcluster/parallelcluster_test.go":""}}' > /tmp/ov.json
//	go test -overlay /tmp/ov.json ./forges/aws/parallelcluster/

import (
	"fmt"
	"strings"
	"testing"

	"github.com/awslabs/InfraForge/core/config"
)

func TestResolveQueueAzs(t *testing.T) {
	cases := []struct {
		name      string
		group     int
		computeAz string
		pgAz      string
		pg, efa   bool
		azIndex   int
		wantAzs   []int
		wantAll   bool
	}{
		// 不写 computeAzIndex 与写 0 等价：跨所有 AZ，即加入本字段之前的行为，
		// 与 azIndex（头节点）无关。
		{"unset means all AZs", 0, "", "", false, false, 1, nil, true},
		{"unset with azIndex 0", 0, "", "", false, false, 0, nil, true},
		{"explicit 0 means all AZs", 0, "0", "", false, false, 1, nil, true},
		// 两级写法：分号分组，组内逗号列 AZ —— 与 computeNodeType 一致。
		{"group 1 single AZ", 0, "1;1,2", "", false, false, 1, []int{1}, false},
		{"group 2 two AZs", 1, "1;1,2", "", false, false, 1, []int{1, 2}, false},
		{"group 2 all AZs", 1, "1;0", "", false, false, 1, nil, true},
		// 顺序保留（prioritized 分配策略按 SubnetIds 顺序排优先级）。
		{"order preserved", 0, "3,1,2", "", false, false, 1, []int{3, 1, 2}, false},
		{"duplicates dropped", 0, "2,2,1", "", false, false, 1, []int{2, 1}, false},
		// 越界沿用最后一组，与 computeNodeType 之外的按组字段一致。
		{"broadcast last group", 4, "1;2,3", "", false, false, 1, []int{2, 3}, false},
		// 放置组：兼容 pgAzIndex（逗号逐组），行为与改动前一致。
		{"pg uses pgAzIndex", 0, "", "2", true, false, 1, []int{2}, false},
		{"pg with pgAzIndex 0 falls back to azIndex", 1, "", "1,0", true, false, 3, []int{3}, false},
		{"pg computeAzIndex wins over unset pgAzIndex", 0, "2", "", true, false, 1, []int{2}, false},
		{"pg equal values are fine", 0, "2", "2", true, false, 1, []int{2}, false},
		// 放置组不能跨 AZ：单独的 0 按跟随 azIndex 处理（兼容改动前）。
		{"pg explicit 0 is single AZ", 0, "0", "", true, false, 1, []int{1}, false},
		// pgAzIndex 只在开了放置组时才读，与改动前一致。
		{"pgAzIndex ignored without pg", 0, "", "3", false, false, 1, nil, true},
		// EFA 单 AZ 没问题；不写时跟随 azIndex 也是单 AZ。
		{"efa single AZ", 0, "2", "", false, true, 1, []int{2}, false},
		// EFA 组不写或写 0：保持旧行为，不报错（照默认配置写 "0" 的组不能突然失败）。
		{"efa unset keeps old behaviour", 0, "", "", false, true, 1, nil, true},
		{"efa explicit 0 keeps old behaviour", 0, "0", "", false, true, 1, nil, true},
	}
	for _, c := range cases {
		azs, all, err := resolveQueueAzs("computeAzIndex", c.group, c.computeAz, c.pgAz, c.pg, c.efa, c.azIndex)
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
			continue
		}
		if all != c.wantAll || fmt.Sprint(azs) != fmt.Sprint(c.wantAzs) {
			t.Errorf("%s: got (azs=%v, all=%v), want (azs=%v, all=%v)", c.name, azs, all, c.wantAzs, c.wantAll)
		}
	}
}

// TestResolveQueueAzsRejects 锁住「报错而不是悄悄选一个」的各条规则。
func TestResolveQueueAzsRejects(t *testing.T) {
	cases := []struct {
		name      string
		group     int
		computeAz string
		pgAz      string
		pg, efa   bool
		wantInErr string
	}{
		{"conflict with pgAzIndex", 0, "2", "1", true, false, "pgAzIndex"},
		{"not a number", 1, "1;1,a", "", false, false, `"1,a"`},
		{"negative", 0, "-1", "", false, false, `"-1"`},
		{"0 mixed with AZs", 0, "0,1", "", false, false, "cannot be combined"},
		{"placement group with several AZs", 0, "1,2", "", true, false, "placement group"},
		{"EFA with several AZs", 0, "1,2", "", false, true, "EFA"},
	}
	for _, c := range cases {
		_, _, err := resolveQueueAzs("computeAzIndex", c.group, c.computeAz, c.pgAz, c.pg, c.efa, 1)
		if err == nil {
			t.Errorf("%s: expected an error, got nil — the queue would be placed silently", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.wantInErr) {
			t.Errorf("%s: error %q should mention %s", c.name, err, c.wantInErr)
		}
	}
}

// TestMergeConfigsCarriesComputeAzIndex 确认新字段经过 MergeConfigs 后还在 ——
// 它是逐字段搬运的，漏搬就等于配置写了也读不到。
func TestMergeConfigsCarriesComputeAzIndex(t *testing.T) {
	f := &ParallelClusterForge{}
	defaults := &ParallelClusterInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "pc", Type: "PARALLELCLUSTER"},
	}
	instance := &ParallelClusterInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "pc"},
		ComputeAzIndex:     "1;1,2",
		GpuComputeAzIndex:  "2",
	}
	merged := f.MergeConfigs(defaults, instance).(*ParallelClusterInstanceConfig)
	if merged.ComputeAzIndex != "1;1,2" {
		t.Errorf("merged.ComputeAzIndex = %q, want \"1;1,2\" — not carried over in MergeConfigs", merged.ComputeAzIndex)
	}
	if merged.GpuComputeAzIndex != "2" {
		t.Errorf("merged.GpuComputeAzIndex = %q, want \"2\" — not carried over in MergeConfigs", merged.GpuComputeAzIndex)
	}
}

// TestValidatePerGroupBools：按组布尔字段写错要报错。list.GetBool 把任何非 "true"
// 的值当 false，"ture" 会让 disableCpuSpotQueue 失效、spot 队列照样生成（已实测）。
func TestValidatePerGroupBools(t *testing.T) {
	bad := []ParallelClusterInstanceConfig{
		{DisableCpuSpotQueue: "ture"},
		{DisableGpuSpotQueue: "yes"},
		{EnableEfa: "true,1"},
		{PlacementGroupEnabled: "true,"},
		{GpuEnableEfa: "on"},
		{GpuPlacementGroupEnabled: "false;true"},
	}
	for _, inst := range bad {
		inst := inst
		if err := validatePerGroupBools(&inst); err == nil {
			t.Errorf("%+v: expected an error — the value would silently become false", inst)
		}
	}
	good := ParallelClusterInstanceConfig{
		EnableEfa: "true,false", PlacementGroupEnabled: "TRUE, False", DisableCpuSpotQueue: "true",
	}
	if err := validatePerGroupBools(&good); err != nil {
		t.Errorf("valid values rejected: %v", err)
	}
}

func TestMergeConfigsCarriesSpotMaxSize(t *testing.T) {
	f := &ParallelClusterForge{}
	defaults := &ParallelClusterInstanceConfig{BaseInstanceConfig: config.BaseInstanceConfig{ID: "pc"}}
	instance := &ParallelClusterInstanceConfig{
		BaseInstanceConfig: config.BaseInstanceConfig{ID: "pc"},
		SpotMaxSize:        20,
		GpuSpotMaxSize:     6,
	}
	merged := f.MergeConfigs(defaults, instance).(*ParallelClusterInstanceConfig)
	if merged.SpotMaxSize != 20 || merged.GpuSpotMaxSize != 6 {
		t.Errorf("merged spot max = (%d, %d), want (20, 6) — not carried over in MergeConfigs",
			merged.SpotMaxSize, merged.GpuSpotMaxSize)
	}
}

// existingKeyName 必须在 MergeConfigs 里搬运。
func TestMergeConfigsCarriesExistingKeyName(t *testing.T) {
	f := &ParallelClusterForge{}
	merged := f.MergeConfigs(&ParallelClusterInstanceConfig{}, &ParallelClusterInstanceConfig{ExistingKeyName: "my-key"}).(*ParallelClusterInstanceConfig)
	if merged.ExistingKeyName != "my-key" {
		t.Errorf("existingKeyName not carried over: got %q", merged.ExistingKeyName)
	}
}

func TestMergeConfigsInstanceKeyNameOptsOutOfReuse(t *testing.T) {
	merged := (&ParallelClusterForge{}).MergeConfigs(&ParallelClusterInstanceConfig{ExistingKeyName: "shared"}, &ParallelClusterInstanceConfig{KeyName: "mine"}).(*ParallelClusterInstanceConfig)
	if merged.KeyName != "mine" || merged.ExistingKeyName != "" {
		t.Errorf("got (keyName=%q, existingKeyName=%q), want (mine, \"\")", merged.KeyName, merged.ExistingKeyName)
	}
}
