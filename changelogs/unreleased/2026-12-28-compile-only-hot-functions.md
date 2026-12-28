### Changed — `AILANG_COMPILE=on` compiles only the functions in which a program spends its time

Until now everything that could be compiled was compiled once a program had made 20,000 calls. In a large program that cost far
more than it gave: `docparse` compiled 535 functions, used almost none, and took about 75 ms longer. Now the VM looks at what is
running once in every 251 calls, and compiles a function that has been busy when it is called again, with the functions it calls.
A program that would compile many functions must run longer first.
Programs that gained before still do. Results and errors do not depend on when something is compiled. `AILANG_COMPILE` stays off
by default, and `always` still compiles everything before the first call.
