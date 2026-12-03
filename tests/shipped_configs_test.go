// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/awslabs/InfraForge/core/config"
	"github.com/awslabs/InfraForge/registry"
)

func shippedConfigs(t *testing.T, ext string) []string {
	files, _ := filepath.Glob("../configs/*/config_*." + ext)
	nested, _ := filepath.Glob("../configs/*/*/config_*." + ext)
	files = append(files, nested...)
	if len(files) == 0 {
		t.Fatalf("no shipped *.%s configs found", ext)
	}
	return files
}

// Every forge section of every shipped config, in all three formats, must decode
// into its forge's instance type — the same json.Unmarshal ForgeManager.processForge
// does. configs/ecs/config_ecs_anywhere.* wrote ebsSize / ebsIops / ebsThroughput as
// strings after a multi-disk change for ec2, while the ecs fields stayed int, so the
// shipped ECS config failed with "cannot unmarshal string ... of type int".
func TestShippedConfigsDecodeIntoForgeTypes(t *testing.T) {
	for _, ext := range []string{"json", "toml", "yaml"} {
		for _, f := range shippedConfigs(t, ext) {
			cfg, err := config.LoadConfig(f)
			if err != nil {
				t.Errorf("%s: %v", f, err)
				continue
			}
			// The key under "forges" is the forge type, as in ForgeManager.CreateForge.
			for name, fg := range cfg.Forges {
				target := registry.CreateInstance(name)
				if target == nil {
					t.Errorf("%s: forges.%s: unknown forge type", f, name)
					continue
				}
				if err := json.Unmarshal(fg.Defaults, target); err != nil {
					t.Errorf("%s: forges.%s.defaults: %v", f, name, err)
				}
				for i, raw := range fg.Instances {
					inst := registry.CreateInstance(name)
					if err := json.Unmarshal(raw, inst); err != nil {
						t.Errorf("%s: forges.%s.instances[%d]: %v", f, name, i, err)
					}
				}
			}
		}
	}
}

// Every id in a shipped config's enabledForges must name an instance in that config.
// configs/docker/config_docker.json listed "al2023" while its instances were
// dockeramd64 / dockerarm64, so the shipped config failed with
// "forge instance al2023 not found" for every user who copied it.
func TestShippedConfigsEnableExistingInstances(t *testing.T) {
	for _, f := range shippedConfigs(t, "json") {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			EnabledForges []string `json:"enabledForges"`
			Forges        map[string]struct {
				Instances []struct {
					ID string `json:"id"`
				} `json:"instances"`
			} `json:"forges"`
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		ids := map[string]bool{}
		for _, fg := range cfg.Forges {
			for _, inst := range fg.Instances {
				ids[inst.ID] = true
			}
		}
		for _, e := range cfg.EnabledForges {
			if !ids[e] {
				t.Errorf("%s: enabledForges lists %q but no instance has that id", f, e)
			}
		}
	}
}
