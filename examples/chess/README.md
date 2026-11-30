# AILANG chess engine

Explore standard chess positions with an engine written in AILANG. The engine
uses immutable bitboards for move generation and fixed-depth alpha-beta
negamax for move selection. Equal scores retain the first move in the stable
search order. Search uses material and piece-square scores, capture ordering,
and a bounded quiescence search that includes legal evasions when in check.
The material values and positional priorities are based on Tomasz
Michniewski's [Simplified Evaluation Function](https://www.chessprogramming.org/Simplified_Evaluation_Function).
[Chatarunga](https://github.com/deedy/chess-chatarunga) inspired the showcase.

## Run from the repository root

```bash
ailang run --caps IO --no-print examples/chess/cli.ail
```

### Play a game

You play White from the starting position. Type a move in coordinate
notation and the engine replies with a depth-two search, which takes about a
second:

```text
move e2e4
engine plays b8c6
8  r . b q k b n r
...
white to move
```

Type `moves` to list your legal moves. Promotions add the piece letter, as in
`a7a8q`. Castling is the king's move, as in `e1g1`. To play Black, type
`engine` first and the engine moves for White. The CLI prints `check` and the
result of checkmate or stalemate. `new` resets the board.

| Command | Result |
| --- | --- |
| `move <uci>` | Play a legal move, then the engine replies for the other side. An illegal move leaves the position unchanged. |
| `engine` | The engine moves for the side to move. |
| `new` | Reset to the starting position. |
| `position <fen>` | Load a six-field FEN. An error preserves the current position. |
| `show` | Print the board and side to move. |
| `moves` | List legal moves using coordinate notation such as `e2e4` and `a7a8q`. |
| `go <depth>` | Search one to four plies and report best move, score and principal variation. |
| `perft <depth>` | Count legal move paths at depth zero to four. |
| `quit` | Exit. End of input also exits. |

The starting position is loaded on launch. `go` analyzes the current position
without changing it. `move` and `engine` change it, so a game continues from
whatever position is loaded, including one set with `position`. Scores are in centipawns from the side-to-move perspective, with
separate values for mate. A terminal position prints `bestmove -`.

On the strict bytecode VM a move takes about 0.2–0.5 s at depth two, 2 s at
depth three and 12–25 s at depth four. The evaluator is about eight times
slower. Each extra ply costs six to twelve times more. The engine covers checkmate
and stalemate. Draws that require game history or material adjudication,
including repetition and the fifty-move rule, are outside this showcase.

## Use it from a chess GUI (UCI)

`examples/chess/uci.sh` starts the engine as a UCI engine. Add it as a new
engine in Cute Chess, Arena, Banksia or any other UCI GUI by giving the full
path to `uci.sh`. GUIs started from the Dock do not inherit your shell's
`PATH`, so if the GUI reports that `ailang` is not found, set the engine's
environment variable `AILANG_BIN` to the output of `command -v ailang`. The
script runs the strict bytecode VM, which searches about eight times faster
than the evaluator.

It supports `uci`, `isready`, `ucinewgame`, `position startpos|fen <fen>
[moves ...]`, `go` and `quit`. The search depth is fixed: `go depth N` searches
N plies, clamped to one to four, and every other `go` form searches two
plies. It ignores clock limits, `go movetime` and `go infinite`. The search
finishes before `bestmove`, so `stop`, `setoption` and other unknown commands
are ignored. An illegal move in a `position` move list is reported as an
`info string` and the position stops before it. Scores are `cp` from the
side to move, or `mate N` in moves.

### Play in a browser

`examples/chess/web/` is a small UCI GUI for the browser. chess.js checks your
moves and detects the end of the game. A standard-library Python server passes
each position to `uci.sh` and shows the UCI exchange beside the board.

```bash
uv run --no-project examples/chess/web/server.py --port 8981
```

Open `http://127.0.0.1:8981/`. The server binds to loopback only. The page loads
chess.js 1.4.0 from jsDelivr, pinned with a subresource integrity hash.

Each engine move is appended to `~/Library/Logs/ailang-chess-games.jsonl`
(`--games-log` to change it): the moves so far, the depth, the engine's `info`
line, its `bestmove` and the seconds it took.

## Verify

Run the inline fixtures and board contracts on the checkout CLI.

```bash
for module in board fen movegen perft search uci; do
  ailang test "examples/chess/$module.ail" || exit 1
done
ailang verify examples/chess/board.ail
```

Z3 verifies the coordinate bounds for `coordToSq`, `fileOf` and `rankOf`.
It skips the `popcount` contract because its verifier cannot encode
`bitwiseXor_Int`. The board tests cover all 64 coordinate and bit-index
round trips.

The [published perft fixtures](https://www.chessprogramming.org/Perft_Results)
include Position 3 at depth two with 191 leaves and Position 4 at depth two
with 264 leaves. Use the pure `divide(position, depth)` entry point from
`perft.ail` in another AILANG module to inspect the count by root move.

Compare two evaluator runs and two strict VM runs for each fixture. The
first fixture tests `quit` by supplying a command after it. The second
fixture ends with a command whose final line has no newline. The third plays
moves against the engine and covers an illegal move, `new`, check, both
checkmates and stalemate. Run the UCI fixture the same way against `uci.ail`:
`replay-uci.txt` covers the handshake, castling and illegal moves in a move
list, clock-based and clamped `go`, mate scores, a bad FEN, ignored commands
and `quit`.

```bash
outputs=$(mktemp -d)
for fixture in replay replay-eof replay-play; do
  for trial in 1 2; do
    ailang run --caps IO --no-print examples/chess/cli.ail \
      < "examples/chess/$fixture.txt" > "$outputs/$fixture-eval$trial" || exit 1
    ailang run --strict-bytecode --caps IO --no-print examples/chess/cli.ail \
      < "examples/chess/$fixture.txt" > "$outputs/$fixture-vm$trial" || exit 1
  done
  for trial in eval2 vm1 vm2; do
    diff -u "$outputs/$fixture-eval1" "$outputs/$fixture-$trial" || exit 1
  done
done
rm -r "$outputs"
```

## Perft timings

Use Bash's `time -p` to record wall-clock time separately from the result.

```bash
for depth in 3 4; do
  time -p env GOMAXPROCS=2 ailang run --entry startCount --args-json "$depth" examples/chess/perft.ail
  time -p env GOMAXPROCS=2 ailang run --strict-bytecode --entry startCount --args-json "$depth" examples/chess/perft.ail
done
```

Measured on 2026-11-28 in a Linux x86-64 container on an Intel Xeon 2.00 GHz
host. The perft source is commit `78afd8dbf5e12c3573c22536bce2afb8499959b8`.
The checkout-built CLI reports `AILANG dev`, commit
`3185145fed277dfc9e3c8fb185d71c66ad901e50`. Runs used `GOMAXPROCS=2`,
overlapped with other verification, and include CLI startup and module loading.

| Runtime | Depth | Leaves | Wall seconds | Leaves/sec |
| --- | ---: | ---: | ---: | ---: |
| Evaluator | 3 | 8,902 | 10.98 | 811 |
| Evaluator | 4 | 197,281 | 143.70 | 1,373 |
| Strict bytecode VM | 3 | 8,902 | 3.40 | 2,618 |
| Strict bytecode VM | 4 | 197,281 | 16.81 | 11,736 |
