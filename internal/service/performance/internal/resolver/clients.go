/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package resolver

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	clusterserverapi "github.com/openshift-kni/oran-o2ims/internal/service/common/clients/clusterserver/generated"
	resourceserverapi "github.com/openshift-kni/oran-o2ims/internal/service/common/clients/resourceserver/generated"
)

// ClientLister adapts the shared cluster and resource server clients to Lister.
// Both clients are the generated ClientWithResponses from common/clients, so
// one service can read another's inventory without a service-specific client.
type ClientLister struct {
	ClusterClient  *clusterserverapi.ClientWithResponses
	ResourceClient *resourceserverapi.ClientWithResponses
}

// NodeClusters lists every NodeCluster.
func (l *ClientLister) NodeClusters(ctx context.Context) ([]NodeCluster, error) {
	resp, err := l.ClusterClient.GetNodeClustersWithResponse(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("get node clusters: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("get node clusters: status %d", statusCode(resp.HTTPResponse))
	}
	out := make([]NodeCluster, 0, len(*resp.JSON200))
	for _, nc := range *resp.JSON200 {
		ids := make([]string, len(nc.ClusterResourceIds))
		for i, id := range nc.ClusterResourceIds {
			ids[i] = id.String()
		}
		out = append(out, NodeCluster{
			ID:                 nc.NodeClusterId.String(),
			Name:               nc.Name,
			TypeID:             nc.NodeClusterTypeId.String(),
			ClusterResourceIDs: ids,
		})
	}
	return out, nil
}

// ClusterResources lists every ClusterResource.
func (l *ClientLister) ClusterResources(ctx context.Context) ([]ClusterResource, error) {
	resp, err := l.ClusterClient.GetClusterResourcesWithResponse(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("get cluster resources: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("get cluster resources: status %d", statusCode(resp.HTTPResponse))
	}
	out := make([]ClusterResource, 0, len(*resp.JSON200))
	for _, cr := range *resp.JSON200 {
		out = append(out, ClusterResource{
			ID:         cr.ClusterResourceId.String(),
			Name:       cr.Name,
			TypeID:     cr.ClusterResourceTypeId.String(),
			ResourceID: cr.ResourceId.String(),
		})
	}
	return out, nil
}

// ResourcePools lists every inventory ResourcePool.
func (l *ClientLister) ResourcePools(ctx context.Context) ([]ResourcePool, error) {
	resp, err := l.ResourceClient.GetResourcePoolsWithResponse(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("get resource pools: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("get resource pools: status %d", statusCode(resp.HTTPResponse))
	}
	out := make([]ResourcePool, 0, len(*resp.JSON200))
	for _, pool := range *resp.JSON200 {
		out = append(out, ResourcePool{ID: pool.ResourcePoolId.String()})
	}
	return out, nil
}

// Resources lists the inventory Resources of one pool.
func (l *ClientLister) Resources(ctx context.Context, resourcePoolID string) ([]Resource, error) {
	poolID, err := uuid.Parse(resourcePoolID)
	if err != nil {
		return nil, fmt.Errorf("parse resource pool id %q: %w", resourcePoolID, err)
	}
	resp, err := l.ResourceClient.GetResourcesWithResponse(ctx, poolID, nil)
	if err != nil {
		return nil, fmt.Errorf("get resources for pool %s: %w", resourcePoolID, err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("get resources for pool %s: status %d", resourcePoolID, statusCode(resp.HTTPResponse))
	}
	out := make([]Resource, 0, len(*resp.JSON200))
	for _, res := range *resp.JSON200 {
		out = append(out, Resource{
			ID:     res.ResourceId.String(),
			TypeID: res.ResourceTypeId.String(),
			Name:   res.Description,
		})
	}
	return out, nil
}

func statusCode(resp *http.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}
