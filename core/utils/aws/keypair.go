// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"fmt"
	"sync"

	"github.com/awslabs/InfraForge/core/partition"
	"github.com/awslabs/InfraForge/core/utils/types"
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsec2"
	"github.com/aws/jsii-runtime-go"
)

// 单例缓存，确保同一个栈里相同的 KeyPair 只创建一次。键里带上栈的路径，
// 同一进程里合成多个栈（例如测试）时不会把一个栈的 KeyPair 返回给另一个栈。
var keyPairCache = make(map[string]awsec2.IKeyPair)
var keyPairMutex = sync.Mutex{}

// stackDefaultKeyMarker 是 keyName 为空时参与逻辑 ID 计算的固定字符串。
//
// 不能用 *awscdk.Aws_STACK_NAME() 本身：它不是栈名，而是形如
// ${Token[AWS.StackName.N]} 的占位串，N 是 CDK 的全局 token 计数，随合成过程中
// 之前创建了多少个 token 而变 —— 同一份配置连跑两次都可能不同。逻辑 ID 一变而
// KeyName 不变，CloudFormation 就要「新建同名 KeyPair 再删旧的」，部署前校验即报
// "already exists"。这里用 CloudFormation 伪参数的字面写法，用户写的 keyName
// 不会含有 "${"，因此不会与之撞车。
const stackDefaultKeyMarker = "${AWS::StackName}"

func normalizeKeyOsType(osType string) string {
	if osType != "windows" {
		return "linux"
	}
	return osType
}

// MergeKeyChoice 合并 defaults 与实例的 key 选择（keyName + existingKeyName 作为一个整体）。
//
// 实例只要写了其中任何一个，就整体替换 defaults 的选择；都没写才沿用 defaults。
// 这样 defaults 统一 existingKeyName 复用一把 key 时，个别实例写自己的 keyName 就能
// 改用栈创建的 key —— 若按字段逐个继承，defaults 的 existingKeyName 会留下来，并因为
// 它优先于 keyName 而把实例的 keyName 盖掉。
func MergeKeyChoice(defKeyName, defExisting, instKeyName, instExisting string) (keyName, existingKeyName string) {
	if instKeyName != "" || instExisting != "" {
		if instKeyName == "" {
			instKeyName = defKeyName // 只写了 existingKeyName 时 keyName 不起作用，保留无妨
		}
		return instKeyName, instExisting
	}
	return defKeyName, defExisting
}

// ResolveKeyPair 是各 forge 取得 KeyPair 的入口，三种写法三种语义：
//
//   - existingKeyName 非空：引用账号里已有的 key，栈不创建、也不会删除它，私钥由使用者
//     自己保管。名称原样使用（不加 -linux-<region> 后缀）。优先于 keyName。
//   - keyName 非空：栈创建并拥有 <keyName>-<os>-<region>（与原来一致）。同一账号、同一
//     区域里只能有一个栈用这个名字。
//   - 都为空：栈创建并拥有 <栈名>-<os>-<region>，逻辑 ID 稳定。
//
// 同一个栈里取值相同的实例共用同一个 KeyPair。
//
// 是否复用由配置决定，而不是去 AWS 查「这个名字在不在」：那样做时，栈第二次部署会
// 查到自己第一次创建的 key，转而「引用」，KeyPair 资源从模板里消失，CloudFormation
// 随即删除这把 key 和 SSM 里的私钥。
func ResolveKeyPair(stack awscdk.Stack, keyName, existingKeyName, osType string) awsec2.IKeyPair {
	if existingKeyName != "" {
		return importKeyPair(stack, existingKeyName)
	}
	if keyName != "" {
		return CreateOrGetKeyPair(stack, keyName, osType)
	}
	return createStackKeyPair(stack, osType)
}

func importKeyPair(stack awscdk.Stack, name string) awsec2.IKeyPair {
	cacheKey := fmt.Sprintf("%s|existing|%s", *stack.Node().Path(), name)

	keyPairMutex.Lock()
	defer keyPairMutex.Unlock()

	if cached, ok := keyPairCache[cacheKey]; ok {
		return cached
	}
	kp := awsec2.KeyPair_FromKeyPairName(stack, jsii.String("ExistingKeyPair-"+types.HashString(name)), jsii.String(name))
	keyPairCache[cacheKey] = kp
	return kp
}

func createStackKeyPair(stack awscdk.Stack, osType string) awsec2.IKeyPair {
	region := partition.DefaultRegion
	osType = normalizeKeyOsType(osType)

	cacheKey := fmt.Sprintf("%s|stack|%s-%s", *stack.Node().Path(), osType, region)

	keyPairMutex.Lock()
	defer keyPairMutex.Unlock()

	if cached, ok := keyPairCache[cacheKey]; ok {
		return cached
	}

	constructId := fmt.Sprintf("KeyPair-%s", types.HashString(fmt.Sprintf("%s-%s-%s", stackDefaultKeyMarker, osType, region)))
	// 名称里的栈名仍用 token，模板里解析为 {"Fn::Join": [..., {"Ref": "AWS::StackName"}, ...]}，
	// 与改动前完全相同 —— 已有栈的 KeyPair 名称不变。
	name := fmt.Sprintf("%s-%s-%s", *awscdk.Aws_STACK_NAME(), osType, region)

	kp := newKeyPair(stack, constructId, name, osType)
	keyPairCache[cacheKey] = kp
	return kp
}

func newKeyPair(stack awscdk.Stack, constructId, name, osType string) awsec2.IKeyPair {
	if osType == "windows" {
		return awsec2.NewKeyPair(stack, jsii.String(constructId), &awsec2.KeyPairProps{
			KeyPairName: jsii.String(name),
			Type:        awsec2.KeyPairType_RSA,
		})
	}
	return awsec2.NewKeyPair(stack, jsii.String(constructId), &awsec2.KeyPairProps{
		KeyPairName: jsii.String(name),
		Type:        awsec2.KeyPairType_ED25519,
		Format:      awsec2.KeyPairFormat_PEM,
	})
}

// CreateOrGetKeyPair 创建（或从缓存取出）名为 <keyName>-<os>-<region> 的 KeyPair。
// keyName 必须是字面值；为空时请用 ResolveKeyPair。
func CreateOrGetKeyPair(stack awscdk.Stack, keyName, osType string) awsec2.IKeyPair {
	region := partition.DefaultRegion
	osType = normalizeKeyOsType(osType)

	keyNameWithRegion := fmt.Sprintf("%s-%s-%s", keyName, osType, region)
	cacheKey := fmt.Sprintf("%s|%s", *stack.Node().Path(), keyNameWithRegion)

	keyPairMutex.Lock()
	defer keyPairMutex.Unlock()

	if cached, ok := keyPairCache[cacheKey]; ok {
		return cached
	}

	constructId := fmt.Sprintf("KeyPair-%s", types.HashString(keyNameWithRegion))
	kp := newKeyPair(stack, constructId, keyNameWithRegion, osType)
	keyPairCache[cacheKey] = kp
	return kp
}
