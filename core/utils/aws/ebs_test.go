// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"encoding/json"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsec2"
	"github.com/aws/jsii-runtime-go"
)

// launchTemplateEbs synthesizes a LaunchTemplate with the block devices built
// from cfg and returns the Ebs property of each mapping.
func launchTemplateEbs(t *testing.T, cfg *EbsConfig) []map[string]interface{} {
	t.Helper()
	devices, err := CreateEbsBlockDevices(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app := awscdk.NewApp(nil)
	stack := awscdk.NewStack(app, jsii.String("ebs"), nil)
	awsec2.NewLaunchTemplate(stack, jsii.String("LT"), &awsec2.LaunchTemplateProps{BlockDevices: &devices})
	raw, _ := json.Marshal(app.Synth(nil).GetStackByName(jsii.String("ebs")).Template())
	var tpl struct {
		Resources map[string]struct {
			Type       string
			Properties struct {
				LaunchTemplateData struct {
					BlockDeviceMappings []struct {
						Ebs map[string]interface{}
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &tpl); err != nil {
		t.Fatal(err)
	}
	var out []map[string]interface{}
	for _, r := range tpl.Resources {
		if r.Type == "AWS::EC2::LaunchTemplate" {
			for _, m := range r.Properties.LaunchTemplateData.BlockDeviceMappings {
				out = append(out, m.Ebs)
			}
		}
	}
	return out
}

// ecs puts its block devices into a LaunchTemplate. Its ebsThroughput was dropped:
// createSingleBlockDevice never set Throughput, so a gp3 root volume configured
// for 500 MiB/s was created at the 125 MiB/s default.
func TestLaunchTemplateCarriesGp3Throughput(t *testing.T) {
	cases := []struct {
		name       string
		volume     string
		throughput string
		want       interface{} // nil = no Throughput key
	}{
		{"gp3 500", "gp3", "500", float64(500)},
		{"gp3 default 125 omitted", "gp3", "125", nil},
		{"gp3 unset", "gp3", "", nil},
		{"io2 has no throughput", "io2", "500", nil},
	}
	for _, c := range cases {
		ebs := launchTemplateEbs(t, &EbsConfig{VolumeTypes: c.volume, Sizes: "30", Iops: "3000",
			Throughputs: c.throughput, RootDevice: "/dev/xvda", InLaunchTemplate: true})
		if len(ebs) != 1 {
			t.Fatalf("%s: %d mappings, want 1", c.name, len(ebs))
		}
		got, ok := ebs[0]["Throughput"]
		if c.want == nil && ok {
			t.Errorf("%s: Throughput = %v, want none", c.name, got)
		}
		if c.want != nil && got != c.want {
			t.Errorf("%s: Throughput = %v, want %v — ebsThroughput is not applied", c.name, got, c.want)
		}
	}
}

// Without InLaunchTemplate (ec2: devices go on AWS::EC2::Instance, throughput is added
// separately through CreateLaunchTemplateBlockDeviceMappings) nothing changes.
func TestInstanceBlockDevicesLeaveThroughputToCaller(t *testing.T) {
	ebs := launchTemplateEbs(t, &EbsConfig{VolumeTypes: "gp3", Sizes: "30", Iops: "3000",
		Throughputs: "500", RootDevice: "/dev/xvda"})
	if got, ok := ebs[0]["Throughput"]; ok {
		t.Errorf("Throughput = %v on the non-launch-template path, want none", got)
	}
}
