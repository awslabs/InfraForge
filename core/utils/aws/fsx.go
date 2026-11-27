// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/fsx"
	"github.com/aws/aws-sdk-go-v2/service/fsx/types"
)

// LustreFileSystemInfo 描述一个已存在的 FSx for Lustre 文件系统。
//
// 为什么需要查：复用已有文件系统走 CDK 的
// LustreFileSystem_FromLustreFileSystemAttributes，它只接受 dnsName /
// fileSystemId / securityGroup，返回的 IFileSystem 接口也只有 FileSystemId()。
// 但挂载还需要 MountName（FSx 创建时随机生成，例如 "sf3mfbmv"，无法从文件系统 ID
// 推导），下游 forges/aws/eks/storage_drivers.go 建 PersistentVolume 必须用它。
// 所以这些值只能向 AWS 查，而不是让使用者手抄 —— 抄错会得到一个能创建、但挂不上的卷。
type LustreFileSystemInfo struct {
	FileSystemId       string
	DnsName            string
	MountName          string
	StorageCapacityGiB int
	VpcId              string
	SubnetIds          []string
	Lifecycle          string
}

// DescribeLustreFileSystem 查询一个已存在的 FSx for Lustre 文件系统。
//
// 合成期调用 AWS API 是这个项目既有的做法（AMI 解析、可用区查询、Secrets Manager
// 口令复用都是如此），不是本函数新引入的依赖。需要 fsx:DescribeFileSystems 权限。
//
// 任何一步失败都返回 error，由调用方决定如何处理；刻意不在这里回落到默认值 ——
// 猜出来的 MountName 会合成一个看起来正常、实际挂不上的卷，比直接报错更难排查。
func DescribeLustreFileSystem(fileSystemId string) (*LustreFileSystemInfo, error) {
	if fileSystemId == "" {
		return nil, fmt.Errorf("file system ID is empty")
	}

	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	client := fsx.NewFromConfig(cfg)

	output, err := client.DescribeFileSystems(context.TODO(), &fsx.DescribeFileSystemsInput{
		FileSystemIds: []string{fileSystemId},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to describe FSx file system %s: %w", fileSystemId, err)
	}

	if len(output.FileSystems) == 0 {
		return nil, fmt.Errorf("FSx file system %s not found", fileSystemId)
	}

	fileSystem := output.FileSystems[0]

	// 只有 Lustre 才有 MountName，并且 FSx 的其他类型（Windows、ONTAP、OpenZFS）
	// 挂载方式完全不同，把它们当 Lustre 用会在部署后才暴露。
	if fileSystem.FileSystemType != types.FileSystemTypeLustre {
		return nil, fmt.Errorf("FSx file system %s is of type %s, not LUSTRE",
			fileSystemId, fileSystem.FileSystemType)
	}

	if fileSystem.LustreConfiguration == nil || fileSystem.LustreConfiguration.MountName == nil {
		return nil, fmt.Errorf("FSx file system %s has no Lustre mount name", fileSystemId)
	}

	info := &LustreFileSystemInfo{
		FileSystemId: fileSystemId,
		MountName:    *fileSystem.LustreConfiguration.MountName,
		Lifecycle:    string(fileSystem.Lifecycle),
	}

	if fileSystem.DNSName != nil {
		info.DnsName = *fileSystem.DNSName
	}
	if fileSystem.StorageCapacity != nil {
		info.StorageCapacityGiB = int(*fileSystem.StorageCapacity)
	}
	if fileSystem.VpcId != nil {
		info.VpcId = *fileSystem.VpcId
	}
	info.SubnetIds = fileSystem.SubnetIds

	return info, nil
}
