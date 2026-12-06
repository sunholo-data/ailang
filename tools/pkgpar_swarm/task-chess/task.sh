# Task settings, sourced by pilot.sh.
NS=chess
APP=cli
RUN_HINT="The program is in cli/. It reads one command per line from standard input; run it inside cli/ with \`ailang run --caps IO --no-print --entry main cli.ail\`, for example \`printf 'perft 2\\nquit\\n' | ailang run --caps IO --no-print --entry main cli.ail\`."
VERIFY_HINT="Verify with the example in the request: feed its commands to the program and compare the answers with the expected ones, line by line."
ROLLBACK_KEEP=""
