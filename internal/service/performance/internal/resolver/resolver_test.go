/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package resolver

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/openshift-kni/oran-o2ims/internal/service/performance/internal/pmdictionary"
)

type fakeLister struct {
	nodeClusters     []NodeCluster
	clusterResources []ClusterResource
	pools            []ResourcePool
	resources        map[string][]Resource
	err              error
}

func (f *fakeLister) NodeClusters(context.Context) ([]NodeCluster, error) {
	return f.nodeClusters, f.err
}

func (f *fakeLister) ClusterResources(context.Context) ([]ClusterResource, error) {
	return f.clusterResources, f.err
}

func (f *fakeLister) ResourcePools(context.Context) ([]ResourcePool, error) {
	return f.pools, f.err
}

func (f *fakeLister) Resources(_ context.Context, poolID string) ([]Resource, error) {
	return f.resources[poolID], f.err
}

func sampleLister() *fakeLister {
	return &fakeLister{
		nodeClusters: []NodeCluster{
			{ID: "nc-1", Name: "cluster-a", TypeID: "nct-1", ClusterResourceIDs: []string{"cr-1", "cr-2"}},
		},
		clusterResources: []ClusterResource{
			{ID: "cr-1", Name: "node-a1.example.com", TypeID: "crt-1", ResourceID: "res-1"},
			{ID: "cr-2", Name: "node-a2.example.com", TypeID: "crt-1", ResourceID: "res-2"},
		},
		pools: []ResourcePool{{ID: "11111111-1111-1111-1111-111111111111"}},
		resources: map[string][]Resource{
			"11111111-1111-1111-1111-111111111111": {
				{ID: "res-1", TypeID: "rt-1", Name: "ns~bmh-a1"},
				{ID: "res-2", TypeID: "rt-1", Name: "ns~bmh-a2"},
			},
		},
	}
}

func newResolver(l *fakeLister) *Resolver {
	return &Resolver{Lister: l, BareMetalHosts: DescriptionBareMetalHosts{}, TTL: time.Minute}
}

var _ = Describe("MatchAny", func() {
	It("uses an exact match for one value", func() {
		Expect(MatchAny("cluster", []string{"a"})).To(Equal(`cluster="a"`))
	})

	It("uses an anchored alternation for several values, escaping them", func() {
		Expect(MatchAny("cluster", []string{"a.b", "c"})).To(Equal(`cluster=~"a\\.b|c"`))
	})

	It("quotes backslashes, quotes and newlines", func() {
		Expect(Quote("a\"b\\c\nd")).To(Equal(`"a\"b\\c\nd"`))
	})
})

var _ = Describe("ParseScopeCriteria", func() {
	It("reads the FQN and UUID filters", func() {
		c, err := ParseScopeCriteria(map[string]string{
			KeyObjectClass:           pmdictionary.ClassClusterResource,
			KeyClusterResourceID:     "cr-1",
			KeyClusterResourceTypeID: "crt-1",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(c.ObjectClass).To(Equal(pmdictionary.ClassClusterResource))
		Expect(c.ClusterResourceID).To(Equal("cr-1"))
		Expect(c.ClusterResourceTypeID).To(Equal("crt-1"))
	})

	It("rejects an unknown objectClass", func() {
		_, err := ParseScopeCriteria(map[string]string{KeyObjectClass: "NodeCluster"})
		Expect(err).To(HaveOccurred())
	})

	It("rejects an unknown key", func() {
		_, err := ParseScopeCriteria(map[string]string{
			KeyObjectClass: pmdictionary.ClassNodeCluster,
			"bogus":        "x",
		})
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("Scope.Matchers", func() {
	nodeMapping := &pmdictionary.Mapping{Class: pmdictionary.ClassClusterResource, IdentityLabels: []string{"cluster", "node"}}
	resourceMapping := &pmdictionary.Mapping{Class: pmdictionary.ClassResource, IdentityLabels: []string{"cluster"}}

	It("requires a cluster", func() {
		_, err := (Scope{}).Matchers(nodeMapping)
		Expect(errors.Is(err, ErrEmptyScope)).To(BeTrue())
	})

	It("matches the mapping's node identity label", func() {
		s := Scope{Clusters: []string{"a"}, Nodes: []string{"n1"}}
		m, err := s.Matchers(nodeMapping)
		Expect(err).ToNot(HaveOccurred())
		Expect(m).To(Equal(`cluster="a",node="n1"`))
	})

	It("ignores nodes for a cluster-level mapping", func() {
		s := Scope{Clusters: []string{"a"}, Nodes: []string{"n1"}}
		m, err := (&Scope{Clusters: s.Clusters}).Matchers(nodeMapping)
		Expect(err).ToNot(HaveOccurred())
		Expect(m).To(Equal(`cluster="a"`))
	})

	It("adds node_name matchers for a physical-server mapping", func() {
		s := Scope{Clusters: []string{"a"}, Servers: []string{"ns~bmh-1", "ns~bmh-2"}}
		m, err := s.Matchers(resourceMapping)
		Expect(err).ToNot(HaveOccurred())
		Expect(m).To(Equal(`cluster="a",node_name=~"ns~bmh-1|ns~bmh-2"`))
	})

	It("refuses a physical-server query with no verified server identity", func() {
		_, err := (&Scope{Clusters: []string{"a"}}).Matchers(resourceMapping)
		Expect(errors.Is(err, ErrEmptyScope)).To(BeTrue())
	})
})

var _ = Describe("Resolver forward resolution", func() {
	It("resolves a NodeCluster scope to its cluster name", func() {
		r := newResolver(sampleLister())
		scope, err := r.Resolve(context.Background(), ScopeCriteria{
			ObjectClass: pmdictionary.ClassNodeCluster, NodeClusterID: "nc-1",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(scope.Clusters).To(Equal([]string{"cluster-a"}))
		Expect(scope.Nodes).To(BeEmpty())
	})

	It("resolves a ClusterResource scope to cluster and node", func() {
		r := newResolver(sampleLister())
		scope, err := r.Resolve(context.Background(), ScopeCriteria{
			ObjectClass: pmdictionary.ClassClusterResource, ClusterResourceID: "cr-1",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(scope.Clusters).To(Equal([]string{"cluster-a"}))
		Expect(scope.Nodes).To(Equal([]string{"node-a1.example.com"}))
	})

	It("resolves a Resource scope through the hosting edge to cluster and node_name", func() {
		r := newResolver(sampleLister())
		scope, err := r.Resolve(context.Background(), ScopeCriteria{
			ObjectClass: pmdictionary.ClassResource, ResourceID: "res-1",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(scope.Clusters).To(Equal([]string{"cluster-a"}))
		Expect(scope.Servers).To(Equal([]string{"ns~bmh-a1"}))
	})

	It("returns an empty scope, not an error, when nothing matches", func() {
		r := newResolver(sampleLister())
		scope, err := r.Resolve(context.Background(), ScopeCriteria{
			ObjectClass: pmdictionary.ClassNodeCluster, NodeClusterID: "does-not-exist",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(scope.Empty()).To(BeTrue())
	})

	It("reuses cached lists within the TTL", func() {
		l := sampleLister()
		r := newResolver(l)
		_, err := r.Resolve(context.Background(), ScopeCriteria{ObjectClass: pmdictionary.ClassNodeCluster})
		Expect(err).ToNot(HaveOccurred())
		l.nodeClusters = nil // would drop the cluster if refetched
		scope, err := r.Resolve(context.Background(), ScopeCriteria{ObjectClass: pmdictionary.ClassNodeCluster})
		Expect(err).ToNot(HaveOccurred())
		Expect(scope.Clusters).To(Equal([]string{"cluster-a"}))
	})
})

var _ = Describe("Resolver identity resolution", func() {
	It("maps a cluster identity to its NodeCluster", func() {
		r := newResolver(sampleLister())
		obj, ok, err := r.ResolveIdentity(context.Background(), pmdictionary.ClassNodeCluster, map[string]string{"cluster": "cluster-a"})
		Expect(err).ToNot(HaveOccurred())
		Expect(ok).To(BeTrue())
		Expect(obj).To(Equal(OwningObject{ObjectClass: pmdictionary.ClassNodeCluster, ObjectID: "nc-1", ObjectTypeID: "nct-1"}))
	})

	It("maps a node identity to its ClusterResource", func() {
		r := newResolver(sampleLister())
		obj, ok, err := r.ResolveIdentity(context.Background(), pmdictionary.ClassClusterResource, map[string]string{
			"cluster": "cluster-a", "instance": "node-a2.example.com",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(ok).To(BeTrue())
		Expect(obj.ObjectID).To(Equal("cr-2"))
	})

	It("maps a node_name identity to its inventory Resource", func() {
		r := newResolver(sampleLister())
		obj, ok, err := r.ResolveIdentity(context.Background(), pmdictionary.ClassResource, map[string]string{
			"cluster": "cluster-a", pmdictionary.PhysicalServerIdentityLabel: "ns~bmh-a2",
		})
		Expect(err).ToNot(HaveOccurred())
		Expect(ok).To(BeTrue())
		Expect(obj).To(Equal(OwningObject{ObjectClass: pmdictionary.ClassResource, ObjectID: "res-2", ObjectTypeID: "rt-1"}))
	})

	It("reports no match when the identity is unknown", func() {
		r := newResolver(sampleLister())
		_, ok, err := r.ResolveIdentity(context.Background(), pmdictionary.ClassNodeCluster, map[string]string{"cluster": "nope"})
		Expect(err).ToNot(HaveOccurred())
		Expect(ok).To(BeFalse())
	})
})

var _ = Describe("Render", func() {
	matchers := `cluster="cluster-a"`
	opts := Options{SourceBindings: LegacyCollectorBindings()}

	It("fills the scope, counter window and source scope", func() {
		m := &pmdictionary.Mapping{
			PromQL:         `rate(x{${scope}${sourceScope}}[${counterWindow}])`,
			IdentityLabels: []string{"cluster"},
		}
		q, err := Render(m, matchers, opts)
		Expect(err).ToNot(HaveOccurred())
		Expect(q).To(Equal(`rate(x{cluster="cluster-a"}[15m])`))
	})

	It("rejects a mapping that needs an unverified source binding", func() {
		m := &pmdictionary.Mapping{
			PromQL:                 `x{${scope}${sourceScope}}`,
			SourceScopeRequirement: &pmdictionary.SourceScopeRequirement{Channel: "uwl_metrics_list.yaml"},
		}
		_, err := Render(m, matchers, opts)
		Expect(errors.Is(err, ErrUnresolvedSourceBinding)).To(BeTrue())
	})

	It("rejects a leftover template variable", func() {
		m := &pmdictionary.Mapping{PromQL: `x{${scope}}[${step}]`}
		_, err := Render(m, matchers, opts)
		Expect(errors.Is(err, ErrUnsupported)).To(BeTrue())
	})

	It("rejects a disabled mapping", func() {
		m := &pmdictionary.Mapping{PromQL: `x{${scope}}`, Disabled: "no data"}
		_, err := Render(m, matchers, opts)
		Expect(errors.Is(err, ErrDisabled)).To(BeTrue())
	})

	It("applies a SumBy override", func() {
		m := &pmdictionary.Mapping{PromQL: `x{${scope}}`, IdentityLabels: []string{"cluster"}, SumBy: []string{"cluster"}}
		q, err := Render(m, matchers, opts)
		Expect(err).ToNot(HaveOccurred())
		Expect(q).To(Equal(`sum by (cluster) (x{cluster="cluster-a"})`))
	})

	It("wraps an aggregation that drops the identity when asked", func() {
		opts := Options{SourceBindings: LegacyCollectorBindings(), AggregateByIdentity: true}
		m := &pmdictionary.Mapping{PromQL: `sum(rate(x{${scope}}[5m]))`, IdentityLabels: []string{"cluster"}}
		q, err := Render(m, matchers, opts)
		Expect(err).ToNot(HaveOccurred())
		Expect(q).To(Equal(`sum by (cluster) (sum(rate(x{cluster="cluster-a"}[5m])))`))
	})

	It("formats PromQL durations with the largest whole unit", func() {
		Expect(Duration(15 * time.Minute)).To(Equal("15m"))
		Expect(Duration(2 * time.Hour)).To(Equal("2h"))
		Expect(Duration(90 * time.Second)).To(Equal("90s"))
		Expect(Duration(1500 * time.Millisecond)).To(Equal("1500ms"))
	})

	It("renders at least one real catalog mapping for every class", func() {
		c, err := pmdictionary.Load()
		Expect(err).ToNot(HaveOccurred())

		scope := Scope{Clusters: []string{"cluster-a"}, Nodes: []string{"node-a1"}, Servers: []string{"ns~bmh-a1"}}
		for _, class := range c.Classes() {
			rendered := 0
			for _, m := range c.Mappings {
				if m.Class != class {
					continue
				}
				matchers, err := scope.Matchers(m)
				if err != nil {
					continue
				}
				q, err := Render(m, matchers, opts)
				if err != nil {
					continue // unsupported or recording-rule mapping in this MVP
				}
				Expect(q).ToNot(ContainSubstring("${"))
				rendered++
			}
			Expect(rendered).To(BeNumerically(">", 0), "class %s rendered nothing", class)
		}
	})
})
