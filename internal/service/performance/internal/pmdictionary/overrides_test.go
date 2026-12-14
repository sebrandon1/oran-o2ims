/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package pmdictionary

import (
	"encoding/json"
	"testing/fstest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Overrides", func() {
	It("loads the embedded override set", func() {
		overrides, err := DefaultOverrides()
		Expect(err).ToNot(HaveOccurred())
		Expect(overrides).ToNot(BeEmpty())
	})

	It("applies a sumBy and a disable to the embedded catalog", func() {
		c, err := Load()
		Expect(err).ToNot(HaveOccurred())

		sumBy, ok := c.ByName(ClassNodeCluster, "clusterCpuCapacityCores")
		Expect(ok).To(BeTrue())
		Expect(sumBy.SumBy).To(Equal([]string{"cluster"}))

		disabled, ok := c.ByName(ClassClusterResource, "legacyAllocatableCpuCores")
		Expect(ok).To(BeTrue())
		Expect(disabled.Disabled).ToNot(BeEmpty())
	})

	DescribeTable("rejects an invalid override",
		func(o Override) {
			_, err := Parse(overrideDoc(o))
			Expect(err).To(HaveOccurred())
		},
		Entry("missing class", Override{Name: "x", Disable: "d", Evidence: "e"}),
		Entry("both sumBy and disable", Override{Class: ClassNodeCluster, Name: "x", SumBy: []string{"cluster"}, Disable: "d", Reason: "r", Evidence: "e"}),
		Entry("missing evidence", Override{Class: ClassNodeCluster, Name: "x", Disable: "d"}),
		Entry("sumBy without reason", Override{Class: ClassNodeCluster, Name: "x", SumBy: []string{"cluster"}, Evidence: "e"}),
	)

	It("rejects an override for a mapping the catalog lacks", func() {
		c := smallCatalog()
		err := Apply(c, []Override{{Class: ClassNodeCluster, Name: "missing", Disable: "d", Evidence: "e"}})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("no such mapping"))
	})

	It("rejects a sumBy label that is not an identity label", func() {
		c := smallCatalog()
		err := Apply(c, []Override{{Class: ClassNodeCluster, Name: "m", SumBy: []string{"node"}, Reason: "r", Evidence: "e"}})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("not an identity label"))
	})
})

func overrideDoc(o Override) []byte {
	b, err := json.Marshal(map[string]any{"overrides": []Override{o}})
	Expect(err).ToNot(HaveOccurred())
	return b
}

func smallCatalog() *Catalog {
	fsys := fstest.MapFS{
		"prometheus-mappings.json": {Data: []byte(`{"mappings":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"` + ClassNodeCluster + `","resourceIdentityLabels":["cluster"],"promql":"x"}]}`)},
		"cluster-resource.json":    {Data: []byte(`{"performanceMeasureDefinitions":[{"performanceMeasureDefinitionId":"d1","measurementName":"m","measureObjectClass":"` + ClassNodeCluster + `"}]}`)},
		"node-cluster.json":        {Data: []byte(`{"performanceMeasureDefinitions":[]}`)},
		"physical-server.json":     {Data: []byte(`{"performanceMeasureDefinitions":[]}`)},
	}
	c, err := LoadFS(fsys)
	Expect(err).ToNot(HaveOccurred())
	return c
}
