// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package utils

import (
    "github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
    "github.com/aws/constructs-go/constructs/v10"
    "github.com/aws/jsii-runtime-go"

    kubectlv33 "github.com/cdklabs/awscdk-kubectl-go/kubectlv33/v2"
    kubectlv34 "github.com/cdklabs/awscdk-kubectl-go/kubectlv34/v2"
    kubectlv35 "github.com/cdklabs/awscdk-kubectl-go/kubectlv35/v2"
    kubectlv36 "github.com/cdklabs/awscdk-kubectl-go/kubectlv36/v2"
    kubectlv37 "github.com/cdklabs/awscdk-kubectl-go/kubectlv37/v2"
)

// GetKubectlLayer 根据 EKS 版本返回合适的 KubectlLayer。
//
// kubectl 的官方版本偏差策略是「与 kube-apiserver 相差不超过一个 minor」
// （https://kubernetes.io/releases/version-skew-policy/），所以每个 EKS 版本都应当
// 有对应的 layer；default 分支只是兜底，落到它意味着 layer 比集群旧，
// 新版本必须在这里显式登记，不能依赖兜底。
func GetKubectlLayer(scope constructs.Construct, id string, eksVersion string) awslambda.ILayerVersion {
    switch eksVersion {
    case "1.33":
        return kubectlv33.NewKubectlV33Layer(scope, jsii.String(id))
    case "1.34":
        return kubectlv34.NewKubectlV34Layer(scope, jsii.String(id))
    case "1.35":
        return kubectlv35.NewKubectlV35Layer(scope, jsii.String(id))
    case "1.36":
        return kubectlv36.NewKubectlV36Layer(scope, jsii.String(id))
    case "1.37", "latest":
        return kubectlv37.NewKubectlV37Layer(scope, jsii.String(id))
    default:
        // 未登记的版本（1.38 及更新）：用目前最新的 layer。
        // 注意这可能超出 kubectl 的 ±1 minor 偏差范围，见上面的说明。
        return kubectlv37.NewKubectlV37Layer(scope, jsii.String(id))
    }
}

