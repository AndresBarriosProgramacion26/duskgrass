package hosting

// What the server's shell runs. Everything a service has is in ~/duskgrass-services/<id>: data (its own settings and
// database), files (the person's), backups (a restic repository, so that each one only adds what changed). Docker or
// Podman runs it as the person's own account, so the person can read,
// copy and delete all of it without being root.

const head = `set -u
umask 077
say() { echo "host $*"; }
E=
for e in docker podman; do if command -v "$e" >/dev/null 2>&1; then E=$e; break; fi; done
[ -n "$E" ] || { say noengine; exit 0; }
"$E" info >/dev/null 2>&1 || { say noaccess; exit 0; }
R="$HOME/duskgrass-services"
busy() { say busy; }
pick() {
  D="$R/$ID"; C="duskgrass-$ID"; LOCK="$R/.$ID.lock"
  mkdir -p "$R"
  # a lock is left behind for good only by a restart of the server, or by something stuck for half a day
  boot=$(cat /proc/sys/kernel/random/boot_id 2>/dev/null)
  mkdir "$LOCK" 2>/dev/null || [ "$(cat "$LOCK.boot" 2>/dev/null || echo "$boot")" != "$boot" ] || [ -n "$(find "$LOCK" -maxdepth 0 -mmin +720)" ] || { busy; exit 0; }
  echo "$boot" > "$LOCK.boot"
  was=0
  trap '[ "$was" = 1 ] && "$E" start "$C" >/dev/null 2>&1; rmdir "$LOCK" 2>/dev/null' EXIT
  trap 'exit 1' HUP INT TERM
}
one() {
  D="$R/$ID"; s=none; kb=0; r=0
  [ -d "$D" ] && { s=kept; kb=$(du -sk "$D" 2>/dev/null | cut -f1); }
  st=$("$E" container inspect -f '{{.State.Status}}' "duskgrass-$ID" 2>/dev/null) && s=$st
  [ -e "$D/reach" ] && r=1
  n=0; crontab -l 2>/dev/null | grep -q "# duskgrass $ID\$" && n=1
  last=$(cat "$D/timed-last" 2>/dev/null)
  say svc "$ID" "$s" "${kb:-0}" "$r" "$n" $last
  for b in $(sort -r "$D/backups/list" 2>/dev/null | head -n 10); do say backup "$ID" "$b"; done
}
there() { "$E" container inspect "$C" >/dev/null 2>&1; } # a network has the same name
running() { [ "$("$E" inspect -f '{{.State.Status}}' "$C" 2>/dev/null)" = running ]; }
who() {
  U="$(id -u):$(id -g)"; NS=
  if [ "$E" = podman ]; then [ "$(id -u)" = 0 ] || NS=--userns=keep-id
  elif "$E" info -f '{{.SecurityOptions}}' 2>/dev/null | grep -q rootless; then U=0:0
  fi
  if [ "$U" = 0:0 ] && [ "$E" = docker ] && ! "$E" info -f '{{.SecurityOptions}}' 2>/dev/null | grep -q rootless; then U=1000:1000; fi
}
own() { if [ "$U" = 1000:1000 ] && [ "$(id -u)" = 0 ]; then chown 1000:1000 "$D"; chown -R 1000:1000 "$D/data" "$D/files" "$D/cache" 2>/dev/null; fi; }
run_with() {
  set -- "$@" "$use" $COMMAND
  [ -e "$D/env" ] && set -- --env-file "$D/env" "$@"
  if [ -e "$D/reach" ] && [ "$SYNC" != 0 ]; then set -- -p "$SYNC:$SYNC/tcp" -p "$SYNC:$SYNC/udp" "$@"; fi
  "$E" network inspect "$C" >/dev/null 2>&1 || "$E" network create "$C" >/dev/null 2>&1 || return 1
  # a desktop image starts as root and becomes the person's account itself; a rootless engine's root already is that
  if [ "$DESK" = 1 ]; then
    P=${U%:*}; G=${U#*:}; [ -n "$NS" ] && { P=0; G=0; }
    set -- -e "PUID=$P" -e "PGID=$G" "$@"; as=
  else as="$NS --user $U"; fi
  "$E" run -d --name "$C" --network "$C" --label duskgrass=service --restart unless-stopped $as --cap-drop ALL $CAPS \
    --security-opt no-new-privileges --memory "$MEM" -p "127.0.0.1:$PORT:$INSIDE" "$@" >/dev/null 2>&1
}
answers() {
  i=0
  while [ $i -lt 90 ]; do
    running || return 1
    if command -v curl >/dev/null 2>&1; then curl -s -o /dev/null --max-time 3 "http://127.0.0.1:$PORT/" && return 0
    elif command -v wget >/dev/null 2>&1; then { wget -q -O /dev/null -T 3 "http://127.0.0.1:$PORT/" || [ $? = 6 ]; } && return 0
    else sleep 8; running; return; fi
    sleep 1; i=$((i+1))
  done
  return 1
}
up() {
  use=$1; who; own
  "$E" rm -f "$C" >/dev/null 2>&1
  # a name of its own, so that it stays findable once a newer download has taken its other name
  mounts && answers && { echo "$use" > "$D/image"; "$E" tag "$use" "duskgrass-kept/$ID:now" >/dev/null 2>&1; return 0; }
  "$E" rm -f "$C" >/dev/null 2>&1; return 1
}
used() { cat "$D/image" 2>/dev/null || echo "$IMG"; }
# restic reads and writes only this service's folder, with no network at all
vault() {
  "$E" run --rm --network none $NS --user "$U" --cap-drop ALL --security-opt no-new-privileges -e TZ=UTC -v "$D:/d" \
    --entrypoint /usr/bin/restic "$RESTIC" -r /d/backups/repo --password-file /d/backups/key --no-cache "$@"
}
index() {
  vault snapshots --compact 2>/dev/null | awk '$1 ~ /^[0-9a-f]{8}$/ { d=$2; gsub("-","",d); t=$3; gsub(":","",t); print d "-" t "-" $5 "-" $1 }' > "$D/backups/list.new" && mv "$D/backups/list.new" "$D/backups/list"
}
# room says whether there is space for so many KB and a gigabyte more, so that a backup never fills the server's disk
room() { [ "$(df -Pk "$D" | awk 'NR==2 { print $4 }')" -gt "$(($1 + MINFREE))" ]; }
size() { t=0; for k in $KEPT; do n=$(du -sk "$D/$k" 2>/dev/null | cut -f1); t=$((t + ${n:-0})); done; echo "$t"; }
pack() {
  why=nopack; who
  mkdir -p "$D/backups" "$D/data" "$D/files"
  [ -s "$D/backups/key" ] || head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$D/backups/key"
  own
  if [ "$U" = 1000:1000 ] && [ "$(id -u)" = 0 ]; then chown -R 1000:1000 "$D/backups"; fi
  if [ -e "$D/backups/repo/config" ]; then room 0 || { why=nospace; return 1; }
  else room "$(size)" || { why=nospace; return 1; }; vault init >/dev/null 2>&1 || return 1; fi
  vault unlock --remove-all >/dev/null 2>&1 # one left by a run that was cut off; ours above keeps two from running at once
  set -- "$1"; for k in $KEPT; do set -- "$@" "/d/$k"; done
  t=$1; shift
  vault backup --host duskgrass --tag "$t" $SKIP "$@" >/dev/null 2>&1 || return 1
  index
}
unpack() {
  id=${1##*-}
  room "$(size)" || return 1
  who; rm -rf "$D/.new"; mkdir "$D/.new" || return 1
  if [ "$U" = 1000:1000 ] && [ "$(id -u)" = 0 ]; then chown 1000:1000 "$D/.new"; fi
  vault restore "$id:/d" --target /d/.new >/dev/null 2>&1 || { rm -rf "$D/.new"; return 1; }
  for k in $KEPT; do [ -d "$D/.new/$k" ] || { rm -rf "$D/.new"; return 1; }; done
  rm -rf "$D/.old"; mkdir "$D/.old"
  for k in $KEPT; do mv "$D/$k" "$D/.old/$k" 2>/dev/null; mv "$D/.new/$k" "$D/$k"; done
  rm -rf "$D/.new" "$D/.old"
}
has() { grep -qx "$1" "$D/backups/list" 2>/dev/null; }
# tab is the account's own crontab. It fails when it can't be read, so that it is never written over blindly.
tab() {
  if out=$(crontab -l 2>"$R/.cron-err"); then printf '%s' "$out"; return 0; fi
  grep -qi 'no crontab' "$R/.cron-err"
}
untime() {
  command -v crontab >/dev/null 2>&1 || return 0
  cur=$(tab) || return 1
  printf '%s\n' "$cur" | grep -q "# duskgrass $ID\$" || return 0
  printf '%s\n' "$cur" > "$R/crontab-before"
  printf '%s\n' "$cur" | grep -v "# duskgrass $ID\$" | crontab - && rm -f "$D/timed.sh" "$D/timed-last"
}
`

// add keeps what an earlier one left, and makes a first sign-in that nobody else knows.
const add = `there && { say exists; exit 0; }
use=$(used); who
"$E" image inspect "$use" >/dev/null 2>&1 || "$E" pull "$use" >/dev/null 2>&1 || { say nodownload; exit 0; }
"$E" image inspect "$RESTIC" >/dev/null 2>&1 || "$E" pull "$RESTIC" >/dev/null 2>&1 || { say nodownload; exit 0; }
mkdir -p "$D/data" "$D/files" "$D/cache" "$D/backups"
if [ "$ID" = files ] || [ "$ID" = sync ] || [ "$ID" = photos ] || [ "$DESK" = 1 ]; then
  [ -s "$D/password" ] || head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$D/password"
fi
if [ "$ID" = files ]; then
  [ -e "$D/data/config.yaml" ] || printf 'http:\n  port: 8080\nserver:\n  cacheDir: cache\n  sources:\n    - path: /files\nauth:\n  methods:\n    password:\n      enabled: true\n      signup: false\n' > "$D/data/config.yaml"
  printf 'FILEBROWSER_ADMIN_PASSWORD=%s\n' "$(cat "$D/password")" > "$D/env"
fi
if [ "$ID" = photos ]; then printf 'PHOTOPRISM_ADMIN_PASSWORD=%s\n' "$(cat "$D/password")" > "$D/env"; fi
if [ "$DESK" = 1 ]; then
  printf 'CUSTOM_USER=duskgrass\nPASSWORD=%s\n' "$(cat "$D/password")" > "$D/env"
  # the one program its window starts with, unless the person has changed that
  for w in labwc openbox; do
    mkdir -p "$D/data/.config/$w"
    [ -e "$D/data/.config/$w/autostart" ] || printf 'exec libreoffice --writer --norestore\n' > "$D/data/.config/$w/autostart"
  done
  mkdir -p "$D/data/Documents" # where the files show inside, made here so that it is the person's
  who; [ "$U" = 1000:1000 ] && [ "$(id -u)" = 0 ] && chown -R 1000:1000 "$D/data"
fi
own
if [ "$ID" = sync ] && [ ! -e "$D/data/config/config.xml" ]; then
  "$E" run --rm -i $NS --user "$U" -v "$D/data:/var/syncthing" --entrypoint /bin/syncthing "$use" generate --home=/var/syncthing/config --gui-user=duskgrass --gui-password=- < "$D/password" >/dev/null 2>&1
  x="$D/data/config/config.xml"
  [ -e "$x" ] || { say nostart; exit 0; }
  for k in globalAnnounceEnabled localAnnounceEnabled relaysEnabled natEnabled crashReportingEnabled; do sed -i "s|<$k>true</$k>|<$k>false</$k>|" "$x"; done
  sed -i 's|<urAccepted>0</urAccepted>|<urAccepted>-1</urAccepted>|' "$x"
fi
up "$use" || { say nostart; exit 0; }
[ -s "$D/password" ] && say password "$(cat "$D/password")"
say added
`

const start = `there || { say none; exit 0; }
"$E" start "$C" >/dev/null 2>&1 && answers || { say nostart; exit 0; }
say started
`

const stop = `there || { say none; exit 0; }
"$E" stop "$C" >/dev/null 2>&1
say stopped
`

const remove = `there || { say none; exit 0; }
untime || { say nocron; exit 0; }
"$E" rm -f "$C" >/dev/null 2>&1
"$E" network rm "$C" >/dev/null 2>&1
rm -f "$D/reach"
say removed
`

const deleteAll = `there && { say there; exit 0; }
[ -d "$D" ] || { say none; exit 0; }
untime || { say nocron; exit 0; }
rm -rf "$D"
[ -d "$D" ] && { say there; exit 0; }
"$E" rmi "duskgrass-kept/$ID:now" "duskgrass-kept/$ID:before" >/dev/null 2>&1
say deleted
`

const backup = `[ -d "$D/data" ] || { say none; exit 0; }
running && { was=1; "$E" stop "$C" >/dev/null 2>&1; }
ok=0; pack manual && ok=1
[ $was = 1 ] && "$E" start "$C" >/dev/null 2>&1
[ $ok = 1 ] && say backed || say "$why"
`

// timedRun is what runs each night. It stops the service for as long as the backup takes, checks the whole repository,
// and keeps the newest of the nightly ones: seven days and four weeks. Backups made by hand are never taken away.
const timedRun = `note() { echo "$1 $(date -u +%Y%m%d-%H%M%S)" > "$D/timed-last"; }
busy() { note busy; }
pick
[ -d "$D/data" ] || exit 0
running && { was=1; "$E" stop "$C" >/dev/null 2>&1; }
ok=0; pack timed && ok=1
[ $was = 1 ] && "$E" start "$C" >/dev/null 2>&1
was=0
[ $ok = 1 ] || { note "$why"; exit 0; }
vault forget --tag timed --group-by host --keep-daily 7 --keep-weekly 4 --prune >/dev/null 2>&1; index
vault check >/dev/null 2>&1 || { note damaged; exit 0; }
note ok
`

// timed puts one line in the account's crontab, after keeping a copy of what was there.
const timed = `[ -d "$D/data" ] || { say none; exit 0; }
command -v crontab >/dev/null 2>&1 || { say nocron; exit 0; }
pgrep -x 'cron|crond' >/dev/null 2>&1 || [ -e /var/run/crond.pid ] || { say nocron; exit 0; }
cur=$(tab) || { say nocron; exit 0; }
{ echo 'PATH="$PATH:/usr/local/bin:/usr/bin:/bin:/snap/bin"'
  for v in XDG_RUNTIME_DIR DOCKER_HOST; do
    eval "val=\${$v:-}"
    case $val in ''|*[!A-Za-z0-9_./:-]*) ;; *) echo "export $v='$val'" ;; esac
  done
  printf '%s' "$NIGHTLY"; } > "$D/timed.sh"
printf '%s\n' "$cur" > "$R/crontab-before"
{ [ -n "$cur" ] && printf '%s\n' "$cur" | grep -v "# duskgrass $ID\$"; echo "$MINUTE 3 * * * sh '$D/timed.sh' >/dev/null 2>&1 # duskgrass $ID"; } | crontab - || { say nocron; exit 0; }
[ -e "$D/timed-last" ] || echo "new $(date -u +%Y%m%d-%H%M%S)" > "$D/timed-last"
say timed
`

const untimed = `untime || { say nocron; exit 0; }
say untimed
`

// restore keeps what is there now as a backup of its own first, so it can be taken back too.
const restore = `has "$BACKUP" || { say nobackup; exit 0; }
running && { was=1; "$E" stop "$C" >/dev/null 2>&1; }
if ! pack restore; then [ $was = 1 ] && "$E" start "$C" >/dev/null 2>&1; say "$why"; exit 0; fi
ok=0; unpack "$BACKUP" && ok=1
who; own
[ $was = 1 ] && "$E" start "$C" >/dev/null 2>&1
[ $ok = 1 ] && say restored || say badpack
`

// update backs up, then tries the newer one. When that does not answer, the old one comes back with the data as it was.
const update = `there || { say none; exit 0; }
old=$("$E" inspect -f '{{.Image}}' "$C")
"$E" tag "duskgrass-kept/$ID:now" "duskgrass-kept/$ID:before" >/dev/null 2>&1 || { say nostart; exit 0; }
"$E" pull "$IMG" >/dev/null 2>&1 || { say nodownload; exit 0; }
[ "$("$E" image inspect -f '{{.Id}}' "$IMG")" = "$old" ] && { say current; exit 0; }
running && { was=1; "$E" stop "$C" >/dev/null 2>&1; }
if ! pack update; then [ $was = 1 ] && "$E" start "$C" >/dev/null 2>&1; say "$why"; exit 0; fi
safe=$(vault snapshots --compact --tag update 2>/dev/null | awk '$1 ~ /^[0-9a-f]{8}$/ { id=$1 } END { print id }')
if up "$IMG"; then end=updated
else
  unpack "$safe"
  up "duskgrass-kept/$ID:before" || { say nostart; exit 0; }
  end=rolledback
fi
[ $was = 1 ] || "$E" stop "$C" >/dev/null 2>&1
say $end
`

const reach = `there || { say none; exit 0; }
touch "$D/reach"
up "$(used)" || { rm -f "$D/reach"; up "$(used)"; say nostart; exit 0; }
say reach
`

const unreach = `there || { say none; exit 0; }
rm -f "$D/reach"
up "$(used)" || { say nostart; exit 0; }
say unreach
`

// fetch gives one backup as a plain packed folder, which opens without restic.
const fetch = `has "$BACKUP" || exit 1
who
vault dump "${BACKUP##*-}:/d" / | gzip
`

const password = `[ -s "$D/password" ] || { say none; exit 0; }
say password "$(cat "$D/password")"
say shown
`
