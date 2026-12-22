# usage: fetch-lines.sh OUTDIR PATH — one file per call; run at most 8 at a time
D=$1; f=$2; mkdir -p "$D/lines"; o="$D/lines/$(echo "$f" | tr / +).json"; [ -s "$o" ] && exit 0
code=$(curl -s -m 30 --retry 2 -G -w '%{http_code}' -o "$o.tmp" "https://sonarcloud.io/api/sources/lines" --data-urlencode "key=sunholo-data_ailang:$f" -d branch=dev -d from=1 -d to=5000)
if [ "$code" = 200 ]; then jq -c '[.sources[]|[.line,.scmDate,(.scmRevision//""|.[0:9]),(.lineHits//null)]]' "$o.tmp" > "$o" && rm -f "$o.tmp"; else echo "$code $f"; rm -f "$o.tmp"; fi
