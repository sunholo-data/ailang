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
	}, true)
}

// registerRecordSort records info under its sort name and field-set key while
// preserving colliding record types in activeShadowedRecords (#2933). Named
// aliases take primary slot precedence over anonymous Record_* sorts, while
// multiple named aliases sharing a field set remain all reachable as candidates
// for type-directed disambiguation in recordForLiteralWithHint.
func registerRecordSort(info *RecordTypeInfo, isAlias bool) {
	if info == nil || activeRecordTypes == nil {
		return
	}
	key := strings.Join(info.FieldNames, ",")
	if activeFieldSetToSort != nil {
		if owner, taken := activeFieldSetToSort[key]; !taken {
			activeFieldSetToSort[key] = info.SortName
		} else if owner != info.SortName {
			if isAlias && strings.HasPrefix(owner, "Record_") {
				if prev := activeRecordTypes[owner]; prev != nil {
					appendShadowedRecord(key, prev)
				}
				activeFieldSetToSort[key] = info.SortName
			} else {
				appendShadowedRecord(key, info)
			}
		}
	}
	activeRecordTypes[info.SortName] = info
}

func appendShadowedRecord(key string, info *RecordTypeInfo) {
	if activeShadowedRecords == nil || info == nil {
		return
	}
	for _, existing := range activeShadowedRecords[key] {
		if existing.SortName == info.SortName {
			return
		}
	}
	activeShadowedRecords[key] = append(activeShadowedRecords[key], info)
}
