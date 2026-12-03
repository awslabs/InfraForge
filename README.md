# InfraForge - AWS Infrastructure as Configuration Framework

[English](README.md) | [中文](README.zh-CN.md)

InfraForge is an innovative Infrastructure as Configuration (IaC) framework that revolutionizes how organizations deploy and manage AWS resources. Built with AWS CDK and Go, this enterprise-grade solution transforms complex cloud architectures into simple JSON configurations through its modular "forge" component system.

## Project Overview

InfraForge allows you to define, deploy, and manage complex AWS infrastructure using a configuration-driven approach. The framework abstracts away the complexity of AWS CloudFormation and CDK, providing a higher-level interface for common infrastructure patterns.

The system is designed as a comprehensive platform that supports any AWS service and solution, allowing continuous optimization and enhancement through its modular architecture. InfraForge delivers significant business value by enabling rapid deployment, cost reduction, and operational simplification.

## Architecture

![InfraForge Architecture](docs/architecture.svg)

The InfraForge architecture consists of four key components:

- **🤖 Amazon Q CLI:** Natural language understanding and intent processing
- **🧠 MCP Server:** Self-learning solution discovery and intelligent guidance generation
- **⚙️ InfraForge Engine:** Modular deployment orchestration and dependency management
- **📋 Solution Templates:** Configuration-driven infrastructure patterns and best practices

### Key Features

- **Modular Architecture:** Infrastructure components are organized as "forges" that can be composed together
- **Configuration-Driven:** Infrastructure defined through JSON configuration files
- **Multi-Resource Support:** Supports various AWS services including DS, EC2, ECS, EKS, EFS, FSx Lustre, and more
- **Cross-Stack References:** Resources can reference and depend on each other
- **Flexible Deployment Options:** Deploy entire stacks or individual components
- **Amazon Q Integration:** Optional MCP server for conversational infrastructure management

## Project Structure

```
InfraForge/
├── cmd/                  # Command-line interface code
│   └── infraforge/       # Main CLI application and executable
├── configs/              # Solution-specific configuration files
│   ├── batch/            # AWS Batch solutions
│   ├── bench/            # Benchmarking solutions
│   ├── directoryservice/ # Directory Service solutions
│   ├── ec2/              # EC2 solutions
│   ├── ecs/              # ECS solutions
│   ├── eks/              # EKS solutions
│   ├── enclave/          # Enclave solutions
│   ├── hyperpod/         # SageMaker HyperPod solutions
│   ├── kafka/            # Kafka solutions
│   ├── kudu/             # Kudu solutions
│   ├── kubernetes/       # Kubernetes solutions
│   ├── netbench/         # Network benchmarking solutions
│   ├── parallelcluster/  # AWS ParallelCluster solutions
│   ├── rds/              # RDS solutions
│   ├── redroid/          # Redroid solutions
│   └── web3/             # Web3 solutions
├── core/                 # Core framework functionality
├── forges/               # Infrastructure component implementations
│   ├── aws/              # AWS-specific forge implementations
│   │   ├── batch/        # AWS Batch forges
│   │   ├── ds/           # Directory Service forges
│   │   ├── ec2/          # EC2 instance forges
│   │   ├── ecs/          # ECS cluster and service forges
│   │   ├── eks/          # EKS cluster forges
│   │   ├── hyperpod/     # SageMaker HyperPod forges
│   │   ├── iam/          # IAM role and policy forges
│   │   ├── lambda/       # Lambda function forges
│   │   ├── parallelcluster/ # AWS ParallelCluster forges
│   │   ├── rds/          # RDS database forges
│   │   ├── storage/      # Storage-related forges (EFS, FSx)
│   │   └── vpc/          # VPC and networking forges
│   ├── desktop/          # Desktop environment forges
│   ├── kubernetes/       # Kubernetes-related forges
│   └── monitoring/       # Monitoring and observability forges
├── registry/             # Forge registry and management
├── scripts/              # User data scripts and templates
├── tools/                # Utility tools and scripts
├── docs/                 # Documentation
├── examples/             # Example configurations and usage
└── tests/                # Test cases and test utilities
```

## Configuration

InfraForge uses JSON configuration files to define infrastructure. The main configuration file is `config.json`, which defines:

- Global settings like stack name
- Enabled forges to deploy
- Resource configurations for different forge types

Solution-specific configurations are stored in the `configs/` directory with naming convention `config_<solution>.json`. To use a specific solution configuration, copy it to `cmd/infraforge/config.json` before deployment.

Example configuration structure:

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

### Binding the stack to an account and region

Reusing an existing resource requires a synth-time context lookup — currently the
`vpcId` field of the `vpc` forge, which reuses an existing VPC. CDK can only perform
such a lookup when the stack is bound to a concrete account and region.

Under `cdk deploy` / `cdk synth` this is automatic: the CDK CLI supplies
`CDK_DEFAULT_ACCOUNT` and `CDK_DEFAULT_REGION`, and InfraForge binds the stack as soon
as a lookup is needed. Set the values explicitly when you want them pinned in the
configuration, or when running the `infraforge` binary without the CDK CLI:

```json
{
    "global": {
        "stackName": "aws-infra-forge",
        "accountId": "123456789012",
        "region": "us-east-1"
    }
}
```

Both fields are optional. Leaving them out keeps the stack environment-agnostic, which
is why existing configurations synthesize byte-for-byte identical templates — binding
makes CDK resolve the `AWS::AccountId` and `AWS::Region` pseudo-parameters into literals,
and while the deployed values are unchanged, `cdk diff` would otherwise report the
substitution across every affected resource.

### Reusing an existing FSx for Lustre file system

Set `fileSystemId` on a `lustre` instance to mount an existing file system instead of
creating one:

```json
"lustre": {
    "defaults": { "type": "LUSTRE", "security": "isolated", "subnet": "isolated" },
    "instances": [
        { "id": "fsx", "fileSystemId": "fs-0123456789abcdef0" }
    ]
}
```

The ID is all that is needed. The DNS name, the Lustre mount name and the storage
capacity are looked up through `fsx:DescribeFileSystems` during synthesis — the mount
name is generated by FSx (something like `sf3mfbmv`), cannot be derived from the file
system ID, and is required to mount the volume, so it is read from AWS rather than
transcribed by hand. `dnsName`, `mountName` and `storageCapacityGiB` can still be set
explicitly, which skips the lookup entirely; use that for a file system this account
cannot describe, such as one shared from another account.

When `fileSystemId` is set, the creation parameters (`deploymentType`, `storageType`,
`storageCapacityGiB`, `perUnitStorageThroughput`, `removalPolicy`, …) do not apply and
are ignored. If the lookup fails and the values were not supplied, synthesis stops with
an error instead of emitting a volume that would never mount.

When creating a file system, an unrecognised `deploymentType`, `storageType`,
`dataCompressionType`, `removalPolicy` or `fileSystemVersion` is an error. Previously
such values silently fell back to defaults — for `removalPolicy` that default is DESTROY,
so a misspelt `retain` would delete the data with the stack. The misspelling `destory`,
which older shipped configs contained, is still accepted as `destroy` with a warning.

### Working directory

Run `infraforge` (and `bootstrap.sh` / `deploy.sh` / `destroy.sh`) from
`cmd/infraforge`. Besides `config.json`, some forges read files next to it by relative
path: `ec2`, `batch` and `ecs` read `userdata.sh` (`userdata.ps1` for Windows
instances), and `hyperpod` with
`useDefaultLifecycle: true` uploads `on_create.sh` as the cluster lifecycle script. All of
them ship in `cmd/infraforge/`. For HyperPod, either run from there or set
`useDefaultLifecycle: false` and point `onCreateScript` / `sourceS3Uri` at a script you
host in S3.

### IAM policies

Every policy list in the configuration — `policies` (ec2, ecs, parallelcluster),
`instanceRolePolicies` / `serviceRolePolicies` / `jobRolePolicies` (batch),
`taskRolePolicies` (ecs), `executionRolePolicies` (ecs, hyperpod) — is comma-separated, and
each entry is either:

- an **AWS managed policy name**, e.g. `AmazonSSMManagedInstanceCore` or
  `service-role/AmazonEC2ContainerServiceforEC2Role`; or
- a **full policy ARN**, for customer managed policies (least privilege), e.g.
  `arn:aws:iam::123456789012:policy/fluka-data-bucket-rw`. ARNs of AWS managed policies
  are accepted too.

```json
"policies": "AmazonSSMManagedInstanceCore,arn:aws:iam::123456789012:policy/fluka-data-bucket-rw"
```

The ARN's partition must match the region you deploy to — `arn:aws-cn:` in the China
regions. A malformed ARN, a partition mismatch or anything that is neither a name nor an
ARN stops synthesis with an error naming the value; it is not rewritten. Customer managed
policies must be given as ARNs: a bare name is always taken as an AWS managed policy.

### SSH key pairs

`ec2`, `eks` and `parallelcluster` instances get their key pair from one of three
settings. Instances in the same stack that resolve to the same key share it.

| Setting | Key pair | Owned by |
|---|---|---|
| `existingKeyName` | the existing key pair of that name, used as is | you — the stack never creates or deletes it |
| `keyName` | `<keyName>-<os>-<region>`, created by the stack | the stack; only one stack per account and region can use a given name |
| neither (ec2) | `<stack name>-<os>-<region>`, created by the stack | the stack |

With neither set, `eks` keeps its previous name `-<os>-<region>` and `parallelcluster`
defaults `keyName` to `pcluster`. `keyName` and `existingKeyName` are one choice: an
instance that sets either of them replaces the choice made in `defaults` as a whole. So
`defaults` can reuse one key with `existingKeyName` while a single instance sets its own
`keyName` and gets a stack-created key. Set at the same level, `existingKeyName` wins. For keys created by the stack the
private key is stored in SSM Parameter Store and is deleted with the stack. Reusing a key
is decided by the configuration, never by looking the name up in AWS: a stack that did
the latter would find its own key on the second deployment, drop it from the template
and have CloudFormation delete it.

Upgrading note: previously an `ec2` instance without `keyName` got a
key pair whose logical ID changed between syntheses, so updating such a stack could fail
with "AWS::EC2::KeyPair … already exists". The logical ID is now stable. A stack deployed
that way changes the logical ID once more on its first update after upgrading and hits
the same error that one time; the key name itself is unchanged.

### ParallelCluster: availability zone of the compute queues

`azIndex` places the head node; `computeAzIndex` (CPU queue groups) and
`gpuComputeAzIndex` (GPU queue groups) place the compute queues. They are separate
because ParallelCluster does not allow the head node subnet to change after the cluster
is created, while queue subnets can be changed by an update — to move compute nodes to
another AZ later, change only `computeAzIndex`.

```json
"computeNodeType": "c6i.16xlarge,m6i.16xlarge;c6i.xlarge,m6i.xlarge",
"computeAzIndex":  "1;1,2"
```

The syntax mirrors `computeNodeType`: groups are separated by `;`, and within a group
`,` lists AZ numbers (1-based). The example puts the first group in AZ1 and the second
in AZ1 and AZ2. The last group applies to any further groups, so `"1"` puts every group
in AZ1. For each group:

- `0` or not set → all AZs. This is the default, and it is exactly how queues were placed
  before the field existed, so existing configurations keep their queue subnets.
- listed AZs → those AZs, in the given order (the `prioritized` allocation strategies
  rank subnets by that order).
- the spot queue of a group uses the same subnets as its on-demand queue.
- with the placement group enabled for the group the queue is always single-AZ: listing
  several AZs is an error, `0` or not set follows `azIndex`, and the older `pgAzIndex` /
  `gpuPgAzIndex` (one value per group, comma-separated) is still honoured when
  `computeAzIndex` is not set. Setting both to different non-zero values is an error.
- with EFA enabled for the group, listing several AZs is an error — ParallelCluster does
  not support EFA across availability zones.
- anything that is not a non-negative number, `0` mixed with AZ numbers, or two AZs that
  resolve to the same subnet is an error rather than a silent fallback.

### ParallelCluster: queue sizes and other settings

- `minSize` / `maxSize` (and `gpuMinSize` / `gpuMaxSize`) apply to **each compute
  resource**, not to the queue as a whole. A group with N instance types gets N + 1
  compute resources (one mixed `auto` resource plus one per type), so a queue can grow to
  (N + 1) × `maxSize` nodes. `minSize` is applied to the `auto` resource only.
- Spot queues always have `MinCount` 0. Their `MaxCount` is `spotMaxSize` /
  `gpuSpotMaxSize`, falling back to `maxSize` / `gpuMaxSize` when unset or 0.
- `disableCpuSpotQueue`, `disableGpuSpotQueue`, `enableEfa`, `gpuEnableEfa`,
  `placementGroupEnabled` and `gpuPlacementGroupEnabled` take one value per group,
  comma-separated, and each value must be `true` or `false`; anything else is an error
  (previously any value other than `true` silently meant `false`).
- `version` defaults to 3.16.3 when not set.
- The `defaults` block of `configs/parallelcluster` lists every supported parameter, set
  to its default value, so any of them can be copied into an instance and changed there.

## Supported Forge Types

InfraForge currently supports the following forge types:

- **VPC:** Network infrastructure with public, private, and isolated subnets
- **EC2:** Virtual machines with various OS options (Amazon Linux, Ubuntu, Windows, CentOS)
- **ECS:** Container orchestration with Fargate and EC2 launch types
- **EKS:** Managed Kubernetes clusters with Karpenter support
- **AWS Batch:** Managed batch computing service
- **AWS ParallelCluster:** HPC cluster management
- **SageMaker HyperPod:** Distributed machine learning training
- **RDS:** Managed relational database service
- **EFS:** Elastic File System for shared storage
- **FSx Lustre:** High-performance file systems for compute workloads
- **Lambda:** Serverless functions
- **IAM:** Identity and access management resources
- **Directory Service:** Managed Microsoft Active Directory

## Getting Started

### Prerequisites

- Go 1.23 or later
- AWS CDK CLI
- AWS CLI configured with appropriate credentials
- Node.js (required by CDK)

### Installation

1. Clone the repository:
   ```
   git clone https://github.com/awslabs/InfraForge.git
   cd InfraForge
   ```

2. Install dependencies:
   ```
   go mod download
   ```

3. Build the application:
   ```
   cd cmd/infraforge
   go build
   ```

### Usage

1. Choose a solution configuration from the `configs/` directory:
   ```
   # For example, to use the ParallelCluster solution:
   cp configs/parallelcluster/config_parallelcluster.json cmd/infraforge/config.json
   
   # Or to use the benchmarking solution:
   cp configs/bench/config_sysbench.json cmd/infraforge/config.json
   ```

2. Run the bootstrap script:
   ```
   ./bootstrap.sh
   ```

3. Deploy your infrastructure:
   ```
   cd cmd/infraforge
   ./deploy.sh
   ```

4. To destroy the infrastructure:
   ```
   ./destroy.sh
   ```

## Amazon Q Integration (Optional)

For conversational infrastructure management with Amazon Q:

1. Build the MCP server:
   ```bash
   cd tools/mcp/
   go build
   sudo cp infraforge_mcp_server /usr/local/bin/
   sudo chmod +x /usr/local/bin/infraforge_mcp_server
   ```

2. Add the MCP server to Q CLI:
   ```bash
   q mcp add --force --name infraforge --command infraforge_mcp_server --timeout 7200000
   ```

3. Prepare the working directory:
   ```bash
   cd cmd/infraforge
   cp -r ../../configs .
   ```

4. Start Amazon Q Chat with InfraForge tools:
   ```bash
   q chat --trust-tools=fs_read,@infraforge/getDeploymentStatus,@infraforge/getStackOutputs,@infraforge/getOperationManual,@infraforge/listTemplates
   ```

4. Use conversational commands:
   ```
   > List available templates
   > Deploy a ParallelCluster cluster
   > Check deployment status
   ```

For detailed usage, see [User Guide](docs/user-guide.md).

## Managing Solution Configurations

InfraForge supports multiple solution configurations organized by category in the `configs/` directory:

- `batch/`: AWS Batch solutions
- `bench/`: Benchmarking solutions
- `directoryservice/`: Directory Service solutions
- `ec2/`: EC2 solutions
- `ecs/`: ECS solutions
- `eks/`: EKS solutions
- `enclave/`: Enclave solutions
- `hyperpod/`: SageMaker HyperPod solutions
- `kafka/`: Kafka solutions
- `kudu/`: Kudu solutions
- `kubernetes/`: Kubernetes solutions
- `netbench/`: Network benchmarking solutions
- `parallelcluster/`: AWS ParallelCluster solutions
- `rds/`: RDS solutions
- `redroid/`: Redroid solutions
- `web3/`: Web3 solutions

To create a new solution:
1. Identify the appropriate category directory in `configs/` or create a new one
2. Create a new configuration file named `config_<solution>.json`
3. Copy and modify an existing configuration or start from scratch
4. To deploy, copy your solution config to `cmd/infraforge/config.json`

## Useful Commands

- `cdk deploy`: Deploy the stack to your default AWS account/region
- `cdk diff`: Compare deployed stack with current state
- `cdk synth`: Emit the synthesized CloudFormation template
- `go test`: Run unit tests
- `cdk --app ./infraforge deploy`: Deploy using InfraForge CDK application

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

This project is licensed under the [Apache License 2.0](LICENSE) - see the LICENSE file for details.
