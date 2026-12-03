// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package aws

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// NetworkLimits is what an instance type allows for network interfaces.
type NetworkLimits struct {
	MaxNetworkCards int
	// PerCard[i] is the number of interfaces network card i takes.
	PerCard []int
	// MaxInterfaces is the total across all cards.
	MaxInterfaces int
}

// DescribeNetworkLimits reads the network interface limits of an instance type
// in the current region from ec2:DescribeInstanceTypes.
func DescribeNetworkLimits(instanceType string) (NetworkLimits, error) {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		return NetworkLimits{}, fmt.Errorf("failed to load AWS config: %w", err)
	}
	out, err := ec2.NewFromConfig(cfg).DescribeInstanceTypes(context.TODO(), &ec2.DescribeInstanceTypesInput{
		InstanceTypes: []ec2types.InstanceType{ec2types.InstanceType(instanceType)},
	})
	if err != nil {
		return NetworkLimits{}, fmt.Errorf("failed to describe instance type %s: %w", instanceType, err)
	}
	if len(out.InstanceTypes) == 0 || out.InstanceTypes[0].NetworkInfo == nil {
		return NetworkLimits{}, fmt.Errorf("instance type %s is not offered in this region", instanceType)
	}
	return networkLimitsFrom(out.InstanceTypes[0].NetworkInfo), nil
}

func networkLimitsFrom(ni *ec2types.NetworkInfo) NetworkLimits {
	lim := NetworkLimits{}
	if ni.MaximumNetworkCards != nil {
		lim.MaxNetworkCards = int(*ni.MaximumNetworkCards)
	}
	if ni.MaximumNetworkInterfaces != nil {
		lim.MaxInterfaces = int(*ni.MaximumNetworkInterfaces)
	}
	lim.PerCard = make([]int, lim.MaxNetworkCards)
	for _, c := range ni.NetworkCards {
		if c.NetworkCardIndex == nil || c.MaximumNetworkInterfaces == nil {
			continue
		}
		if i := int(*c.NetworkCardIndex); i >= 0 && i < len(lim.PerCard) {
			lim.PerCard[i] = int(*c.MaximumNetworkInterfaces)
		}
	}
	return lim
}

// CheckInterfaceLayout checks that cards network cards with perCard interfaces each
// fit the instance type, and returns the total number of interfaces. Each factor is
// bounded by the instance type before they are multiplied, so the product cannot
// overflow, and a layout EC2 would reject fails at synthesis with the field to fix
// instead of at deployment.
func CheckInterfaceLayout(instanceType string, cards, perCard int, lim NetworkLimits) (int, error) {
	if cards < 1 || perCard < 1 {
		return 0, fmt.Errorf("networkCardCount and eniCount must be at least 1, got %d and %d", cards, perCard)
	}
	if cards > lim.MaxNetworkCards {
		return 0, fmt.Errorf("networkCardCount %d exceeds the %d network cards of %s",
			cards, lim.MaxNetworkCards, instanceType)
	}
	for i := 0; i < cards; i++ {
		if perCard > lim.PerCard[i] {
			return 0, fmt.Errorf("eniCount %d exceeds the %d network interfaces network card %d of %s supports",
				perCard, lim.PerCard[i], i, instanceType)
		}
	}
	total := cards * perCard
	if total > lim.MaxInterfaces {
		return 0, fmt.Errorf("networkCardCount × eniCount = %d exceeds the %d network interfaces of %s",
			total, lim.MaxInterfaces, instanceType)
	}
	return total, nil
}
