# InfraForge - AWS 基础设施即配置框架

[English](README.md) | [中文](README.zh-CN.md)

InfraForge 是一个创新的基础设施即配置（IaC）框架，彻底改变了组织部署和管理 AWS 资源的方式。该企业级解决方案基于 AWS CDK 和 Go 构建，通过其模块化的"forge"组件系统将复杂的云架构转换为简单的 JSON 配置。

## 项目概述

InfraForge 允许您使用配置驱动的方法定义、部署和管理复杂的 AWS 基础设施。该框架抽象了 AWS CloudFormation 和 CDK 的复杂性，为常见的基础设施模式提供了更高级的接口。

该系统被设计为一个支持任何 AWS 服务和解决方案的综合平台，通过其模块化架构允许持续优化和增强。InfraForge 通过实现快速部署、成本降低和运营简化来提供显著的商业价值。

## 架构

![InfraForge 架构](docs/architecture.svg)

InfraForge 架构由四个关键组件组成：

- **🤖 Amazon Q CLI：** 自然语言理解和意图处理
- **🧠 MCP 服务器：** 自学习解决方案发现和智能指导生成
- **⚙️ InfraForge 引擎：** 模块化部署编排和依赖管理
- **📋 解决方案模板：** 配置驱动的基础设施模式和最佳实践

### 主要特点

- **模块化架构：** 基础设施组件被组织为可以组合在一起的"forges"
- **配置驱动：** 通过 JSON 配置文件定义基础设施
- **多资源支持：** 支持各种 AWS 服务，包括 DS、EC2、ECS、EKS、EFS、FSx Lustre 等
- **跨堆栈引用：** 资源可以相互引用和依赖
- **灵活的部署选项：** 部署整个堆栈或单个组件
- **Amazon Q 集成：** 可选的 MCP 服务器，用于对话式基础设施管理

## 项目结构

```
InfraForge/
├── cmd/                  # 命令行界面代码
│   └── infraforge/       # 主要 CLI 应用程序和可执行文件
├── configs/              # 解决方案特定的配置文件
│   ├── batch/            # AWS Batch 解决方案
│   ├── bench/            # 基准测试解决方案
│   ├── directoryservice/ # 目录服务解决方案
│   ├── ec2/              # EC2 解决方案
│   ├── ecs/              # ECS 解决方案
│   ├── eks/              # EKS 解决方案
│   ├── enclave/          # Enclave 解决方案
│   ├── hyperpod/         # SageMaker HyperPod 解决方案
│   ├── kafka/            # Kafka 解决方案
│   ├── kudu/             # Kudu 解决方案
│   ├── kubernetes/       # Kubernetes 解决方案
│   ├── netbench/         # 网络基准测试解决方案
│   ├── parallelcluster/  # AWS ParallelCluster 解决方案
│   ├── rds/              # RDS 解决方案
│   ├── redroid/          # Redroid 解决方案
│   └── web3/             # Web3 解决方案
├── core/                 # 核心框架功能
├── forges/               # 基础设施组件实现
│   ├── aws/              # AWS 特定的 forge 实现
│   │   ├── batch/        # AWS Batch forges
│   │   ├── ds/           # 目录服务 forges
│   │   ├── ec2/          # EC2 实例 forges
│   │   ├── ecs/          # ECS 集群和服务 forges
│   │   ├── eks/          # EKS 集群 forges
│   │   ├── hyperpod/     # SageMaker HyperPod forges
│   │   ├── iam/          # IAM 角色和策略 forges
│   │   ├── lambda/       # Lambda 函数 forges
│   │   ├── parallelcluster/ # AWS ParallelCluster forges
│   │   ├── rds/          # RDS 数据库 forges
│   │   ├── storage/      # 存储相关 forges（EFS、FSx）
│   │   └── vpc/          # VPC 和网络 forges
│   ├── desktop/          # 桌面环境 forges
│   ├── kubernetes/       # Kubernetes 相关 forges
│   └── monitoring/       # 监控和可观测性 forges
├── registry/             # Forge 注册表和管理
├── scripts/              # 用户数据脚本和模板
├── tools/                # 实用工具和脚本
├── docs/                 # 文档
├── examples/             # 示例配置和用法
└── tests/                # 测试用例和测试实用程序
```

## 配置

InfraForge 使用 JSON 配置文件来定义基础设施。主要配置文件是 `config.json`，它定义了：

- 全局设置，如堆栈名称
- 要部署的已启用 forges
- 不同 forge 类型的资源配置

特定解决方案的配置存储在 `configs/` 目录中，命名约定为 `config_<solution>.json`。要使用特定的解决方案配置，请在部署前将其复制到 `cmd/infraforge/config.json`。

配置结构示例：

```json
{
    "global": {
        "stackName": "aws-infra-forge",
        "dualStack": true
    },
    "enabledForges": [
        "efs1",
        "ecs1",
        "ds1",
        "windows2022",
        "ubuntu2204",
        "al2023"
    ],
    "forges": {
        "vpc": { ... },
        "ds":  { ... },
        "efs": { ... },
        "lustre": { ... },
        "ecs": { ... },
        "eks": { ... },
        "ec2": { ... }
    }
}
```

### 把堆栈绑定到账号与区域

复用已有资源需要在合成期做一次 context 查询 —— 目前是 `vpc` forge 的 `vpcId` 字段
（复用已有 VPC）。只有当堆栈绑定到确切的账号与区域时，CDK 才能完成这类查询。

走 `cdk deploy` / `cdk synth` 时这是自动的：CDK CLI 会提供 `CDK_DEFAULT_ACCOUNT` 与
`CDK_DEFAULT_REGION`，InfraForge 在需要查询时自动绑定。若希望把取值固定在配置里，
或者不经 CDK CLI 直接运行 `infraforge` 二进制，就显式写上：

```json
{
    "global": {
        "stackName": "aws-infra-forge",
        "accountId": "123456789012",
        "region": "us-east-1"
    }
}
```

两个字段都是可选的。不写则堆栈保持 environment-agnostic —— 这也是现有配置合成出的
模板逐字节不变的原因：一旦绑定，CDK 会把 `AWS::AccountId` 与 `AWS::Region` 伪参数
解析成字面量，部署后的取值并没有变化，但 `cdk diff` 会把这个替换在每个涉及的资源上
都报一遍。

### 复用已有的 FSx for Lustre 文件系统

在 `lustre` 实例上写 `fileSystemId`，即挂载已有文件系统而不是新建：

```json
"lustre": {
    "defaults": { "type": "LUSTRE", "security": "isolated", "subnet": "isolated" },
    "instances": [
        { "id": "fsx", "fileSystemId": "fs-0123456789abcdef0" }
    ]
}
```

只需要这个 ID。DNS 名、Lustre 挂载名与存储容量都在合成期通过
`fsx:DescribeFileSystems` 查出 —— 挂载名由 FSx 生成（形如 `sf3mfbmv`），无法从文件
系统 ID 推导，而挂载又必须用它，所以向 AWS 查实而不是让人手抄。`dnsName`、
`mountName`、`storageCapacityGiB` 仍可显式填写，填了就完全跳过查询；用于本账号查不到
的文件系统，例如从其他账号共享过来的。

写了 `fileSystemId` 时，新建参数（`deploymentType`、`storageType`、
`storageCapacityGiB`、`perUnitStorageThroughput`、`removalPolicy` 等）都不适用，会被
忽略。若查询失败且没有显式提供这些值，合成会报错终止，而不是产出一个永远挂不上的卷。

新建文件系统时，`deploymentType`、`storageType`、`dataCompressionType`、`removalPolicy`、
`fileSystemVersion` 写了不认识的值会报错。以前这些值会静默回落到默认值 —— `removalPolicy`
的默认是 DESTROY，把 `retain` 拼错就会在删栈时连数据一起删掉。早先出货配置里的拼写错误
`destory` 仍按 `destroy` 接受，并给出提示。

### 工作目录

请在 `cmd/infraforge` 目录下运行 `infraforge`（以及 `bootstrap.sh` / `deploy.sh` /
`destroy.sh`）。除了 `config.json`，有些 forge 还会按相对路径读取同目录下的文件：`ec2`、`batch`、
`ecs` 读 `userdata.sh`（Windows 实例读 `userdata.ps1`）；`hyperpod` 在 `useDefaultLifecycle: true` 时会把
`on_create.sh` 上传为集群的 lifecycle 脚本。这些文件都随发布包放在 `cmd/infraforge/`
下。HyperPod 要么在这个目录下运行，要么把 `useDefaultLifecycle` 设为 `false`，再用
`onCreateScript` / `sourceS3Uri` 指向你放在 S3 上的脚本。

### IAM 策略

配置里所有的策略列表 —— `policies`（ec2、ecs、parallelcluster）、`instanceRolePolicies` /
`serviceRolePolicies` / `jobRolePolicies`（batch）、`taskRolePolicies`（ecs）、
`executionRolePolicies`（ecs、hyperpod）—— 都用逗号分隔，每一项可以是：

- **AWS 托管策略名**，例如 `AmazonSSMManagedInstanceCore`、
  `service-role/AmazonEC2ContainerServiceforEC2Role`；
- **完整的策略 ARN**，用于客户托管策略（按最小权限自建），例如
  `arn:aws:iam::123456789012:policy/fluka-data-bucket-rw`。AWS 托管策略的完整 ARN 也接受。

```json
"policies": "AmazonSSMManagedInstanceCore,arn:aws:iam::123456789012:policy/fluka-data-bucket-rw"
```

ARN 的分区必须和部署区域一致，中国区要写 `arn:aws-cn:`。ARN 格式不对、分区不符，或者
既不是名字也不是 ARN，合成都会报错并指出是哪个值，不会替你改写。客户托管策略必须写 ARN：
只写名字时一律当作 AWS 托管策略。

### SSH 密钥对

`ec2`、`eks`、`parallelcluster` 的实例按下面三种写法之一取得密钥对。同一个栈里取到
同一把 key 的实例共用它。

| 写法 | 密钥对 | 归属 |
|---|---|---|
| `existingKeyName` | 账号里已有的同名密钥对，名称原样使用 | 你自己 —— 栈不会创建，也不会删除它 |
| `keyName` | `<keyName>-<os>-<region>`，由栈创建 | 栈；同一账号、同一区域只能有一个栈用这个名字 |
| 都不写（ec2） | `<栈名>-<os>-<region>`，由栈创建 | 栈 |

都不写时，`eks` 保持原来的名称 `-<os>-<region>`，`parallelcluster` 默认 `keyName` 为 `pcluster`。
`keyName` 与 `existingKeyName` 是一个整体的选择：实例只要写了其中任一个，就整体替换
`defaults` 里的选择。所以 `defaults` 可以用 `existingKeyName` 统一复用一把 key，个别实例写
自己的 `keyName` 就改用栈创建的 key。同一层两个都写时，`existingKeyName` 优先。由栈创建的 key，私钥存放在 SSM Parameter Store，随栈
一起删除。是否复用由配置决定，而不是去 AWS 查这个名字在不在：那样的话，栈第二次部署时会
查到自己第一次建的 key，把它从模板里去掉，CloudFormation 随即删除这把 key。

升级提示：以前 `ec2` 实例不写 `keyName` 时，密钥对的逻辑 ID 每次合成都可能不同，更新这类
栈会报 "AWS::EC2::KeyPair … already exists"。现在逻辑 ID 已经固定。按旧版部署的这类栈，
升级后的第一次更新还会再变一次逻辑 ID、再撞一次这个错误；key 的名称本身不变。

### ParallelCluster：计算队列所在的可用区

`azIndex` 决定头节点的 AZ；`computeAzIndex`（CPU 队列组）与 `gpuComputeAzIndex`（GPU
队列组）决定计算队列的 AZ。之所以分开，是因为 ParallelCluster 不允许在集群建好后再改
头节点子网，而队列子网可以通过更新调整 —— 以后要把计算节点挪到别的 AZ，只改
`computeAzIndex` 即可。

```json
"computeNodeType": "c6i.16xlarge,m6i.16xlarge;c6i.xlarge,m6i.xlarge",
"computeAzIndex":  "1;1,2"
```

写法与 `computeNodeType` 一致：用 `;` 分组，组内用 `,` 列出 AZ 编号（从 1 开始）。上例
第 1 组在 AZ1，第 2 组在 AZ1 和 AZ2。组数比值多时沿用最后一组，所以 `"1"` 表示所有组都在
AZ1。对每一组：

- `0` 或不写 → 跨所有 AZ。这是默认值，也正是加入这个字段之前队列的放法，所以已有配置的
  队列子网不会变。
- 列出的 AZ → 用这些 AZ，并保留先后顺序（`prioritized` 类分配策略按这个顺序给子网排
  优先级）。
- 该组的 spot 队列与按需队列使用同一组子网。
- 该组开了放置组时，队列一定是单 AZ：列多个 AZ 报错，`0` 或不写按跟随 `azIndex` 处理；
  未写 `computeAzIndex` 时仍会读取旧的 `pgAzIndex` / `gpuPgAzIndex`（逗号逐组取值）。两者
  都写了非零值且不相等时报错。
- 该组开了 EFA 时，列多个 AZ 报错 —— ParallelCluster 不支持 EFA 跨可用区。
- 不是非负数字、`0` 与 AZ 编号混写、或两个 AZ 落到同一个子网，都会报错，而不是静默回落。

### ParallelCluster：队列规模与其他参数

- `minSize` / `maxSize`（以及 `gpuMinSize` / `gpuMaxSize`）作用在**每个计算资源**上，而不是
  整个队列。有 N 个实例类型的组会生成 N + 1 个计算资源（一个混合的 `auto` 加每种类型各一个），
  所以一个队列最多可以扩到 (N + 1) × `maxSize` 个节点。`minSize` 只加在 `auto` 上。
- spot 队列的 `MinCount` 固定为 0；`MaxCount` 取 `spotMaxSize` / `gpuSpotMaxSize`，不写或为
  0 时沿用 `maxSize` / `gpuMaxSize`。
- `disableCpuSpotQueue`、`disableGpuSpotQueue`、`enableEfa`、`gpuEnableEfa`、
  `placementGroupEnabled`、`gpuPlacementGroupEnabled` 每组一个值、逗号分隔，每个值必须是
  `true` 或 `false`，其他写法都会报错（以前除了 `true` 以外的任何值都会被静默当成 `false`）。
- 不写 `version` 时默认 3.16.3。
- `configs/parallelcluster` 的 `defaults` 段列出了全部支持的参数并填了默认值，任何一项都可以
  直接复制到某个 instance 里修改。

## 支持的 Forge 类型

InfraForge 目前支持以下 forge 类型：

- **VPC：** 具有公共、私有和隔离子网的网络基础设施
- **EC2：** 具有各种操作系统选项的虚拟机（Amazon Linux、Ubuntu、Windows、CentOS）
- **ECS：** 具有 Fargate 和 EC2 启动类型的容器编排
- **EKS：** 托管 Kubernetes 集群，支持 Karpenter
- **AWS Batch：** 托管批处理计算服务
- **AWS ParallelCluster：** HPC 集群管理
- **SageMaker HyperPod：** 分布式机器学习训练
- **RDS：** 托管关系数据库服务
- **EFS：** 用于共享存储的弹性文件系统
- **FSx Lustre：** 用于计算工作负载的高性能文件系统
- **Lambda：** 无服务器函数
- **IAM：** 身份和访问管理资源
- **Directory Service：** 托管 Microsoft Active Directory

## 入门指南

### 先决条件

- Go 1.23 或更高版本
- AWS CDK CLI
- 配置了适当凭证的 AWS CLI
- Node.js（CDK 所需）

### 安装

1. 克隆仓库：
   ```
   git clone https://github.com/awslabs/InfraForge.git
   cd InfraForge
   ```

2. 安装依赖项：
   ```
   go mod download
   ```

3. 构建应用程序：
   ```
   cd cmd/infraforge
   go build
   ```

### 使用方法

1. 从 `configs/` 目录中选择一个解决方案配置：
   ```
   # 例如，使用 ParallelCluster 解决方案：
   cp configs/parallelcluster/config_parallelcluster.json cmd/infraforge/config.json
   
   # 或者使用基准测试解决方案：
   cp configs/bench/config_bench.json cmd/infraforge/config.json
   ```

2. 运行引导脚本：
   ```
   ./bootstrap.sh
   ```

3. 部署您的基础设施：
   ```
   cd cmd/infraforge
   ./deploy.sh
   ```

4. 销毁基础设施：
   ```
   ./destroy.sh
   ```

## Amazon Q 集成（可选）

使用 Amazon Q 进行对话式基础设施管理：

1. 构建 MCP 服务器：
   ```bash
   cd tools/mcp/
   go build
   sudo cp infraforge_mcp_server /usr/local/bin/
   sudo chmod +x /usr/local/bin/infraforge_mcp_server
   ```

2. 将 MCP 服务器添加到 Q CLI：
   ```bash
   q mcp add --force --name infraforge --command infraforge_mcp_server --timeout 7200000
   ```

3. 准备工作目录：
   ```bash
   cd cmd/infraforge
   cp -r ../../configs .
   ```

4. 启动带有 InfraForge 工具的 Amazon Q Chat：
   ```bash
   q chat --trust-tools=fs_read,@infraforge/getDeploymentStatus,@infraforge/getStackOutputs,@infraforge/getOperationManual,@infraforge/listTemplates
   ```

4. 使用对话命令：
   ```
   > 列出可用模板
   > 部署 ParallelCluster 集群
   > 检查部署状态
   ```

详细使用方法请参见[用户指南](docs/user-guide.md)。

## 管理解决方案配置

InfraForge 支持在 `configs/` 目录中按类别组织的多个解决方案配置：

- `batch/`：AWS Batch 解决方案
- `bench/`：基准测试解决方案
- `directoryservice/`：目录服务解决方案
- `ec2/`：EC2 解决方案
- `ecs/`：ECS 解决方案
- `eks/`：EKS 解决方案
- `enclave/`：Enclave 解决方案
- `hyperpod/`：SageMaker HyperPod 解决方案
- `kafka/`：Kafka 解决方案
- `kudu/`：Kudu 解决方案
- `kubernetes/`：Kubernetes 解决方案
- `netbench/`：网络基准测试解决方案
- `parallelcluster/`：AWS ParallelCluster 解决方案
- `rds/`：RDS 解决方案
- `redroid/`：Redroid 解决方案
- `web3/`：Web3 解决方案

创建新解决方案：
1. 在 `configs/` 中确定适当的类别目录或创建一个新目录
2. 创建一个名为 `config_<solution>.json` 的新配置文件
3. 复制并修改现有配置或从头开始
4. 要部署，请将您的解决方案配置复制到 `cmd/infraforge/config.json`

## 有用的命令

- `cdk deploy`：将堆栈部署到您的默认 AWS 账户/区域
- `cdk diff`：比较已部署的堆栈与当前状态
- `cdk synth`：生成合成的 CloudFormation 模板
- `go test`：运行单元测试
- `cdk --app ./infraforge deploy`：使用 InfraForge CDK 应用程序部署

## 贡献

欢迎贡献！请随时提交拉取请求。

## 许可证

该项目根据 [Apache License 2.0](LICENSE) 许可 - 有关详细信息，请参阅 LICENSE 文件。
