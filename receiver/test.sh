#!/bin/sh
# Checks the receiver on Cloudflare's own runtime, on this machine only: sh test.sh   (needs npx and curl)
cd "$(dirname "$0")" || exit 1
dir=$(mktemp -d); port=8799; w="npx --yes wrangler@4"
$w d1 execute duskgrass-usage --local --persist-to "$dir" --file schema.sql >/dev/null || exit 1
$w dev --port $port --persist-to "$dir" --test-scheduled >"$dir/dev.log" 2>&1 & dev=$!
trap 'kill $dev; rm -rf "$dir"' EXIT
for i in $(seq 60); do curl -s -o /dev/null "http://127.0.0.1:$port/" && break; sleep 1; done
bad=0
good='{"build":"0a1b2c3d","windows":"Windows 11, build 26100","days":6,"used":[{"name":"open.settings","n":14}],"faults":[{"name":"page:page.js:120","n":3}],"times":[{"name":"start.page","n":8,"avgMs":400,"maxMs":2300,"slow":2}]}'
check() { # name, wanted status, curl arguments
  name=$1; want=$2; shift 2; got=$(curl -s -o /dev/null -w '%{http_code}' "$@")
  if [ "$got" = "$want" ]; then echo "ok    $name"; else echo "WRONG $name: $got"; bad=1; fi
}
post() { check "$1" "$2" -H 'Content-Type: application/json' --data-binary "$3" "http://127.0.0.1:$port/usage"; }
rows() { $w d1 execute duskgrass-usage --local --persist-to "$dir" --json --command "$1" 2>/dev/null; }
post "a summary is taken" 204 "$good"
[ -n "$1" ] && post "the summary the program itself made is taken" 204 "@$1"
post "an extra field is refused" 400 "$(printf '%s' "$good" | sed 's/"days":6/"days":6,"pc":"KIM-DESKTOP"/')"
post "free words in a name are refused" 400 "$(printf '%s' "$good" | sed 's/open.settings/Kim tax file/')"
post "words for a number are refused" 400 "$(printf '%s' "$good" | sed 's/"n":14/"n":"kim"/')"
post "what is not JSON is refused" 400 "hello"
head -c 40000 /dev/zero | tr '\0' 'a' >"$dir/big"
post "too much is refused" 413 "@$dir/big"
check "there is nothing to read" 405 "http://127.0.0.1:$port/usage"
check "and no other page" 404 "http://127.0.0.1:$port/"
rows "SELECT * FROM usage" | grep -q 'KIM\|Kim' && { echo "WRONG a refused message was kept"; bad=1; }
rows "INSERT INTO usage VALUES ('2000-01-01', '{}')" >/dev/null
check "the daily clearing runs" 200 "http://127.0.0.1:$port/__scheduled?cron=17+3+*+*+*"
left=$(rows "SELECT COUNT(*) AS n FROM usage WHERE day < '2001-01-01'" | grep -o '"n": *[0-9]*')
case $left in *0) echo "ok    old ones are dropped";; *) echo "WRONG old ones stay: $left"; bad=1;; esac
exit $bad
