/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package evaluator

import (
	"errors"
	"math"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/openshift-kni/oran-o2ims/internal/service/performance/internal/pmdictionary"
	"github.com/openshift-kni/oran-o2ims/internal/service/performance/internal/thanos"
)

func sample(labels map[string]string, value float64, at time.Time) thanos.Sample {
	return thanos.Sample{Labels: labels, Value: value, Timestamp: at}
}

var _ = Describe("Normalize", func() {
	at := time.Unix(1796072400, 0)
	clusterMapping := &pmdictionary.Mapping{
		DefinitionID:   "d1",
		Class:          pmdictionary.ClassNodeCluster,
		IdentityLabels: []string{"cluster"},
	}

	It("keeps one series per identity and deduplicates equal copies", func() {
		series, diags, err := Normalize(clusterMapping, "count", []thanos.Sample{
			sample(map[string]string{"cluster": "a"}, 1, at),
			sample(map[string]string{"cluster": "a"}, 1, at.Add(time.Minute)),
		}, Options{})
		Expect(err).ToNot(HaveOccurred())
		Expect(series).To(HaveLen(1))
		Expect(series[0].Timestamp).To(Equal(at.Add(time.Minute)))
		Expect(diags).To(ContainElement(HaveField("Code", DiagDeduplicated)))
	})

	It("rejects conflicting duplicates", func() {
		_, _, err := Normalize(clusterMapping, "count", []thanos.Sample{
			sample(map[string]string{"cluster": "a"}, 1, at),
			sample(map[string]string{"cluster": "a"}, 2, at),
		}, Options{})
		Expect(errors.Is(err, ErrAmbiguousSeries)).To(BeTrue())
	})

	It("drops non-finite values and series missing an identity label", func() {
		series, diags, err := Normalize(clusterMapping, "count", []thanos.Sample{
			sample(map[string]string{"cluster": "a"}, 1, at),
			sample(map[string]string{"cluster": "b"}, math.NaN(), at),
			sample(map[string]string{"node": "n1"}, 3, at),
		}, Options{})
		Expect(err).ToNot(HaveOccurred())
		Expect(series).To(HaveLen(1))
		Expect(diags).To(ContainElement(HaveField("Code", DiagNonFinite)))
		Expect(diags).To(ContainElement(HaveField("Code", DiagMissingID)))
	})

	It("converts percent to ratio", func() {
		series, diags, err := Normalize(clusterMapping, "percent", []thanos.Sample{
			sample(map[string]string{"cluster": "a"}, 50, at),
		}, Options{Convention: ConventionPercentToRatio})
		Expect(err).ToNot(HaveOccurred())
		Expect(series[0].Value).To(Equal(0.5))
		Expect(series[0].ReportedUnit).To(Equal("ratio"))
		Expect(diags).To(ContainElement(HaveField("Code", DiagUnitConverted)))
	})

	It("marks an out-of-range value suspect", func() {
		series, diags, err := Normalize(clusterMapping, "boolean", []thanos.Sample{
			sample(map[string]string{"cluster": "a"}, 2, at),
		}, Options{})
		Expect(err).ToNot(HaveOccurred())
		Expect(series[0].Suspect).To(BeTrue())
		Expect(diags).To(ContainElement(HaveField("Code", DiagOutOfRange)))
	})

	It("excludes identity, forwarding and fixed-matcher labels from dimensions", func() {
		m := &pmdictionary.Mapping{
			Class:          pmdictionary.ClassNodeCluster,
			IdentityLabels: []string{"cluster"},
			DimensionPolicy: &pmdictionary.DimensionPolicy{
				Mode: pmdictionary.DimensionModePreserveAll,
			},
			FixedMatchers: map[string]string{"resource": "cpu"},
		}
		series, _, err := Normalize(m, "count", []thanos.Sample{
			sample(map[string]string{
				"cluster": "a", "__name__": "x", ClusterIDLabel: "id",
				"tenant_id": "t", "resource": "cpu", "device": "eth0",
			}, 1, at),
		}, Options{})
		Expect(err).ToNot(HaveOccurred())
		Expect(series[0].Dimensions).To(Equal(map[string]string{"device": "eth0"}))
	})
})
