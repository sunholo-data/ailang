package types

import "sort"

// CoreTypeChecker setters added by M-V1-NOMINAL-TYPE-IDENTITY (kept apart from
// typechecker_core.go, which is at the file-size limit).

// SetConstructorModules sets constructor → defining module of its ADT, the
// module half of SetConstructorTypes (M-V1-NOMINAL-TYPE-IDENTITY).
func (tc *CoreTypeChecker) SetConstructorModules(mods map[string]string) {
	tc.ctorADTModule = mods
}

// RegisterNewtypeADT marks an alias key as a single-constructor ADT wrapping a
// record (M-STREAM-DX/M4): it expands only against a record, never against
// another type constructor (M-V1-NOMINAL-TYPE-IDENTITY).
func (tc *CoreTypeChecker) RegisterNewtypeADT(key string) {
	if tc.newtypes == nil {
		tc.newtypes = make(map[string]bool)
	}
	tc.newtypes[key] = true
}

// lookupADTConstructors returns the sorted list of constructor names registered
// for the nominal ADT (adtModule, adtName) (#2301). Returns nil if unknown.
//
// M-MATCH-ADT-XCHECK (v0.18.10): used by NewMatchForeignConstructorError
// to enumerate the valid constructors of both the scrutinee's ADT and the
// foreign constructor's ADT in the error message.
func (tc *CoreTypeChecker) lookupADTConstructors(adtModule, adtName string) []string {
	var out []string
	wantKey := NominalKey(adtModule, adtName)
	for ctor, adt := range tc.constructorTypes {
		if NominalKey(tc.ctorADTModule[ctor], adt) == wantKey {
			out = append(out, ctor)
		}
	}
	// M-MATCH-XCHECK-ERROR-QUALITY: fall back to the transitive diagnostic map
	// only when the primary scan found nothing for this nominal ADT.
	if len(out) == 0 {
		for ctor, adt := range tc.diagnosticCtorTypes {
			if adt == adtName {
				out = append(out, ctor)
			}
		}
	}
	sort.Strings(out)
	return out
}
