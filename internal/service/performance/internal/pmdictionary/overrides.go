/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package pmdictionary

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

// overridesFile is the reviewed change set applied on top of the catalog.
const overridesFile = "data/overrides.json"

// Override changes one mapping. Exactly one of SumBy or Disable must be set.
type Override struct {
	Class    string   `json:"class"`
	Name     string   `json:"name"`
	SumBy    []string `json:"sumBy,omitempty"`
	Disable  string   `json:"disable,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Evidence string   `json:"evidence"`
}

// DefaultOverrides returns the embedded overrides.
func DefaultOverrides() ([]Override, error) {
	b, err := fs.ReadFile(embedded, overridesFile)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", overridesFile, err)
	}
	return Parse(b)
}

// Parse decodes and validates an overrides document.
func Parse(b []byte) ([]Override, error) {
	var doc struct {
		Overrides []Override `json:"overrides"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("parse overrides: %w", err)
	}
	for _, o := range doc.Overrides {
		if err := o.validate(); err != nil {
			return nil, err
		}
	}
	return doc.Overrides, nil
}

func (o Override) validate() error {
	id := o.Class + "/" + o.Name
	switch {
	case o.Class == "" || o.Name == "":
		return errors.New("override needs class and name")
	case (len(o.SumBy) > 0) == (o.Disable != ""):
		return fmt.Errorf("override %s: set exactly one of sumBy or disable", id)
	case o.Evidence == "":
		return fmt.Errorf("override %s: evidence is required", id)
	case len(o.SumBy) > 0 && o.Reason == "":
		return fmt.Errorf("override %s: reason is required for sumBy", id)
	}
	return nil
}

// Apply changes the catalog in place. It fails if an override names a mapping
// the catalog does not have, so stale overrides are caught when the catalog is
// refreshed.
func Apply(c *Catalog, overrides []Override) error {
	for _, o := range overrides {
		if err := o.validate(); err != nil {
			return err
		}
		m, ok := c.ByName(o.Class, o.Name)
		if !ok {
			return fmt.Errorf("override %s/%s: no such mapping in catalog", o.Class, o.Name)
		}
		if len(o.SumBy) > 0 {
			for _, l := range o.SumBy {
				if !slices.Contains(m.IdentityLabels, l) {
					return fmt.Errorf("override %s/%s: sumBy label %q is not an identity label", o.Class, o.Name, l)
				}
			}
			m.SumBy = append([]string(nil), o.SumBy...)
		}
		if o.Disable != "" {
			m.Disabled = o.Disable
		}
	}
	return nil
}
