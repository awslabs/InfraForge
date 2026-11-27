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
	"strings"
	"testing"

	"github.com/awslabs/InfraForge/core/config"
)

func TestResolveQueueAzIndex(t *testing.T) {
	cases := []struct {
		name      string
		group     int
		computeAz string
		pgAz      string
		pg        bool
		azIndex   int
		wantAz    int
		wantAll   bool
	}{
		// 不写 computeAzIndex：跟随 azIndex（与头节点同一个 AZ）。
		{"default follows azIndex", 0, "", "", false, 1, 1, false},
		// 都没有 AZ：保持改动前的跨所有 AZ。
		{"nothing set keeps all AZs", 0, "", "", false, 0, 0, true},
		// 显式 0：跨所有 AZ（老集群想保持原样就这么写）。
		{"explicit 0 means all AZs", 0, "0", "", false, 1, 0, true},
		{"explicit value wins", 1, "1,3", "", false, 1, 3, false},
		// 越界沿用最后一个值，与其他按组字段一致。
		{"broadcast last value", 4, "2", "", false, 1, 2, false},
		// 放置组：兼容 pgAzIndex，行为与改动前一致。
		{"pg uses pgAzIndex", 0, "", "2", true, 1, 2, false},
		{"pg with pgAzIndex 0 falls back to azIndex", 1, "", "1,0", true, 3, 3, false},
		{"pg computeAzIndex wins over unset pgAzIndex", 0, "2", "", true, 1, 2, false},
		{"pg equal values are fine", 0, "2", "2", true, 1, 2, false},
		// 放置组不能跨 AZ：0 按跟随 azIndex 处理。
		{"pg explicit 0 is single AZ", 0, "0", "", true, 1, 1, false},
		// pgAzIndex 只在开了放置组时才读，与改动前一致。
		{"pgAzIndex ignored without pg", 0, "", "3", false, 1, 1, false},
	}
	for _, c := range cases {
		az, all, err := resolveQueueAzIndex("computeAzIndex", c.group, c.computeAz, c.pgAz, c.pg, c.azIndex)
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
			continue
		}
		if az != c.wantAz || all != c.wantAll {
			t.Errorf("%s: got (az=%d, all=%v), want (az=%d, all=%v)", c.name, az, all, c.wantAz, c.wantAll)
		}
	}
}

// TestResolveQueueAzIndexRejects 锁住两条「报错而不是悄悄选一个」的规则。
func TestResolveQueueAzIndexRejects(t *testing.T) {
	cases := []struct {
		name      string
		group     int
		computeAz string
		pgAz      string
		pg        bool
		wantInErr string
	}{
		{"conflict with pgAzIndex", 0, "2", "1", true, "pgAzIndex"},
		{"not a number", 1, "1,a", "", false, `"a"`},
		{"negative", 0, "-1", "", false, `"-1"`},
	}
	for _, c := range cases {
		_, _, err := resolveQueueAzIndex("computeAzIndex", c.group, c.computeAz, c.pgAz, c.pg, 1)
		if err == nil {
			t.Errorf("%s: expected an error, got nil — a wrong AZ would be picked silently", c.name)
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
		ComputeAzIndex:     "1,3",
		GpuComputeAzIndex:  "2",
	}
	merged := f.MergeConfigs(defaults, instance).(*ParallelClusterInstanceConfig)
	if merged.ComputeAzIndex != "1,3" {
		t.Errorf("merged.ComputeAzIndex = %q, want \"1,3\" — not carried over in MergeConfigs", merged.ComputeAzIndex)
	}
	if merged.GpuComputeAzIndex != "2" {
		t.Errorf("merged.GpuComputeAzIndex = %q, want \"2\" — not carried over in MergeConfigs", merged.GpuComputeAzIndex)
	}
}
