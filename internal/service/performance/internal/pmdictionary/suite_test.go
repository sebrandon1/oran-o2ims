/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package pmdictionary

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestPMDictionary(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Performance Measure Dictionary Suite")
}
