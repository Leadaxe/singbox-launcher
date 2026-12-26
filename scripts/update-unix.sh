#!/bin/bash
# Invoked from a private sibling directory prepared by the launcher.
# Protocol and recovery rules: SPECS/225-F-N-LAUNCHER_SELF_UPDATE/PLAN.md.
# Keep compatible with the system Bash 3.2 on macOS.
set -euo pipefail
export LC_ALL=C PATH=/usr/bin:/bin
unset CDPATH
umask 077

fail() {
  printf 'Update failed (%s): %s\n' "$phase" "$1" >&2
  exit 1
}

absent() { [[ ! -e "$1" && ! -L "$1" ]]; }
regular() { [[ -f "$1" && ! -L "$1" && -O "$1" ]]; }
directory() { [[ -d "$1" && ! -L "$1" && -O "$1" ]]; }

# Command substitution alone would silently drop extra newlines.
matches_record() {
  regular "$1" && { printf '%s\n' "$2" | cmp -s - "$1" || printf '%s' "$2" | cmp -s - "$1"; }
}

# Use lstat. Device and inode identify directories across a rename.
identity() {
  if [[ $system == Darwin ]]; then
    stat -f '%d:%i' "$1"
  else
    stat -c '%d:%i' -- "$1"
  fi
}

mode() {
  if [[ $system == Darwin ]]; then
    stat -f '%Lp' "$1"
  else
    stat -c '%a' -- "$1"
  fi
}

size() {
  if [[ $system == Darwin ]]; then
    stat -f '%z' "$1"
  else
    stat -c '%s' -- "$1"
  fi
}

hash_stream() {
  if [[ $system == Darwin ]]; then
    shasum -a 256
  else
    sha256sum
  fi | cut -d ' ' -f 1
}

valid_tag() {
  [[ $1 =~ ^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$ ]]
}

is_upgrade() {
  local a b c x y z
  IFS=. read -r a b c <<< "${1#v}"
  IFS=. read -r x y z <<< "${2#v}"
  (( x > a || (x == a && (y > b || (y == b && z > c))) ))
}

check_package() {
  regular "$archive" && regular "$checksums" || fail 'Missing release files.'
  local bytes
  bytes=$(size "$archive")
  (( bytes > 0 && bytes <= 268435456 )) || fail 'Invalid archive size.'
  bytes=$(size "$checksums")
  (( bytes <= 1048576 )) || fail 'Oversized checksums.txt.'
  local line found=0
  local record='^([a-fA-F0-9]{64}) [ *](\./)?([a-zA-Z0-9_][a-zA-Z0-9._-]*)$'
  while IFS= read -r line || [[ -n $line ]]; do
    line=${line%$'\r'}
    [[ $line =~ $record ]] || fail 'Invalid checksums.txt.'
    if [[ ${BASH_REMATCH[3]} == "$asset" ]]; then
      [[ $(printf '%s' "${BASH_REMATCH[1]}" | tr A-F a-f) == "$digest" ]] ||
        fail 'Release checksum changed.'
      found=$((found + 1))
    fi
  done < "$checksums"
  (( found == 1 )) || fail 'Expected exactly one checksum for this archive.'
  [[ $(hash_stream < "$archive") == "$digest" ]] || fail 'Archive SHA-256 mismatch.'
}

# Go derives the expected digest from the verified ZIP. Capture the full
# canonical inventory before shutdown and compare it again after shutdown.
inventory() (
  cd -P -- "$1" || exit 1
  find . -print0 | while IFS= read -r -d '' entry; do
    [[ -O $entry && ! $entry =~ [[:cntrl:]] ]] || exit 1
    perms=$(mode "$entry") || exit 1
    if [[ -L $entry ]]; then
      # Accept only a single-hop, same-directory link to a regular bundle file.
      [[ $system == Darwin ]] || exit 1
      link=$(readlink "$entry") || exit 1
      [[ $link =~ ^[a-zA-Z0-9_][a-zA-Z0-9._+-]*$ ]] || exit 1
      [[ $(size "$entry") == "${#link}" ]] || exit 1
      regular "${entry%/*}/$link" || exit 1
      printf 'l %s %s %s\n' "$perms" "$link" "$entry"
    elif [[ -d $entry ]]; then
      [[ $perms == 755 || $perms == 700 ]] || exit 1
      printf 'd %s - %s\n' "$perms" "$entry"
    elif [[ -f $entry ]]; then
      [[ $perms =~ ^(755|700|644|600)$ ]] || exit 1
      sum=$(hash_stream < "$entry") || exit 1
      printf 'f %s %s %s\n' "$perms" "$sum" "$entry"
    else
      exit 1
    fi
  done | sort
)

check_layout() {
  local root=$1 version=$2
  directory "$root" && regular "$root/$binary" && [[ -x "$root/$binary" ]] ||
    fail 'Invalid installation or launcher executable.'
  if [[ $system == Darwin ]]; then
    directory "$root/Contents" && directory "$root/Contents/MacOS" ||
      fail 'Invalid application bundle.'
    local plist=$root/Contents/Info.plist
    regular "$plist" || fail 'Missing Info.plist.'
    [[ $(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$plist") == singbox-launcher &&
       $(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$plist") == com.leadaxe.singbox-launcher &&
       $(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$plist") == "$version" ]] ||
      fail 'Bundle identity or version mismatch.'
    absent "$root/Contents/MacOS/logs" && absent "$root/Contents/MacOS/bin/wizard_states" &&
      absent "$root/Contents/MacOS/bin/settings.json" || fail 'Migrate bundle data first.'
  else
    matches_record "$root/.singbox-launcher-release" "linux-amd64 $version" ||
      fail 'Use an official Linux installation or update through your package manager.'
    absent "$root/portable.txt" && absent "$root/bin/wizard_states" &&
      absent "$root/bin/settings.json" && absent "$root/logs" || fail 'Migrate portable data first.'
  fi
}

write_phase() {
  phase=$1
  local tmp
  tmp=$(mktemp "$work/.state.XXXXXXXX") || return 1
  printf '%s %s %s %s %s %s %s %s\n' "$phase" "$op" "$name" "$parent_id" \
    "$old_id" "$new_id" "$current" "$target" > "$tmp" || return 1
  mv -f "$tmp" "$work/state" || return 1
  printf '%s %s %s\n' "$op" "$target" "$phase" >> "$work/update.log"
}

# Never restore over a live tree. A missing target between the two renames
# can always be repaired without starting either application.
restore_missing() {
  absent "$live" && directory "$backup" && [[ $(identity "$backup") == "$old_id" &&
    $(identity "$parent") == "$parent_id" && $owner -ef $lock ]] ||
    return 1
  mv "$backup" "$live" || return 1
  write_phase restored
}

finish() {
  local result=$?
  trap - EXIT HUP INT TERM PIPE
  if (( result != 0 && result != 2 )) && regular "$work/update.log"; then
    printf '%s %s failed during %s\n' "$op" "$target" "$phase" >> "$work/update.log" || :
  fi
  # A failed check after publication must not leave an unverified tree live.
  # Only undo our own rename, before any process might migrate user data.
  if [[ $rollback == yes ]] && directory "$live" && absent "$next" &&
     [[ $(identity "$live") == "$new_id" && $(identity "$backup") == "$old_id" &&
        $(identity "$parent") == "$parent_id" && $owner -ef $lock ]]; then
    write_phase backed-up || printf 'Could not log rollback. Backup: %s\n' "$backup" >&2
    mv "$live" "$next" || { printf 'Rollback failed. Backup: %s\n' "$backup" >&2; exit 1; }
  fi
  if [[ $moving == yes ]] && absent "$live"; then
    restore_missing || {
      printf 'Recovery required. Previous installation: %s\n' "$backup" >&2
      exit 1
    }
  fi
  if [[ -f $lock && ! -L $lock && $lock -ef $owner ]]; then
    unlink "$lock"
  fi
  exit "$result"
}

recover() {
  regular "$owner" && regular "$lock" && [[ $owner -ef $lock ]] &&
    regular "$work/state" || fail 'No matching interrupted update.'
  local pid saved_op saved_name saved_parent extra
  read -r pid saved_op < "$owner"
  [[ $saved_op == "$op" && $pid =~ ^[1-9][0-9]*$ ]] || fail 'Invalid lock.'
  if kill -0 "$pid" 2>/dev/null; then fail 'Updater still running.'; fi
  read -r phase saved_op saved_name saved_parent old_id new_id current target extra < "$work/state"
  [[ $saved_op == "$op" && $saved_name == "$name" && $saved_parent == "$parent_id" &&
     -z $extra && $old_id =~ ^[0-9]+:[0-9]+$ && $new_id =~ ^[0-9]+:[0-9]+$ ]] ||
    fail 'Recovery identity mismatch.'
  valid_tag "$current" && valid_tag "$target" || fail 'Invalid recovery version.'
  case "$phase" in
    moving|backed-up)
      if absent "$live"; then
        check_layout "$backup" "$current"
        restore_missing || fail 'Could not restore the previous installation.'
      elif [[ $(identity "$live") != "$old_id" ]]; then
        fail 'A published tree exists. Check the installation manually.'
      fi ;;
    prepared|accepted|restored|cancelled)
      [[ $(identity "$live") == "$old_id" ]] || fail 'Installation changed.' ;;
    succeeded)
      [[ $(identity "$live") == "$new_id" ]] || fail 'Installation changed.'
      check_layout "$live" "$target" ;;
    published|starting)
      fail 'The new installation may have started. Keep both trees for manual recovery.' ;;
    *) fail 'Unrecognized journal phase.' ;;
  esac
  unlink "$lock"
}

phase=preflight
(( EUID != 0 && UID == EUID )) || fail 'Run as the installation owner, without root.'
[[ $# == 3 ]] || fail 'Expected run|recover, operation ID and installation name.'
action=$1
op=$2
name=$3
[[ $op =~ ^[0-9a-f]{32}$ ]] || fail 'Invalid operation ID.'
system=$(uname -s)
arch=$(uname -m)
case "$system" in
  Linux)
    [[ $arch == x86_64 && $name == singbox-launcher ]] || fail 'Unsupported Linux installation.'
    platform=linux-amd64
    binary=singbox-launcher ;;
  Darwin)
    [[ $name == singbox-launcher.app || $name == singbox-launcher-macos-catalina.app ]] ||
      fail 'Unsupported bundle name.'
    osver=$(sw_vers -productVersion)
    [[ $osver =~ ^([0-9]+)\.([0-9]+)(\.[0-9]+)?$ ]] || fail 'Unknown macOS version.'
    major=${BASH_REMATCH[1]}
    minor=${BASH_REMATCH[2]}
    if [[ $arch == x86_64 ]] && (( (major == 10 && minor >= 13) || major == 11 )); then
      platform=macos-catalina
    elif [[ $arch == x86_64 || $arch == arm64 ]] && (( major >= 12 )); then
      platform=macos
    else
      fail 'Unsupported macOS installation.'
    fi
    binary=Contents/MacOS/singbox-launcher ;;
  *) fail 'Only Linux and macOS are supported.' ;;
esac

work=$(pwd -P)
parent=${work%/*}
[[ $work == "$parent/.singbox-launcher-update-$op" && -n $parent &&
   $0 == "$work/update-unix.sh" && $work != */AppTranslocation/* && $work != */Caskroom/* ]] ||
  fail 'Invalid staging location.'
directory "$work" && [[ $(mode "$work") == 700 ]] && regular "$0" ||
  fail 'Expected a private staging directory.'
[[ -w $parent && -x $parent ]] || fail 'Use the system installer for this location.'
if [[ $system != Darwin || $parent != /Applications ]]; then
  directory "$parent" && [[ $(mode "$parent") =~ ^[75][05][05]$ ]] ||
    fail 'Expected a private installation parent.'
fi
parent_id=$(identity "$parent")
live=$parent/$name
next=$work/next
backup=$work/previous
owner=$work/owner
lock=$parent/.$name.update-lock
marker=$parent/.$name.direct
matches_record "$marker" "singbox-launcher direct $name" ||
  fail 'Unknown install method. Update manually or through your package manager.'
if [[ $action == recover ]]; then
  recover
  exit 0
fi
[[ $action == run && -p /dev/stdin && -p /dev/stdout ]] || fail 'Start the update from the launcher.'
for file in "$owner" "$backup" "$work/state" "$work/update.log" "$work/ready" "$lock"; do
  absent "$file" || fail 'Existing or concurrent update. Inspect the previous operation.'
done

# The live launcher starts this script directly and owns the control pipes.
launcher_pid=$PPID
if [[ $system == Linux ]]; then
  executable=$(readlink "/proc/$launcher_pid/exe")
else
  executable=$(ps -ww -p "$launcher_pid" -o comm=)
fi
[[ $executable == "$live/$binary" ]] || fail 'Unexpected coordinator.'
start_time=$(ps -p "$launcher_pid" -o lstart=)
[[ -n $start_time ]] || fail 'Launcher process unavailable.'
read -r -t 30 verb request current target digest inventory_digest extra ||
  fail 'Missing preparation request.'
[[ $verb == prepare && $request == "$op" && -z $extra &&
   $digest =~ ^[0-9a-f]{64}$ && $inventory_digest =~ ^[0-9a-f]{64}$ ]] ||
  fail 'Invalid preparation request.'
valid_tag "$current" && valid_tag "$target" && is_upgrade "$current" "$target" ||
  fail 'Expected a newer stable release.'
asset=singbox-launcher-$target-$platform.zip
archive=$work/$asset
checksums=$work/checksums.txt
if [[ $system == Linux && ! -f $archive ]]; then
  fail 'Linux release package unavailable. See GitHub Releases.'
fi

phase=verifying
moving=no
rollback=no
( set -C; : > "$work/update.log" )
check_layout "$live" "$current"
check_layout "$next" "$target"
old_id=$(identity "$live")
new_id=$(identity "$next")
[[ ${new_id%%:*} == "${old_id%%:*}" && ${old_id%%:*} == "${parent_id%%:*}" ]] ||
  fail 'Directory replacement must stay on the same filesystem.'
check_package
expected=$(inventory "$next") || fail 'Invalid files in the staged installation.'
[[ $(printf '%s\n' "$expected" | hash_stream) == "$inventory_digest" ]] ||
  fail 'Installation contents differ from the verified ZIP.'
write_phase prepared
( set -C; printf '%s %s\n' "$$" "$op" > "$owner" )
ln "$owner" "$lock" || fail 'Another update is active.'
trap finish EXIT
trap 'exit 1' HUP INT TERM PIPE
[[ $(identity "$live") == "$old_id" ]] || fail 'Installation changed during preparation.'
printf 'prepared %s %s\n' "$op" "$target"
IFS= read -r -t 90 command || fail 'Confirmation timed out or the launcher exited.'
if [[ $command == "cancel $op" ]]; then
  write_phase cancelled
  exit 2
fi
[[ $command == "apply $op $target $digest" ]] || fail 'Missing or foreign confirmation.'
[[ $(ps -p "$launcher_pid" -o lstart=) == "$start_time" ]] || fail 'Launcher changed.'
write_phase accepted
printf 'accepted %s %s\n' "$op" "$target"

# Do not leave an output pipe open to a process that has exited.
exec </dev/null >>"$work/update.log" 2>&1
deadline=$((SECONDS + 30))
while kill -0 "$launcher_pid" 2>/dev/null; do
  (( SECONDS < deadline )) || fail 'The launcher is still running.'
  sleep 0.2
done
check_package
check_layout "$live" "$current"
check_layout "$next" "$target"
actual=$(inventory "$next") || fail 'Unable to verify the prepared tree.'
[[ $actual == "$expected" ]] || fail 'The prepared tree changed.'
[[ $owner -ef $lock && $(identity "$parent") == "$parent_id" &&
   $(identity "$live") == "$old_id" && $(identity "$next") == "$new_id" ]] ||
  fail 'Installation identity changed.'
absent "$backup" || fail 'Backup already exists.'

write_phase moving
moving=yes
mv "$live" "$backup"
write_phase backed-up
absent "$live" || fail 'A new installation appeared.'
rollback=yes
mv "$next" "$live"
write_phase published
[[ $(identity "$live") == "$new_id" ]] || fail 'Published directory changed.'
check_layout "$live" "$target"
actual=$(inventory "$live") || fail 'Cannot verify the published directory.'
[[ $actual == "$expected" ]] || fail 'Published content changed.'

# No data migration is allowed during the version probe.
probe=$(mktemp "$work/.version.XXXXXXXX")
rollback=no
moving=no
"$live/$binary" -update-version > "$probe" &
probe_pid=$!
deadline=$((SECONDS + 10))
while kill -0 "$probe_pid" 2>/dev/null; do
  (( SECONDS < deadline )) || fail 'Version probe timed out. Backup retained.'
  sleep 0.1
done
if ! wait "$probe_pid" || ! matches_record "$probe" "$target"; then
  moving=yes
  rollback=yes
  fail 'Incorrect version. Rolling back if the installation is unchanged.'
fi
unlink "$probe"
write_phase starting
# The new process may bypass the launch guard only for this exact operation.
# From here on migration may have begun. Never roll back automatically.
"$live/$binary" "-after-update=$op" </dev/null >>"$work/update.log" 2>&1 &
gui_pid=$!
deadline=$((SECONDS + 30))
while (( SECONDS < deadline )); do
  kill -0 "$gui_pid" 2>/dev/null || fail 'New launcher exited. Backup retained.'
  if regular "$work/ready"; then
    matches_record "$work/ready" "ready $op $target $gui_pid" ||
      fail 'Foreign startup acknowledgement.'
    write_phase succeeded
    for file in "$archive" "$checksums" "$work/ready"; do
      unlink "$file" || printf 'Temporary file cleanup pending.\n' >&2
    done
    exit 0
  fi
  sleep 0.2
done
fail 'Launcher startup timed out. Backup retained.'
