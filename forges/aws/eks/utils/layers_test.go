// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/jsii-runtime-go"
)

// layerAssetKey 把 layer synth 出来，返回 LayerVersion 的资产 S3Key。
//
// 为什么用 S3Key 而不是 construct path：每个 layer 的 path 都是 "<stack>/kubectl"，
// 与具体用了哪个 kubectlvNN 包无关，拿它比较永远是「不同」——那是个空判据。
// 资产 S3Key 来自 layer 压缩包的内容哈希，不同 kubectl 版本必然不同，
// 同一个包则必然相同，这才真的能区分走了哪个分支。
func layerAssetKey(t *testing.T, eksVersion string) string {
	t.Helper()

	outdir := t.TempDir()
	app := awscdk.NewApp(&awscdk.AppProps{Outdir: jsii.String(outdir)})
	stack := awscdk.NewStack(app, jsii.String("t"), nil)
	if layer := GetKubectlLayer(stack, "kubectl", eksVersion); layer == nil {
		t.Fatalf("eksVersion=%q: GetKubectlLayer 返回 nil", eksVersion)
	}
	app.Synth(nil)

	entries, err := os.ReadDir(outdir)
	if err != nil {
		t.Fatalf("读 outdir 失败: %v", err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".template.json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(outdir, e.Name()))
		if err != nil {
			t.Fatalf("读模板失败: %v", err)
		}
		var tpl struct {
			Resources map[string]struct {
				Type       string `json:"Type"`
				Properties struct {
					Content struct {
						S3Key string `json:"S3Key"`
					} `json:"Content"`
				} `json:"Properties"`
			} `json:"Resources"`
		}
		if err := json.Unmarshal(raw, &tpl); err != nil {
			t.Fatalf("解析模板失败: %v", err)
		}
		for _, r := range tpl.Resources {
			if r.Type == "AWS::Lambda::LayerVersion" {
				return r.Properties.Content.S3Key
			}
		}
	}
	t.Fatalf("eksVersion=%q: synth 产物里找不到 AWS::Lambda::LayerVersion", eksVersion)
	return ""
}

// TestGetKubectlLayerPerVersion 固化「每个登记的 EKS 版本拿到的是自己那个 kubectl layer」。
//
// 这条判据存在的原因：GetKubectlLayer 的 default 分支会兜底返回最新 layer，所以漏登记
// 一个版本不会报错，只会悄悄给出一个比集群旧的 kubectl —— 而 kubectl 的官方偏差策略是
// 与 kube-apiserver 相差不超过一个 minor
// （https://kubernetes.io/releases/version-skew-policy/）。
//
// 2026-11 实测过这个失效场景：当时 1.36/1.37 都落到 default，synth 照样成功，
// 生成的 layer 资产 S3Key 与 1.35 完全相同（83632ece…）。本测试正是针对那一幕 ——
// 把 layers.go 退回那个版本，这个测试会红在「1.35 与 1.36 拿到了同一个 layer」。
func TestGetKubectlLayerPerVersion(t *testing.T) {
	versions := []string{"1.33", "1.34", "1.35", "1.36", "1.37"}

	keys := make(map[string]string, len(versions))
	for _, v := range versions {
		keys[v] = layerAssetKey(t, v)
	}
	for i, v := range versions {
		for _, w := range versions[i+1:] {
			if keys[v] == keys[w] {
				t.Errorf("eksVersion %s 与 %s 拿到了同一个 kubectl layer（资产 %s）"+
					"——说明其中一个落到了 default 兜底，需要在 GetKubectlLayer 里登记",
					v, w, keys[v][:16])
			}
		}
	}
}

// TestGetKubectlLayerFallback 明确「未登记的版本会兜底到最新 layer，而不是 panic 或 nil」。
// 这是有意的行为：EKS 放出新版本时，即使 cdklabs 还没发对应的 kubectl layer 包，
// 部署也不该直接失败。但兜底意味着 kubectl 可能比集群旧，新版本仍应尽快登记。
func TestGetKubectlLayerFallback(t *testing.T) {
	newest := layerAssetKey(t, "1.37")
	for _, v := range []string{"1.38", "1.99", "", "latest"} {
		if got := layerAssetKey(t, v); got != newest {
			t.Errorf("eksVersion=%q 期望兜底到最新 layer(%s)，实际 %s",
				v, newest[:16], got[:16])
		}
	}
}
