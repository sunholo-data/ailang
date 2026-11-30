### Added — play a game against the chess example

`examples/chess/cli.ail` gains `move <uci>`, `engine` and `new`. `move e2e4` plays a legal move and the
engine replies with a depth-two search (about a second). `engine` makes the engine move for the side to
move, so you can play Black. The CLI reports check, checkmate and stalemate. The commands are a
human interface, not the UCI protocol. A new replay fixture,
`examples/chess/replay-play.txt`, is byte-identical across evaluator and strict-VM runs.
