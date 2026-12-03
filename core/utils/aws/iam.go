// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"

	"github.com/awslabs/InfraForge/core/partition"
	"github.com/awslabs/InfraForge/core/utils/types"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

// policyArnPattern 匹配 IAM 托管策略的完整 ARN：AWS 托管（账号位为 aws）或客户托管
// （12 位账号），策略名可带路径。
var policyArnPattern = regexp.MustCompile(`^arn:([a-z0-9-]+):iam::(aws|[0-9]{12}):policy/[A-Za-z0-9+=,.@_/-]+$`)

// policyNamePattern 是 AWS 托管策略名（可带 service-role/ 这类路径）。含冒号等字符的
// 一律不是策略名，多半是 ARN 写残了。
var policyNamePattern = regexp.MustCompile(`^[A-Za-z0-9+=,.@_-]+(/[A-Za-z0-9+=,.@_-]+)*$`)

// ParsePolicyEntry 解析策略字段里的一项，返回 (arn, isArn, error)。
//
//   - 以 "arn:" 开头：完整 ARN，用于客户托管策略（也接受 AWS 托管策略的完整 ARN）。
//     格式不对、或分区与部署区域不符（例如在 cn 区写了 arn:aws:）都报错 —— 分区不对的
//     ARN 部署时必定挂载失败，而且不替用户改写，否则他永远不知道自己写错了。
//   - 其他：AWS 托管策略名，返回 isArn=false，由调用方按名字处理（保持
//     ${AWS::Partition} 写法，模板与以前一致）。
//
// 以前所有 forge 一律把这一项当成 AWS 托管策略名，完整 ARN 会被拼成
// ":iam::aws:policy/arn:aws:iam::<账号>:policy/x"，合成不报错、部署时才失败。
func ParsePolicyEntry(entry string) (string, bool, error) {
	if strings.HasPrefix(entry, "arn:") {
		m := policyArnPattern.FindStringSubmatch(entry)
		if m == nil {
			return "", false, fmt.Errorf("policy %q is not a valid IAM managed policy ARN "+
				"(want arn:<partition>:iam::<account id or aws>:policy/<name>)", entry)
		}
		if want := partition.DefaultPartition; want != "" && m[1] != want {
			return "", false, fmt.Errorf("policy %q is in partition %q but this stack deploys to partition %q; "+
				"write arn:%s:...", entry, m[1], want, want)
		}
		return entry, true, nil
	}
	if !policyNamePattern.MatchString(entry) {
		return "", false, fmt.Errorf("policy %q is neither an AWS managed policy name "+
			"(e.g. AmazonSSMManagedInstanceCore, service-role/...) nor a full policy ARN", entry)
	}
	return "", false, nil
}

// PolicyArn 把策略字段里的一项转成完整 ARN（给需要 ARN 字符串的场景，例如
// ParallelCluster 的 AdditionalIamPolicies）。名字按 AWS 托管策略拼到给定分区。
func PolicyArn(entry, partitionName string) (string, error) {
	arn, isArn, err := ParsePolicyEntry(entry)
	if err != nil {
		return "", err
	}
	if isArn {
		return arn, nil
	}
	return fmt.Sprintf("arn:%s:iam::aws:policy/%s", partitionName, entry), nil
}

var (
	importedPolicies   = map[string]awsiam.IManagedPolicy{}
	importedPoliciesMu sync.Mutex
)

// importedPolicy 按 ARN 引用一个已有的托管策略。以角色所在的栈为 scope，同一个栈里
// 同一个 ARN 只引用一次、多个角色共用（construct ID 不能重复）；缓存键带栈路径，
// 同一进程里的另一个栈各自引用。这只是引用，不生成任何资源。
func importedPolicy(role awsiam.IRole, arn string) awsiam.IManagedPolicy {
	stack := role.Stack()
	key := *stack.Node().Path() + "|" + arn
	importedPoliciesMu.Lock()
	defer importedPoliciesMu.Unlock()
	if p, ok := importedPolicies[key]; ok {
		return p
	}
	id := fmt.Sprintf("ManagedPolicy-%s", types.HashString(arn))
	p := awsiam.ManagedPolicy_FromManagedPolicyArn(stack, jsii.String(id), jsii.String(arn))
	importedPolicies[key] = p
	return p
}

// AddManagedPolicies 把逗号分隔的策略挂到角色上。每一项可以是 AWS 托管策略名，
// 也可以是完整 ARN（客户托管策略），规则见 ParsePolicyEntry；写错就终止合成。
func AddManagedPolicies(role awsiam.IRole, policyNames string) {
	// 重复项不必在这里去重：CDK 的 AddManagedPolicy 本身按 ARN 去重。
	for _, policyName := range strings.Split(policyNames, ",") {
		policyName = strings.TrimSpace(policyName)
		if policyName == "" {
			continue
		}
		arn, isArn, err := ParsePolicyEntry(policyName)
		if err != nil {
			log.Fatalf("IAM policy: %v", err)
		}
		if isArn {
			role.AddManagedPolicy(importedPolicy(role, arn))
		} else {
			role.AddManagedPolicy(awsiam.ManagedPolicy_FromAwsManagedPolicyName(jsii.String(policyName)))
		}
	}
}

// CreateRole 创建带有指定策略的角色
func CreateRole(scope constructs.Construct, roleId string, policyNames string, servicePrincipal string) awsiam.IRole {
	role := awsiam.NewRole(scope, jsii.String(roleId), &awsiam.RoleProps{
		AssumedBy: awsiam.NewServicePrincipal(jsii.String(servicePrincipal+".amazonaws.com"), nil),
	})
	
	if policyNames != "" {
		AddManagedPolicies(role, policyNames)
	}
	
	return role
}

