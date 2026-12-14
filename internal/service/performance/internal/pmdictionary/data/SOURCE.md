# Catalog provenance

The JSON files in `data/` are the performance measure catalog from
[openshift-kni/oran-o2ims#5313](https://github.com/openshift-kni/oran-o2ims/pull/5313),
copied verbatim from that pull request's head commit
`b6b8da91f050624b3f7683501a09f6f934d5649f`, directory
`docs/proposals/o2-ims-performance/performance-dictionaries/`:

- `prometheus-mappings.json`
- `cluster-resource.json`
- `node-cluster.json`
- `physical-server.json`

`pmdictionary.SourceCommit` records the same commit. When #5313 merges or the
catalog changes, refresh these four files together and update both places; the
loader rejects a mapping whose definition is missing, so the files must stay in
sync. Measure object classes in this catalog are fully qualified names
(`oran.o2ims.cluster.NodeCluster`, `oran.o2ims.cluster.ClusterResource`,
`oran.o2ims.resource.Resource`).
