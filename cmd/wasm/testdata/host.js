// The browser build as a JavaScript host uses it (host_test.go). What it prints is
// compared with host.txt.
//
//	node host.js ailang.wasm wasm_exec.js
const fs=require('fs'),path=require('path');
globalThis.require=require;globalThis.fs=fs;globalThis.path=path;globalThis.crypto??=require('crypto');
require(process.argv[3]);
const go=new Go();
const show=(n,v)=>console.log(n+' => '+(typeof v==='string'?v:JSON.stringify(v,(k,x)=>typeof x==='function'?'<fn>':k==='typeCheckMs'?undefined:k==='exports'?[...x].sort():x&&typeof x==='object'&&!Array.isArray(x)?Object.fromEntries(Object.entries(x).sort((a,b)=>a[0]<b[0]?-1:1)):x)));
const strip=s=>typeof s==='string'?s.replace(/\x1b\[[0-9;]*m/g,''):s;
(async()=>{
 const m=await WebAssembly.compile(fs.readFileSync(process.argv[2]));
 const inst=await WebAssembly.instantiate(m,go.importObject);
 go.run(inst); while(typeof ailangCallAsync==='undefined') await new Promise(r=>setTimeout(r,1));
 show('stdlib',ailangStdlibStatus());
 const L=(n,c)=>{const r=ailangLoadModule(n,c);show('load '+n,r);if(!r.success)throw new Error('load '+n)}, C=(...a)=>{const r=ailangCall(...a);show('call '+JSON.stringify(a),r);return r};
 const E=s=>show('eval '+s,strip(ailangEval(s)));
 L('app/a',`module app/a
import std/list (map, filter, foldl, length)
import std/string (toUpper)
export type Shape = Circle(float) | Box({w: int, h: int})
export func fib(n: int) -> int = if n < 2 then n else fib(n-1) + fib(n-2)
export func inc(x) = x + 1
export func up(s: string) -> string = toUpper(s)
export func sum(xs: [int]) -> int = foldl(\\a x. a + x, 0, xs)
export func area(r: {w: int, h: int}) -> int = r.w * r.h
export func shapes(n: int) -> [Shape] = [Circle(1.5), Box({w: n, h: 2})]
export func adder(n: int) -> (int -> int) = \\x. x + n
export func pair(n: int) -> {f: int -> int -> int, n: int} = {f: \\a. \\b. a * 10 + b + n, n: n}
export func bad(n: int) -> int = n / 0
export func loop(n: int, acc: int) -> int = if n == 0 then acc else loop(n-1, acc+n)
export func nothing(n: int) -> () = ()
export func maxOf(xs: [int]) -> Option[int] = match xs { [] => None, x :: _ => Some(x) }
`);
 L('app/a',fs.readFileSync(__filename,'utf8').match(/`(module app\/a[\s\S]*?)`/)[1].replace(/\\\\/g,'\\').replace(/export func maxOf.*\n/,''));
 C('app/a','fib',15);C('app/a','inc',1);C('app/a','inc',1.5);C('app/a','up','héy');C('app/a','sum',[1,2,3]);
 C('app/a','area',{h:3,w:2,z:9,a:1});C('app/a','area',{h:3});C('app/a','shapes',4);C('app/a','bad',1);C('app/a','nothing',1);C('app/a','loop',1000000,0);C('app/a','nope',1);
 const f=C('app/a','adder',5).result; show('js adder',f(10)); show('js adder again',f(11)); show('js adder none',f());
 const p=C('app/a','pair',7).result; show('js curried',p.f(1,2)); const g=p.f(3); show('js partial',typeof g==='function'?g(4):g);
 let held=[];
 ailangSetEffectHandler('Net',{httpGet:u=>'page '+u});ailangGrantCapability('Net');
 ailangSetEffectHandler('Stream',{connect:(u,c)=>({_ctor:'Ok',_fields:[{_ctor:'StreamConn',_fields:[1]}]}),onEvent:(c,h)=>{held.push(h);return null},transmit:(c,m)=>({_ctor:'Ok',_fields:[null]})});ailangGrantCapability('Stream');
 L('app/s',`module app/s
import std/net (httpGet)
import std/stream (connect, onEvent, StreamEvent, Message, Closed)
import std/io (println)
export func get(u: string) -> string ! {Net} = httpGet(u)
export func watch(n: int) -> int ! {Stream} = match connect("wss://x", {headers: []}) {
  Ok(c) => { onEvent(c, \\ev. match ev { Message(t) => t == "go", Closed(code, _) => code > n, _ => false }); 1 },
  Err(_) => 0 }
export func say(s: string) -> () ! {IO} = println(s)
`);
 C('app/s','get','u'); show('async get',await ailangCallAsync('app/s','get','v'));
 show('async watch',await ailangCallAsync('app/s','watch',10));
 for(const h of held){show('ev go',h({_ctor:'Message',_fields:['go']}));show('ev no',h({_ctor:'Message',_fields:['no']}));show('ev closed',h({_ctor:'Closed',_fields:[11,'x']}));}
 ailangSetEffectHandler('Net',{httpGet:async u=>{await new Promise(r=>setTimeout(r,5));return 'late '+u}});
 show('two async',await Promise.all([ailangCallAsync('app/s','get','1'),ailangCallAsync('app/s','get','2')]));
 const op=(o)=>ailangSetEffectHandler('Stream',o);
 L('app/n',`module app/n
import std/stream (connect, sseResponse, transmit, status, onEvent, StreamConn, Message, Open)
import std/result (Result)
func count(xs: [{name: string, value: string}]) -> int = match xs { [] => 0, _ :: t => 1 + count(t) }
export func ask(u: string) -> string ! {Stream} = match connect(u, {headers: []}) {
  Ok(c) => match sseResponse(c) { Ok(r) => "\${show(r.status)} \${show(count(r.headers))}", Err(e) => "err \${show(e)}" },
  Err(e) => "no connection \${show(e)}" }
export func post(n: int) -> string ! {Stream} = match connect("u", {headers: []}) { Ok(c) => { let _ = transmit(c, "m"); show(status(c)) }, Err(_) => "none" }
export func keep(n: int) -> int ! {Stream} = match connect("u", {headers: []}) { Ok(c) => { onEvent(c, \\ev. match ev { Message(t) => { let _ = transmit(c, "echo \${t}"); true }, _ => false }); n }, Err(_) => 0 }
`);
 const ok=v=>({_ctor:'Ok',_fields:[v]}), err=v=>({_ctor:'Err',_fields:[v]}), conn={_ctor:'StreamConn',_fields:[1]};
 const ask=async(n,r)=>{op({sse_response:()=>r});show(n,await ailangCallAsync('app/n','ask','x'))};
 const good={status:200,headers:[{name:'a',value:'b'}]};
 op({connect:()=>ok(conn)});
 await ask('head good',ok(good)); await ask('head extra',ok({aaa:1,...good,zzz:2,headers:[{value:'b',name:'a',kind:0}]})); await ask('head partial',ok({headers:[]}));
 await ask('head err',err({_ctor:'Timeout',_fields:['late']})); await ask('head wrong ctor',{_ctor:'Nope',_fields:[]}); await ask('head text','text'); await ask('head nothing',undefined); await ask('head promise',new Promise(r=>setTimeout(()=>r(ok(good)),3)));
 const sent=[]; op({send:(c,m)=>{sent.push([c,m]);return undefined},status:()=>({_ctor:'Open',_fields:[]})}); show('send',await ailangCallAsync('app/n','post',1));
 held=[]; show('keep',await ailangCallAsync('app/n','keep',3)); show('kept event',held.map(h=>h({_ctor:'Message',_fields:['hi']}))); show('sent',sent);
 op({connect:async()=>{throw new Error('down')}}); show('connect rejected',await ailangCallAsync('app/n','ask','x'));
 ailangSetEffectHandler('Net',{httpGet:async u=>{throw new Error('down')}});
 show('async rejected',await ailangCallAsync('app/s','get','v'));
 show('say',await ailangCallAsync('app/s','say','hello'));
 E(':import std/list (map)');E('map(\\x. x * 2)([1, 2, 3])');E('let k = 5');E('let sq = \\x. x * x');E('sq(k)');E(':import app/a');E('fib(10)');E('1/0');E('foo');E('adder(3)');
 show('evalAsync',strip(await ailangEvalAsync('fib(12)')));
 let steps=[]; ailangSetTraceHandler(e=>steps.push(e)); C('app/a','fib',3); ailangSetTraceHandler(null); show('traced',steps.length>0);
 ailangReset();E('k');E('1 + 1');
 process.exit(0);
})().catch(e=>{console.log('SCRIPT ERROR',e);process.exit(1)});
