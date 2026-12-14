/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package resolver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/openshift-kni/oran-o2ims/internal/service/performance/internal/pmdictionary"
)

// DefaultTTL is how long a Resolver reuses inventory lists.
const DefaultTTL = 60 * time.Second

// ErrAmbiguous means a name matched more than one inventory object, so the
// name join is unsafe for that identity.
var ErrAmbiguous = errors.New("ambiguous inventory match")

// NodeCluster is the part of an O2IMS NodeCluster the resolver uses.
type NodeCluster struct {
	ID                 string
	Name               string
	TypeID             string
	ClusterResourceIDs []string
}

// ClusterResource is the part of an O2IMS ClusterResource the resolver uses.
type ClusterResource struct {
	ID         string
	Name       string
	TypeID     string
	ResourceID string
}

// ResourcePool is the part of an O2IMS ResourcePool the resolver uses.
type ResourcePool struct {
	ID string
}

// Resource is the part of an O2IMS inventory Resource the resolver uses. Name
// carries the API's description field, because the resource API exposes no
// name.
type Resource struct {
	ID     string
	TypeID string
	Name   string
}

// Lister is the inventory API the Resolver reads.
type Lister interface {
	NodeClusters(ctx context.Context) ([]NodeCluster, error)
	ClusterResources(ctx context.Context) ([]ClusterResource, error)
	ResourcePools(ctx context.Context) ([]ResourcePool, error)
	Resources(ctx context.Context, resourcePoolID string) ([]Resource, error)
}

// BareMetalHostLookup maps an inventory resource's description to the Thanos
// node_name label value "<namespace>~<BareMetalHost name>". It exists so a
// hub-backed BareMetalHost reader can replace the description-based default
// without touching the resolver.
type BareMetalHostLookup interface {
	NodeName(description string) (string, bool)
}

// DescriptionBareMetalHosts treats the resource description as the node_name
// label. The hardware collector copies the hardware manager's description, so
// verify against a live hub before relying on it; a hub-backed implementation
// replaces this when the description is only the BareMetalHost name.
type DescriptionBareMetalHosts struct{}

// NodeName returns the description verbatim when it is non-empty.
func (DescriptionBareMetalHosts) NodeName(description string) (string, bool) {
	if description == "" {
		return "", false
	}
	return description, true
}

// OwningObject identifies the single O2IMS object that owns a measured series:
// its objectClass FQN, its objectId, and its objectTypeId.
type OwningObject struct {
	ObjectClass  string
	ObjectID     string
	ObjectTypeID string
}

// Resolver maps scope criteria to label matchers and series identities to the
// owning object. It is safe for concurrent use; each call holds the lock while
// it reads or refreshes its cached lists.
type Resolver struct {
	Lister         Lister
	BareMetalHosts BareMetalHostLookup
	// TTL is how long lists are reused. Zero means DefaultTTL.
	TTL time.Duration
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time

	mu   sync.Mutex
	snap *snapshot
}

type snapshot struct {
	at               time.Time
	nodeClusters     []NodeCluster
	clusterResources []ClusterResource
	pools            []ResourcePool
	resources        map[string][]Resource
}

// Resolve expands criteria to the label values a query must be bounded to. It
// never returns an error for a scope that matches nothing: the result is an
// empty Scope, which the caller must treat as "no query", not as unbounded.
func (r *Resolver) Resolve(ctx context.Context, c ScopeCriteria) (Scope, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	snap, err := r.refresh(ctx)
	if err != nil {
		return Scope{}, err
	}

	switch c.ObjectClass {
	case pmdictionary.ClassNodeCluster:
		return resolveNodeClusters(snap, c), nil
	case pmdictionary.ClassClusterResource:
		return resolveClusterResources(snap, c), nil
	case pmdictionary.ClassResource:
		return r.resolveResources(ctx, snap, c)
	default:
		return Scope{}, fmt.Errorf("unknown objectClass %q", c.ObjectClass)
	}
}

// ResolveIdentity maps a returned series identity to the single O2IMS object
// that owns it. cluster is the series' "cluster" label; node is "instance" or
// "node"; the physical-server layer uses node_name. ok is false when the
// identity matches nothing.
func (r *Resolver) ResolveIdentity(ctx context.Context, class string, identity map[string]string) (OwningObject, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	snap, err := r.refresh(ctx)
	if err != nil {
		return OwningObject{}, false, err
	}

	switch class {
	case pmdictionary.ClassNodeCluster:
		nc, ok := findNodeClusterByName(snap, identity["cluster"])
		if !ok {
			return OwningObject{}, false, nil
		}
		return OwningObject{ObjectClass: pmdictionary.ClassNodeCluster, ObjectID: nc.ID, ObjectTypeID: nc.TypeID}, true, nil

	case pmdictionary.ClassClusterResource:
		return resolveClusterResourceIdentity(snap, identity)

	case pmdictionary.ClassResource:
		return r.resolveResourceIdentity(ctx, snap, identity)

	default:
		return OwningObject{}, false, fmt.Errorf("unknown objectClass %q", class)
	}
}

func resolveNodeClusters(snap *snapshot, c ScopeCriteria) Scope {
	var clusters []string
	for _, nc := range snap.nodeClusters {
		if c.NodeClusterID != "" && nc.ID != c.NodeClusterID {
			continue
		}
		if c.NodeClusterTypeID != "" && nc.TypeID != c.NodeClusterTypeID {
			continue
		}
		clusters = append(clusters, nc.Name)
	}
	return Scope{Clusters: compactSorted(clusters)}
}

func resolveClusterResources(snap *snapshot, c ScopeCriteria) Scope {
	var clusters, nodes []string
	for _, cr := range snap.clusterResources {
		if c.ClusterResourceID != "" && cr.ID != c.ClusterResourceID {
			continue
		}
		if c.ClusterResourceTypeID != "" && cr.TypeID != c.ClusterResourceTypeID {
			continue
		}
		if nc, ok := findNodeClusterForResource(snap, cr.ID); ok {
			clusters = append(clusters, nc.Name)
		}
		nodes = append(nodes, cr.Name)
	}
	return Scope{Clusters: compactSorted(clusters), Nodes: compactSorted(nodes)}
}

func (r *Resolver) resolveResources(ctx context.Context, snap *snapshot, c ScopeCriteria) (Scope, error) {
	pools := poolIDs(snap, c.ResourcePoolID)
	var clusters, servers []string
	for _, pool := range pools {
		resources, err := r.resources(ctx, snap, pool)
		if err != nil {
			return Scope{}, err
		}
		for _, res := range resources {
			if c.ResourceID != "" && res.ID != c.ResourceID {
				continue
			}
			if c.ResourceTypeID != "" && res.TypeID != c.ResourceTypeID {
				continue
			}
			// Walk the ClusterResource.ResourceID hosting edge for the cluster
			// label; the hardware layer shares no Prometheus label with the OS layer.
			if cr, ok := findClusterResourceForResource(snap, res.ID); ok {
				if nc, ok := findNodeClusterForResource(snap, cr.ID); ok {
					clusters = append(clusters, nc.Name)
				}
			}
			if nodeName, ok := r.BareMetalHosts.NodeName(res.Name); ok {
				servers = append(servers, nodeName)
			}
		}
	}
	return Scope{Clusters: compactSorted(clusters), Servers: compactSorted(servers)}, nil
}

func resolveClusterResourceIdentity(snap *snapshot, identity map[string]string) (OwningObject, bool, error) {
	node := identity["instance"]
	if node == "" {
		node = identity["node"]
	}
	nc, ok := findNodeClusterByName(snap, identity["cluster"])
	if !ok {
		return OwningObject{}, false, nil
	}
	var match *ClusterResource
	for i := range snap.clusterResources {
		cr := &snap.clusterResources[i]
		if !slices.Contains(nc.ClusterResourceIDs, cr.ID) || cr.Name != node {
			continue
		}
		if match != nil {
			return OwningObject{}, false, fmt.Errorf("%w: node %q in cluster %q", ErrAmbiguous, node, nc.Name)
		}
		match = cr
	}
	if match == nil {
		return OwningObject{}, false, nil
	}
	return OwningObject{ObjectClass: pmdictionary.ClassClusterResource, ObjectID: match.ID, ObjectTypeID: match.TypeID}, true, nil
}

func (r *Resolver) resolveResourceIdentity(ctx context.Context, snap *snapshot, identity map[string]string) (OwningObject, bool, error) {
	nodeName := identity[pmdictionary.PhysicalServerIdentityLabel]
	if nodeName == "" {
		return OwningObject{}, false, nil
	}
	for _, pool := range poolIDs(snap, "") {
		resources, err := r.resources(ctx, snap, pool)
		if err != nil {
			return OwningObject{}, false, err
		}
		for _, res := range resources {
			if got, ok := r.BareMetalHosts.NodeName(res.Name); ok && got == nodeName {
				return OwningObject{ObjectClass: pmdictionary.ClassResource, ObjectID: res.ID, ObjectTypeID: res.TypeID}, true, nil
			}
		}
	}
	return OwningObject{}, false, nil
}

// refresh returns the cached lists, replacing them when the TTL has elapsed.
// The caller must hold r.mu.
func (r *Resolver) refresh(ctx context.Context) (*snapshot, error) {
	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	if r.snap != nil && now.Sub(r.snap.at) < r.ttl() {
		return r.snap, nil
	}

	nodeClusters, err := r.Lister.NodeClusters(ctx)
	if err != nil {
		return nil, fmt.Errorf("list node clusters: %w", err)
	}
	clusterResources, err := r.Lister.ClusterResources(ctx)
	if err != nil {
		return nil, fmt.Errorf("list cluster resources: %w", err)
	}
	pools, err := r.Lister.ResourcePools(ctx)
	if err != nil {
		return nil, fmt.Errorf("list resource pools: %w", err)
	}

	r.snap = &snapshot{
		at:               now,
		nodeClusters:     nodeClusters,
		clusterResources: clusterResources,
		pools:            pools,
		resources:        map[string][]Resource{},
	}
	return r.snap, nil
}

// resources returns one pool's resources, caching them in the snapshot. The
// caller must hold r.mu.
func (r *Resolver) resources(ctx context.Context, snap *snapshot, poolID string) ([]Resource, error) {
	if got, ok := snap.resources[poolID]; ok {
		return got, nil
	}
	resources, err := r.Lister.Resources(ctx, poolID)
	if err != nil {
		return nil, fmt.Errorf("list resources for pool %s: %w", poolID, err)
	}
	snap.resources[poolID] = resources
	return resources, nil
}

func (r *Resolver) ttl() time.Duration {
	if r.TTL <= 0 {
		return DefaultTTL
	}
	return r.TTL
}

func poolIDs(snap *snapshot, want string) []string {
	if want != "" {
		return []string{want}
	}
	ids := make([]string, 0, len(snap.pools))
	for _, p := range snap.pools {
		ids = append(ids, p.ID)
	}
	return ids
}

func findNodeClusterByName(snap *snapshot, name string) (NodeCluster, bool) {
	for _, nc := range snap.nodeClusters {
		if nc.Name == name {
			return nc, true
		}
	}
	return NodeCluster{}, false
}

func findNodeClusterForResource(snap *snapshot, clusterResourceID string) (NodeCluster, bool) {
	for _, nc := range snap.nodeClusters {
		if slices.Contains(nc.ClusterResourceIDs, clusterResourceID) {
			return nc, true
		}
	}
	return NodeCluster{}, false
}

func findClusterResourceForResource(snap *snapshot, resourceID string) (ClusterResource, bool) {
	for _, cr := range snap.clusterResources {
		if cr.ResourceID == resourceID {
			return cr, true
		}
	}
	return ClusterResource{}, false
}
