package smt

import "strings"

type pendingDecl struct {
	sortName string
	decl     string
}

func registerRecordAlias(aliasName string, fieldSorts map[string]string) {
	fieldNames := SortedFieldNamesStr(fieldSorts)
	registerRecordSort(&RecordTypeInfo{
		SortName:   aliasName,
		CtorName:   RecordConstructorName(aliasName),
		FieldNames: fieldNames,
		FieldSorts: fieldSorts,
	})
}

// registerRecordSort adds info to activeRecordTypes and claims its field-name
// key in activeFieldSetToSort only when no earlier sort already owns that key.
// Keeping every registered sort in activeRecordTypes lets recordCandidatesForFields
// see all sorts sharing a field set (including two named record aliases).
func registerRecordSort(info *RecordTypeInfo) {
	if info == nil || activeRecordTypes == nil {
		return
	}
	if _, seen := activeRecordTypes[info.SortName]; seen {
		return
	}
	activeRecordTypes[info.SortName] = info
	if activeFieldSetToSort == nil {
		return
	}
	key := strings.Join(info.FieldNames, ",")
	if _, taken := activeFieldSetToSort[key]; !taken {
		activeFieldSetToSort[key] = info.SortName
	}
}
