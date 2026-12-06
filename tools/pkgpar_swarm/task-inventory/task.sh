# Task settings, sourced by pilot.sh.
NS=inv
APP=report
RUN_HINT="The program runs with \`ailang run --caps IO,FS --entry main main.ail\` inside report/, reading report/input.csv."
VERIFY_HINT="Verify with the example in the request: write its input to report/input.csv and run the program."
ROLLBACK_KEEP="input.csv" # the oracle writes it into the program's directory
