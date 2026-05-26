// Package space provides package functionality.
package space

import (
	"context"

	pluginpb "github.com/Tencent/bk-env-governance/api/proto/plugin"
)

// BusinessInfo contains the CMDB business roles needed by space authorization.
type BusinessInfo struct {
	BkBizID         int64
	BkBizName       string
	BkBizMaintainer string
	BkBizProductor  string
	BkBizDeveloper  string
	BkBizTester     string
}

// BusinessInfoProvider abstracts business-role lookup for space creation auth.
type BusinessInfoProvider interface {
	GetBusiness(ctx context.Context, bkBizID int64) (*BusinessInfo, error)
}

type pluginBusinessClient struct {
	client pluginpb.PluginResourceServiceClient
}

// NewPluginBusinessClient wraps a plugin resource client as a business info
// provider for space authorization.
func NewPluginBusinessClient(client pluginpb.PluginResourceServiceClient) BusinessInfoProvider {
	if client == nil {
		return nil
	}
	return &pluginBusinessClient{client: client}
}

func (c *pluginBusinessClient) GetBusiness(ctx context.Context, bkBizID int64) (*BusinessInfo, error) {
	resp, err := c.client.SearchBusinesses(ctx, &pluginpb.SearchBusinessesRequest{
		BkBizId: bkBizID,
		Start:   0,
		Limit:   1,
	})
	if err != nil {
		return nil, err
	}
	if resp == nil || len(resp.Businesses) == 0 || resp.Businesses[0] == nil {
		return nil, nil
	}
	business := resp.Businesses[0]
	return &BusinessInfo{
		BkBizID:         business.BkBizId,
		BkBizName:       business.BkBizName,
		BkBizMaintainer: business.BkBizMaintainer,
		BkBizProductor:  business.BkBizProductor,
		BkBizDeveloper:  business.BkBizDeveloper,
		BkBizTester:     business.BkBizTester,
	}, nil
}
