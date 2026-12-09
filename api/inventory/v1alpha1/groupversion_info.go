/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

// Package v1alpha1 contains API Schema definitions for the oran v1alpha1 API group
// +kubebuilder:object:generate=true
// +groupName=ocloud.openshift.io
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	// GroupVersion is group version used to register these objects
	GroupVersion = schema.GroupVersion{Group: "ocloud.openshift.io", Version: "v1alpha1"}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

// addKnownTypes registers the types in this group-version with the given scheme.
func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion,
		&Inventory{}, &InventoryList{},
		&ResourcePool{}, &ResourcePoolList{},
		&OCloudSite{}, &OCloudSiteList{},
		&Location{}, &LocationList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}
