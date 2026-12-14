/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package pmdictionary

import (
	"testing/fstest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	knownClusterResourceID = "f221528e-e68c-51ae-8d7d-ae7968aae6f1" // allocatableCpuCores
	knownInstanceMappingID = "57cff7ea-b0db-5e6c-beaf-8e15efc87d73" // ALERTS (node-cluster sample)
)

var _ = Describe("Embedded catalog", func() {
	var catalog *Catalog

	BeforeEach(func() {
		var err error
		catalog, err = Load()
		Expect(err).ToNot(HaveOccurred())
	})

	It("loads every mapping and definition", func() {
		Expect(catalog.Mappings).ToNot(BeEmpty())
		Expect(catalog.Definitions).ToNot(BeEmpty())
		Expect(catalog.Dictionaries).To(HaveLen(3))

		// Every mapping has a definition, enforced by the loader.
		for _, m := range catalog.Mappings {
			Expect(catalog.Definitions).To(HaveKey(m.DefinitionID))
		}
	})

	It("exposes the three fully qualified measure object classes", func() {
		Expect(catalog.Classes()).To(ConsistOf(
			ClassNodeCluster, ClassClusterResource, ClassResource,
		))
	})

	It("finds a mapping by definition ID and by class/name", func() {
		byID, ok := catalog.ByID(knownClusterResourceID)
		Expect(ok).To(BeTrue())
		Expect(byID.Class).To(Equal(ClassClusterResource))
		Expect(byID.Name).To(Equal("allocatableCpuCores"))

		byName, ok := catalog.ByName(ClassClusterResource, "allocatableCpuCores")
		Expect(ok).To(BeTrue())
		Expect(byName.DefinitionID).To(Equal(knownClusterResourceID))

		_, ok = catalog.ByName(ClassNodeCluster, "doesNotExist")
		Expect(ok).To(BeFalse())

		Expect(catalog.Unit(byID)).ToNot(BeEmpty())
	})

	It("reports the node identity label per mapping", func() {
		byID, ok := catalog.ByID(knownClusterResourceID)
		Expect(ok).To(BeTrue())
		Expect(byID.NodeLabel()).To(Equal("node"))

		byInstance, ok := catalog.ByID(knownInstanceMappingID)
		Expect(ok).To(BeTrue())
		Expect(byInstance.IdentityLabels).To(ContainElement("cluster"))
	})

	It("builds a deterministic dictionary with all entries mapped", func() {
		d := Build(catalog)
		Expect(d.Classes).To(HaveLen(3))
		Expect(d.Unmapped).To(BeEmpty())
		for _, class := range d.Classes {
			Expect(class.Entries).ToNot(BeEmpty())
		}
		// Classes sorted by name.
		Expect(d.Classes[0].Class).To(Equal(ClassClusterResource))
		Expect(d.Classes[1].Class).To(Equal(ClassNodeCluster))
		Expect(d.Classes[2].Class).To(Equal(ClassResource))
	})
})

var _ = Describe("LoadFS", func() {
	base := func(mappings, clusterDefs string) fstest.MapFS {
		return fstest.MapFS{
			"prometheus-mappings.json": {Data: []byte(mappings)},
			"cluster-resource.json":    {Data: []byte(clusterDefs)},
			"node-cluster.json":        {Data: []byte(`{"performanceMeasureDefinitions":[]}`)},
			"physical-server.json":     {Data: []byte(`{"performanceMeasureDefinitions":[]}`)},
		}
	}

	It("loads a minimal catalog", func() {
		fsys := base(
			`{"mappings":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"`+ClassClusterResource+`","promql":"x"}]}`,
			`{"status":"VALIDATED","performanceMeasureDefinitions":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"`+ClassClusterResource+`"}]}`,
		)
		c, err := LoadFS(fsys)
		Expect(err).ToNot(HaveOccurred())
		Expect(c.Mappings).To(HaveLen(1))
		Expect(c.Definitions).To(HaveKey("d1"))
		Expect(c.Definitions["d1"].Status).To(Equal("VALIDATED"))
	})

	It("rejects a mapping whose definition is missing", func() {
		fsys := base(
			`{"mappings":[{"performanceMeasureDefinitionId":"d2","measurementName":"m","measureObjectClass":"`+ClassClusterResource+`","promql":"x"}]}`,
			`{"performanceMeasureDefinitions":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"`+ClassClusterResource+`"}]}`,
		)
		_, err := LoadFS(fsys)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("has no definition"))
	})

	It("rejects duplicate mappings", func() {
		fsys := base(
			`{"mappings":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"`+ClassClusterResource+`","promql":"x"},{"performanceMeasureDefinitionId":"d1","measurementName":"n","measureObjectClass":"`+ClassClusterResource+`","promql":"y"}]}`,
			`{"performanceMeasureDefinitions":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"`+ClassClusterResource+`"}]}`,
		)
		_, err := LoadFS(fsys)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("duplicate mapping"))
	})

	It("rejects a missing definition file", func() {
		fsys := fstest.MapFS{
			"prometheus-mappings.json": {Data: []byte(`{"mappings":[]}`)},
		}
		_, err := LoadFS(fsys)
		Expect(err).To(HaveOccurred())
	})
})
