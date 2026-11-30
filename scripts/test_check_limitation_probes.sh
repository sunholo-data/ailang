#!/bin/bash
# Self-test for check_limitation_probes.sh (bash 3.2). A fake `ailang` prints fixed
# text, so each failure mode is exercised without a real binary or z3.
set -u
GATE="${LIMITS_GATE:-$(cd "$(dirname "$0")" && pwd)/check_limitation_probes.sh}"
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
pass=0; failn=0
mk() { # build a fixture tree; $1 = fake ailang output
	rm -rf "$T/r"; mkdir -p "$T/r/docs/docs/reference" "$T/r/docs/limitation_probes"
	printf '| A | B | C |\n|---|---|---|\n| **Row one** | x | y |\n| **Row two** | x | y |\n' >"$T/r/docs/LIMITATIONS.md"
	printf '| A | B | C |\n|---|---|---|\n| **Site one** | x | y |\n' >"$T/r/docs/docs/reference/limitations.md"
	printf -- '-- limitation: Row one\n-- site: Site one\n-- cmd: check\n-- expect: CODE_123\nmodule m\n' >"$T/r/docs/limitation_probes/one.ail"
	printf 'root|Row two|not probeable\n' >"$T/r/docs/limitation_probes/UNPROBED.txt"
	printf '#!/bin/sh\necho "%s"\n' "$1" >"$T/fake"; chmod +x "$T/fake"
}
expect() { # name, want-exit (0|1), want-substring
	out=$(LIMITS_ROOT="$T/r" /bin/bash "$GATE" --ailang "$T/fake" 2>&1); rc=$?
	if [ "$rc" = "$2" ] && printf '%s' "$out" | grep -qF -- "$3"; then pass=$((pass+1)); echo "ok   $1"
	else failn=$((failn+1)); echo "FAIL $1 (rc=$rc, wanted $2 + '$3')"; printf '%s\n' "$out" | sed 's/^/     /'; fi
}
mk "Error CODE_123 here";                                   expect "reproducing probe passes" 0 "0 failure(s)"
mk "fixed now";                                             expect "lifted limitation fails" 1 "NO LONGER REPRODUCES"
mk "CODE_123"; printf '| **Row three** | x | y |\n' >>"$T/r/docs/LIMITATIONS.md"
                                                            expect "unprobed, unlisted row fails" 1 "row 'Row three' has no probe"
mk "CODE_123"; printf 'root|Gone row|x\n' >>"$T/r/docs/limitation_probes/UNPROBED.txt"
                                                            expect "stale exemption fails" 1 "lists 'root|Gone row'"
mk "CODE_123"; sed -i.bak 's/Row one/Row renamed/' "$T/r/docs/LIMITATIONS.md"
                                                            expect "probe for a renamed row fails" 1 "names row 'Row one'"
mk "CODE_123"; printf -- '-- limitation: Row one\nmodule m\n' >"$T/r/docs/limitation_probes/bad.ail"
                                                            expect "malformed header fails" 1 "probe header needs"
mk "CODE_123 and NEW_BEHAVIOUR"; printf -- '-- absent: NEW_BEHAVIOUR\n' >>"$T/r/docs/limitation_probes/one.ail"
                                                            expect "absent line now printed fails" 1 "now prints: NEW_BEHAVIOUR"
mk "CODE_123"; printf -- '-- absent: NEW_BEHAVIOUR\n' >>"$T/r/docs/limitation_probes/one.ail"
                                                            expect "absent line still absent passes" 0 "0 failure(s)"
echo "limitation-probe gate self-test: $pass passed, $failn failed"
[ "$failn" = 0 ]
