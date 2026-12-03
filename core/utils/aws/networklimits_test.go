// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"strings"
	"testing"

	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func i32(v int32) *int32 { return &v }

// i7ie.metal-48xl as DescribeInstanceTypes reports it in cn-northwest-1:
// 2 network cards taking 8 and 7 interfaces, 15 in total.
var i7ie = networkLimitsFrom(&ec2types.NetworkInfo{
	MaximumNetworkCards:      i32(2),
	MaximumNetworkInterfaces: i32(15),
	NetworkCards: []ec2types.NetworkCardInfo{
		{NetworkCardIndex: i32(0), MaximumNetworkInterfaces: i32(8)},
		{NetworkCardIndex: i32(1), MaximumNetworkInterfaces: i32(7)},
	},
})

// A type whose per-card limits add up to more than its total.
var totalBound = networkLimitsFrom(&ec2types.NetworkInfo{
	MaximumNetworkCards:      i32(2),
	MaximumNetworkInterfaces: i32(10),
	NetworkCards: []ec2types.NetworkCardInfo{
		{NetworkCardIndex: i32(0), MaximumNetworkInterfaces: i32(8)},
		{NetworkCardIndex: i32(1), MaximumNetworkInterfaces: i32(8)},
	},
})

// networkCardCount × eniCount went straight into make() (CodeQL
// go/allocation-size-overflow, CWE-190): huge values allocated that many
// interfaces, an overflowing product panicked, and layouts EC2 rejects reached
// the template. The layout is now checked against the instance type first.
func TestCheckInterfaceLayout(t *testing.T) {
	cases := []struct {
		name        string
		cards, eni  int
		wantTotal   int
		wantErrPart string
	}{
		{"fits", 2, 2, 4, ""},
		{"max per card within total", 2, 7, 14, ""},
		{"one card", 1, 8, 8, ""},
		{"too many cards", 3, 1, 0, "network cards"},
		{"too many per card", 1, 9, 0, "network card 0"},
		{"second card is smaller", 2, 8, 0, "network card 1"},
		{"huge", 1, 100000, 0, "network card 0"},
		{"would overflow", 1 << 62, 4, 0, "network cards"},
		{"zero", 0, 1, 0, "at least 1"},
	}
	for _, c := range cases {
		total, err := CheckInterfaceLayout("i7ie.metal-48xl", c.cards, c.eni, i7ie)
		if c.wantErrPart == "" {
			if err != nil || total != c.wantTotal {
				t.Errorf("%s: got (%d, %v), want (%d, nil)", c.name, total, err, c.wantTotal)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.wantErrPart) {
			t.Errorf("%s: want error containing %q, got (%d, %v)", c.name, c.wantErrPart, total, err)
		}
	}
	if _, err := CheckInterfaceLayout("t", 2, 6, totalBound); err == nil || !strings.Contains(err.Error(), "× eniCount = 12") {
		t.Errorf("per card fits, total does not: got %v", err)
	}
}
