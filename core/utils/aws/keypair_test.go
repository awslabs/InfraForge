// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"fmt"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsec2"
	"github.com/aws/jsii-runtime-go"
	"github.com/awslabs/InfraForge/core/partition"
	"github.com/awslabs/InfraForge/core/utils/types"
)

func newTestStack(name string) awscdk.Stack {
	return awscdk.NewStack(awscdk.NewApp(nil), jsii.String(name), nil)
}

func keyPairIds(stack awscdk.Stack) []string {
	var ids []string
	for _, c := range *stack.Node().Children() {
		if _, ok := c.(awsec2.KeyPair); ok {
			ids = append(ids, *c.Node().Id())
		}
	}
	return ids
}

// keyName 为空时，逻辑 ID 必须由固定字符串算出，不能由 *awscdk.Aws_STACK_NAME()
// 算出 —— 后者是 ${Token[AWS.StackName.N]}，N 随合成过程变化，同一份配置连跑两次
// 逻辑 ID 都会不同，更新时 CloudFormation 报 "already exists"。
func TestStackDefaultKeyPairIdIsStable(t *testing.T) {
	partition.DefaultRegion = "eu-central-1"
	stack := newTestStack("kp-stable")
	ResolveKeyPair(stack, "", "", "ubuntu")

	want := fmt.Sprintf("KeyPair-%s", types.HashString("${AWS::StackName}-linux-eu-central-1"))
	tokenBased := fmt.Sprintf("KeyPair-%s", types.HashString(*awscdk.Aws_STACK_NAME()+"-linux-eu-central-1"))
	ids := keyPairIds(stack)
	if len(ids) != 1 || ids[0] != want {
		t.Fatalf("stack-default KeyPair ids = %v, want [%s]", ids, want)
	}
	if ids[0] == tokenBased {
		t.Fatalf("KeyPair id %s is derived from the stack-name token, which changes between syntheses", ids[0])
	}
}

// 同一个栈里，keyName 为空的实例共用一把 key；Linux 与 Windows 各一把。
func TestStackDefaultKeyPairIsSharedWithinStack(t *testing.T) {
	partition.DefaultRegion = "eu-central-1"
	stack := newTestStack("kp-shared")
	a := ResolveKeyPair(stack, "", "", "ubuntu")
	b := ResolveKeyPair(stack, "", "", "amazon")
	w := ResolveKeyPair(stack, "", "", "windows")
	if a != b {
		t.Error("two Linux instances with empty keyName must share one KeyPair")
	}
	if a == w {
		t.Error("Linux and Windows must get separate KeyPairs")
	}
	if n := len(keyPairIds(stack)); n != 2 {
		t.Errorf("stack has %d KeyPair resources, want 2", n)
	}
}

// 缓存按栈隔离：另一个栈拿到的必须是它自己的 KeyPair。
func TestKeyPairCacheIsPerStack(t *testing.T) {
	partition.DefaultRegion = "eu-central-1"
	s1, s2 := newTestStack("kp-s1"), newTestStack("kp-s2")
	for _, kn := range []string{"", "named"} {
		k1 := ResolveKeyPair(s1, kn, "", "linux")
		k2 := ResolveKeyPair(s2, kn, "", "linux")
		if k1 == k2 {
			t.Errorf("keyName %q: second stack got the first stack's KeyPair", kn)
		}
		if len(keyPairIds(s2)) == 0 {
			t.Errorf("keyName %q: no KeyPair created in the second stack", kn)
		}
	}
}

// existingKeyName：引用已有 key，不创建 KeyPair 资源，名称原样使用，且优先于 keyName。
func TestExistingKeyNameImportsWithoutCreating(t *testing.T) {
	partition.DefaultRegion = "eu-central-1"
	stack := newTestStack("kp-existing")
	kp := ResolveKeyPair(stack, "ignored", "my-existing-key", "linux")
	if n := len(keyPairIds(stack)); n != 0 {
		t.Fatalf("existingKeyName created %d KeyPair resources, want 0", n)
	}
	if got := *kp.KeyPairName(); got != "my-existing-key" {
		t.Errorf("KeyPairName = %q, want my-existing-key (used as is, no -linux-<region> suffix)", got)
	}
	if again := ResolveKeyPair(stack, "", "my-existing-key", "linux"); again != kp {
		t.Error("the same existing key must be imported once per stack")
	}
}

// 显式 keyName：名称与逻辑 ID 与改动前完全一致（<keyName>-<os>-<region>）。
func TestNamedKeyPairUnchanged(t *testing.T) {
	partition.DefaultRegion = "eu-central-1"
	stack := newTestStack("kp-named")
	ResolveKeyPair(stack, "aws-infra-forge", "", "ubuntu")
	want := fmt.Sprintf("KeyPair-%s", types.HashString("aws-infra-forge-linux-eu-central-1"))
	if ids := keyPairIds(stack); len(ids) != 1 || ids[0] != want {
		t.Errorf("named KeyPair ids = %v, want [%s]", ids, want)
	}
}

// key 选择以实例为准：实例写了 keyName 或 existingKeyName 任一个，就整体替换 defaults。
func TestMergeKeyChoice(t *testing.T) {
	cases := []struct {
		name               string
		defKey, defExist   string
		instKey, instExist string
		wantKey, wantExist string
	}{
		{"inherit both", "team", "shared", "", "", "team", "shared"},
		{"instance keyName opts out of reuse", "", "shared", "mine", "", "mine", ""},
		{"instance existing overrides defaults existing", "", "shared", "", "other", "", "other"},
		{"instance existing overrides defaults keyName", "team", "", "", "ext", "team", "ext"},
		{"instance both", "team", "shared", "mine", "ext", "mine", "ext"},
		{"nothing set", "", "", "", "", "", ""},
	}
	for _, c := range cases {
		k, e := MergeKeyChoice(c.defKey, c.defExist, c.instKey, c.instExist)
		if k != c.wantKey || e != c.wantExist {
			t.Errorf("%s: got (keyName=%q, existingKeyName=%q), want (%q, %q)", c.name, k, e, c.wantKey, c.wantExist)
		}
	}
}
