// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/jsii-runtime-go"
	"github.com/awslabs/InfraForge/core/partition"
)

func TestParsePolicyEntry(t *testing.T) {
	partition.DefaultPartition = "aws-cn"
	defer func() { partition.DefaultPartition = "" }()
	cases := []struct {
		entry   string
		isArn   bool
		wantErr string
	}{
		{"AmazonSSMManagedInstanceCore", false, ""},
		{"service-role/AmazonEC2ContainerServiceforEC2Role", false, ""},
		{"arn:aws-cn:iam::123456789012:policy/test-pol", true, ""},
		{"arn:aws-cn:iam::123456789012:policy/team/path/test-pol", true, ""},
		{"arn:aws-cn:iam::aws:policy/AmazonS3ReadOnlyAccess", true, ""},
		{"arn:aws:iam::123456789012:policy/test-pol", false, "partition"},
		{"arn:aws-cn:iam::1234:policy/x", false, "not a valid"},
		{"arn:aws-cn:iam::123456789012:role/x", false, "not a valid"},
		{"iam::aws:policy/AmazonS3FullAccess", false, "neither"},
		{"Amazon S3", false, "neither"},
	}
	for _, c := range cases {
		_, isArn, err := ParsePolicyEntry(c.entry)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%q: want error containing %q, got %v", c.entry, c.wantErr, err)
			}
			continue
		}
		if err != nil || isArn != c.isArn {
			t.Errorf("%q: got (isArn=%v, err=%v), want isArn=%v", c.entry, isArn, err, c.isArn)
		}
	}
}

func TestPolicyArn(t *testing.T) {
	partition.DefaultPartition = "aws-cn"
	defer func() { partition.DefaultPartition = "" }()
	for entry, want := range map[string]string{
		"AmazonSSMManagedInstanceCore":                 "arn:aws-cn:iam::aws:policy/AmazonSSMManagedInstanceCore",
		"service-role/AWSBatchServiceRole":             "arn:aws-cn:iam::aws:policy/service-role/AWSBatchServiceRole",
		"arn:aws-cn:iam::123456789012:policy/test-pol": "arn:aws-cn:iam::123456789012:policy/test-pol",
	} {
		if got, err := PolicyArn(entry, "aws-cn"); err != nil || got != want {
			t.Errorf("PolicyArn(%q) = %q, %v; want %q", entry, got, err, want)
		}
	}
}

// 完整 ARN 必须原样进 ManagedPolicyArns，不能被当成 AWS 托管策略名拼上前缀；
// 名字仍按 AWS 托管策略（${AWS::Partition}）处理。两个角色引用同一个 ARN 不冲突。
func TestAddManagedPoliciesAcceptsArn(t *testing.T) {
	partition.DefaultPartition = ""
	app := awscdk.NewApp(nil)
	stack := awscdk.NewStack(app, jsii.String("iam-arn"), nil)
	arn := "arn:aws:iam::123456789012:policy/test-pol"
	for _, id := range []string{"RoleA", "RoleB"} {
		role := awsiam.NewRole(stack, jsii.String(id), &awsiam.RoleProps{
			AssumedBy: awsiam.NewServicePrincipal(jsii.String("ec2.amazonaws.com"), nil),
		})
		AddManagedPolicies(role, "AmazonSSMManagedInstanceCore, "+arn+","+arn)
	}
	tpl := app.Synth(nil).GetStackByName(jsii.String("iam-arn")).Template()
	raw, _ := json.Marshal(tpl)
	s := string(raw)
	if strings.Contains(s, "policy/arn:") {
		t.Fatalf("ARN was treated as an AWS managed policy name: %s", s)
	}
	if n := strings.Count(s, `"`+arn+`"`); n != 2 {
		t.Errorf("ARN appears %d times as a literal, want 2 (once per role)", n)
	}
	if !strings.Contains(s, ":iam::aws:policy/AmazonSSMManagedInstanceCore") {
		t.Error("AWS managed policy name no longer rendered as before")
	}
}
