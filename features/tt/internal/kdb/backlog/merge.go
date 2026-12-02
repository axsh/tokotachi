package backlog

import "strings"

// MergeSummary is the summary of a merge (the data member of the merge output).
type MergeSummary struct {
	DataBefore    int `json:"data_before"`
	TmpCount      int `json:"tmp_count"`
	Count         int `json:"count"`
	Collapsed     int `json:"collapsed"`
	ConflictCount int `json:"conflict_count"` // len(Conflicts) + len(FileNameConflicts)
	// Conflicts lists the uuids that carry different content on the two sides.
	Conflicts []string `json:"conflicts"`
	// FileNameConflicts lists file_name values used by different uuids (ignoring case).
	FileNameConflicts []FileNameConflict `json:"file_name_conflicts"`
	Prefer            string             `json:"prefer"`
}

// MergeRecords unions data and tmp records by uuid. With prefer "tmp" or "data" the
// preferred side wins for every uuid present on both sides (this resolves uuid
// conflicts only; a file_name used by different uuids stays a conflict). After
// collapsing identical duplicates, the result is sorted unless conflicts remain.
func MergeRecords(data, tmp []Record, prefer string) ([]Record, MergeSummary, error) {
	if prefer != "" && prefer != "tmp" && prefer != "data" {
		return nil, MergeSummary{}, usageErr("--prefer must be tmp or data")
	}
	uuidSet := func(recs []Record) map[string]bool {
		set := map[string]bool{}
		for _, r := range recs {
			if r.UUID != "" {
				set[strings.ToLower(r.UUID)] = true
			}
		}
		return set
	}
	tmpUUIDs, dataUUIDs := uuidSet(tmp), uuidSet(data)
	merged := make([]Record, 0, len(data)+len(tmp))
	for _, r := range data {
		if prefer == "tmp" && tmpUUIDs[strings.ToLower(r.UUID)] {
			continue
		}
		merged = append(merged, r)
	}
	for _, r := range tmp {
		if prefer == "data" && dataUUIDs[strings.ToLower(r.UUID)] {
			continue
		}
		merged = append(merged, r)
	}
	merged, collapsed, conflicts := Collapse(merged)
	nameConflicts := FileNameConflicts(merged)
	if len(conflicts)+len(nameConflicts) == 0 {
		merged = SortRecords(merged)
	}
	if merged == nil {
		merged = []Record{}
	}
	if conflicts == nil {
		conflicts = []string{}
	}
	if nameConflicts == nil {
		nameConflicts = []FileNameConflict{}
	}
	sum := MergeSummary{
		DataBefore: len(data), TmpCount: len(tmp), Count: len(merged), Collapsed: collapsed,
		ConflictCount: len(conflicts) + len(nameConflicts), Conflicts: conflicts,
		FileNameConflicts: nameConflicts, Prefer: prefer,
	}
	return merged, sum, nil
}

// MergeFiles merges the tmp dump and the data array file into outPath (the data
// file). The merged array is written even when conflicts remain; in that case
// ErrMergeConflict is returned together with the summary.
func MergeFiles(tmpPath, dataPath, outPath, prefer string) (MergeSummary, error) {
	tmpRecs, err := ReadRecords(tmpPath)
	if err != nil {
		return MergeSummary{}, err
	}
	dataRecs, err := ReadRecords(dataPath)
	if err != nil {
		return MergeSummary{}, err
	}
	merged, sum, err := MergeRecords(dataRecs, tmpRecs, prefer)
	if err != nil {
		return MergeSummary{}, err
	}
	if err := WriteRecords(outPath, merged); err != nil {
		return MergeSummary{}, err
	}
	if sum.ConflictCount > 0 {
		return sum, ErrMergeConflict
	}
	return sum, nil
}
