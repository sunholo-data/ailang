"""Instrument only the pinned verification checkout to count bitwise fallback definitions."""

import sys
from pathlib import Path

source = Path(sys.argv[1]) / "internal/smt/callee_resolver.go"
text = source.read_text()
branch = "\t\tif !encodable && !unrollSelf {\n"
diagnostic = """			before := len(defs)
			defer func(blocker string) {
				if len(defs) <= before || defs[before].Name != calleeName {
					return
				}
				def := defs[before]
				kind := "contract"
				if def.Opaque != "" {
					kind = "opaque"
				}
				switch blocker {
				case "bitwiseAnd_Int", "bitwiseOr_Int", "bitwiseXor_Int", "bitwiseNot_Int",
					"shiftLeft_Int", "shiftRight_Int", "shiftRightLogical_Int":
					fmt.Fprintf(os.Stderr, "BITOPS_CALLEE\\t%s\\t%s\\t%s\\t%s\\n",
						funcName, def.Name, kind, blocker)
				}
			}(firstUnencodableBuiltin(calleeBody))
"""
if text.count(branch) != 1 or '"os"' in text:
    raise SystemExit("Expected the uninstrumented pinned callee resolver")
source.write_text(text.replace('"fmt"', '"fmt"\n\t"os"').replace(branch, branch + diagnostic))
