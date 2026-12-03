// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package eks

import "testing"

// keyName / existingKeyName 写在实例上必须生效。keyName 以前没有搬运，实例上的值被
// 静默忽略。
func TestMergeConfigsCarriesKeyFields(t *testing.T) {
	f := &EksForge{}
	merged := f.MergeConfigs(&EksInstanceConfig{KeyName: "from-defaults"},
		&EksInstanceConfig{KeyName: "inst", ExistingKeyName: "my-key"}).(*EksInstanceConfig)
	if merged.KeyName != "inst" {
		t.Errorf("instance keyName not carried over: got %q", merged.KeyName)
	}
	if merged.ExistingKeyName != "my-key" {
		t.Errorf("instance existingKeyName not carried over: got %q", merged.ExistingKeyName)
	}
}

func TestMergeConfigsInstanceKeyNameOptsOutOfReuse(t *testing.T) {
	merged := (&EksForge{}).MergeConfigs(&EksInstanceConfig{ExistingKeyName: "shared"}, &EksInstanceConfig{KeyName: "mine"}).(*EksInstanceConfig)
	if merged.KeyName != "mine" || merged.ExistingKeyName != "" {
		t.Errorf("got (keyName=%q, existingKeyName=%q), want (mine, \"\")", merged.KeyName, merged.ExistingKeyName)
	}
}
