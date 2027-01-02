#!/usr/bin/env bash
echo "--------------------------------------------------------------"
echo " "
echo "Singbox-launcher MacOS Installer Script (0.5)"
echo "Project url: https://github.com/Leadaxe/singbox-launcher/"
echo " "
echo "--------------------------------------------------------------"
echo " "
set -euo pipefail

# macOS only: refuse before any network call or write (a router or a Linux box
# would otherwise query GitHub and only then fail on the missing tools).
if [[ "$(uname -s 2>/dev/null)" != "Darwin" ]]; then
  echo "This script installs singbox-launcher on macOS only (detected: $(uname -s 2>/dev/null || echo unknown))."
  exit 1
fi

REPO="Leadaxe/singbox-launcher"

# Parse arguments: first arg can be version or target, second arg is target (only if first is version)
ARG1="${1:-}"
ARG2="${2:-}"

# If first argument is "auto" or "catalina", treat it as target (ignore second arg)
if [[ "$ARG1" == "auto" || "$ARG1" == "catalina" ]]; then
  TARGET="$(echo "$ARG1" | tr '[:upper:]' '[:lower:]')"
  VERSION=""
else
  # First argument is version (or empty for auto-detect), second is target
  VERSION="$ARG1"
  TARGET="$(echo "${ARG2:-auto}" | tr '[:upper:]' '[:lower:]')"
  # Validate target
  if [[ "$TARGET" != "auto" && "$TARGET" != "catalina" ]]; then
    echo "Unknown target: $TARGET"
    echo "Usage: $0 [version] [auto|catalina]"
    echo "  If version is not specified, latest version will be used automatically"
    exit 1
  fi
fi

# curl_hint — пояснение к коду выхода curl. 60 (сертификат) на живой сети
# почти всегда значит сбитые часы Mac: сертификаты GitHub для него «ещё не
# действительны» — без подсказки это выглядит как «версии не существует».
curl_hint() {
  case "$1" in
    60)
      echo "TLS certificate check failed. Check the Mac date and time: now it is $(date '+%Y-%m-%d %H:%M')."
      echo "If it is wrong, turn on System Settings > General > Date & Time > Set time and date automatically,"
      echo "or run: sudo sntp -sS time.apple.com"
      ;;
    6|7|28|35)
      echo "Cannot reach GitHub (curl error $1). Check the network or try with VPN."
      ;;
  esac
}

if [[ -z "$VERSION" ]]; then
  echo "Detecting latest version..."
  latest_json=""
  rc=0
  latest_json="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest")" || rc=$?
  if (( rc != 0 )); then
    curl_hint "$rc"
  fi
  VERSION="$(printf '%s' "$latest_json" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  if [[ -z "$VERSION" ]]; then
    echo "Error: Could not detect latest version. Please specify version manually."
    echo "Usage: $0 [version] [auto|catalina]"
    exit 1
  fi
  echo "Latest version: ${VERSION#v}"
fi

if [[ ! "$VERSION" =~ ^v ]]; then
  VERSION="v${VERSION}"
fi

ASSET_DEFAULT="singbox-launcher-${VERSION}-macos.zip"
ASSET_CATALINA="singbox-launcher-${VERSION}-macos-catalina.zip"

INSTALL_DIR="/Applications"
APP_NAME="singbox-launcher.app"
BIN_REL="Contents/MacOS/singbox-launcher"

# Пользователь, для которого ставим. Под `sudo bash` HOME может оказаться
# домашним каталогом root — данные лаунчера должны лечь к тому, кто вызвал.
TARGET_USER="${SUDO_USER:-$(id -un)}"
TARGET_HOME="$(eval echo "~${TARGET_USER}")"
# Папка данных лаунчера из .app (SPEC 135): ядро ищется сначала здесь и
# только потом в бандле, поэтому скачанное ядро кладётся сюда.
DATA_BIN="${TARGET_HOME}/Library/Application Support/singbox-launcher/bin"
# Защищённая копия ядра для старта с TUN (SPEC 137) и plist службы демона.
CORE_COPY="/Library/PrivilegedHelperTools/sing-box-lxd"
DAEMON_PLIST="/Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist"

# core_is_newer A B — ядро A новее B. Сравниваются только номера форка
# X.Y.Z-lx.N[-rc.M] (релиз новее своего rc); версию иного вида не сравнить —
# «нет», и ядро ставится как обычно.
core_is_newer() {
  local key_a key_b
  key_a="$(core_sort_key "$1")"
  key_b="$(core_sort_key "$2")"
  [[ -n "$key_a" && -n "$key_b" && "$key_a" > "$key_b" ]]
}
core_sort_key() {
  if [[ "$1" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)-lx\.([0-9]+)(-rc\.?([0-9]+))?$ ]]; then
    printf '%05d%05d%05d%05d%05d' "$((10#${BASH_REMATCH[1]}))" "$((10#${BASH_REMATCH[2]}))" \
      "$((10#${BASH_REMATCH[3]}))" "$((10#${BASH_REMATCH[4]}))" "$((10#${BASH_REMATCH[6]:-99999}))"
  fi
}
# core_version FILE — версия ядра; пусто, если файла нет или он не запускается.
core_version() {
  [[ -f "$1" && -x "$1" ]] || return 0
  "$1" version 2>/dev/null | sed -n 's/^sing-box version \([^ ]*\).*/\1/p' | head -n 1 || true
}

need() { command -v "$1" >/dev/null 2>&1 || { echo "Missing: $1"; exit 1; }; }
need curl; need unzip; need xattr; need chmod; need open; need mktemp; need find; need sw_vers; need grep; need sed; need tar; need uname; need shasum; need id

# Check write permissions to /Applications
if [[ ! -w "$INSTALL_DIR" ]]; then
  echo "Error: No write permission to $INSTALL_DIR"
  echo "You may need to run this script with sudo, or install to ${HOME}/Applications/ instead."
  echo ""
  echo "To install with sudo:"
  echo "  curl -fsSL https://raw.githubusercontent.com/${REPO}/main/scripts/install-macos.sh | sudo bash"
  echo ""
  echo "Or modify INSTALL_DIR in the script to use ${HOME}/Applications/"
  exit 1
fi

# Detect macOS version when target is auto
# The "catalina" asset is the Intel legacy build (minimum macOS 10.13): the
# universal build needs macOS 12, so Intel Macs on 10.13–11 get the legacy one.
IS_CATALINA=false
if [[ "$TARGET" == "auto" ]]; then
  OSVER="$(sw_vers -productVersion)"
  MAJOR="$(echo "$OSVER" | awk -F. '{print $1}')"
  if [[ "$(uname -m)" == "x86_64" && "$MAJOR" -lt 12 ]]; then
    IS_CATALINA=true
  fi
fi

if [[ "$TARGET" == "catalina" || "$IS_CATALINA" == "true" ]]; then
  URL_CATALINA="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET_CATALINA}"
  if curl -fsI "$URL_CATALINA" >/dev/null 2>&1; then
    ASSET="$ASSET_CATALINA"
    URL="$URL_CATALINA"
  else
    echo "Catalina asset not found, using universal build"
    ASSET="$ASSET_DEFAULT"
    URL="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET_DEFAULT}"
  fi
else
  ASSET="$ASSET_DEFAULT"
  URL="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET_DEFAULT}"
fi

if [[ "$ASSET" == "$ASSET_CATALINA" ]]; then
  echo "Note: the Intel legacy build (macOS 10.13+) is best-effort compatibility; the naive protocol needs macOS 13."
  echo "If the app does not start, please update macOS or use the universal build." 
fi

# check_sum FILE NAME SUMS_URL — the download against the list of sums of its
# release. A release without the list (an old one) is not checked.
check_sum() {
  local sums want got
  if ! sums="$(curl -fsSL "$3")"; then
    echo "Note: this release has no list of checksums, $2 is not checked"
    return 0
  fi
  want="$(printf '%s\n' "$sums" | awk -v f="$2" '{sub(/^\*?(\.\/)?/, "", $2)} $2 == f {print $1}' | head -n 1)"
  got="$(shasum -a 256 "$1" | awk '{print $1}')"
  if [[ -z "$want" ]]; then
    echo "Note: $2 is not in the list of checksums, it is not checked"
  elif [[ "$got" != "$want" ]]; then
    echo "Error: $2 is damaged or replaced: its checksum does not match the release. Nothing is installed from it." >&2
    exit 1
  fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$INSTALL_DIR"

echo "Downloading ${ASSET}..."
rc=0
curl -fL "$URL" -o "$tmp/$ASSET" || rc=$?
if (( rc != 0 )); then
  echo "Error: Failed to download ${ASSET}"
  curl_hint "$rc"
  echo "The version ${VERSION} may not exist or the asset is not available."
  echo "Please check available releases at: https://github.com/${REPO}/releases"
  exit 1
fi

check_sum "$tmp/$ASSET" "$ASSET" "https://github.com/${REPO}/releases/download/${VERSION}/checksums.txt"

echo "Unpacking..."
unzip -q "$tmp/$ASSET" -d "$tmp/unpacked"

# Locate .app bundle (handle Catalina naming differences and tolerantly fallback)
app_path=""
if [[ "$ASSET" == "$ASSET_CATALINA" ]]; then
  # Prefer explicit catalina-named app when downloading catalina asset
  app_path="$(find "$tmp/unpacked" -maxdepth 3 -name "singbox-launcher-macos-catalina.app" -type d | head -n 1 || true)"
  if [[ -z "$app_path" ]]; then
    app_path="$(find "$tmp/unpacked" -maxdepth 3 -name "$APP_NAME" -type d | head -n 1 || true)"
  fi
else
  app_path="$(find "$tmp/unpacked" -maxdepth 3 -name "$APP_NAME" -type d | head -n 1 || true)"
  if [[ -z "$app_path" ]]; then
    # Fallback: accept any .app in the archive
    app_path="$(find "$tmp/unpacked" -maxdepth 3 -name "*macos-catalina.app" -type d | head -n 1 || true)"
    if [[ -z "$app_path" ]]; then
      app_path="$(find "$tmp/unpacked" -maxdepth 3 -name "*.app" -type d | head -n 1 || true)"
    fi
  fi
fi

if [[ -z "${app_path}" ]]; then
  echo "Error: .app not found in archive"
  find "$tmp/unpacked" -maxdepth 3 -name "*.app" -type d -print || true
  exit 1
fi

echo "Found app in archive: $app_path"

target="${INSTALL_DIR}/${APP_NAME}"
old_macos_dir="${target}/Contents/MacOS"
data_backup="${tmp}/user_data_backup"

# Backup ALL user data before moving the old app to Trash.
#
# Раньше переносился только wizard_states/ — обновление скриптом теряло
# settings.json (hwid, режим движка ядра, debug API), bin/daemon/ (клиентский
# mTLS-сертификат: без него установленный демон перестаёт доверять лаунчеру),
# кэши подписок и rule-sets. Пользователь после апдейта получал «чистый»
# лаунчер и отвалившееся сопряжение с демоном.
#
# Теперь бэкапится весь bin/ + logs/, а после установки данные возвращаются
# поверх нового бандла БЕЗ затирания файлов, пришедших из архива
# (rsync --ignore-existing). Файлы, которые обязаны обновляться по версии
# (wizard_template.json, бинарь ядра), лаунчер сверяет и перекачивает сам —
# перенос старых копий безопасен.
if [[ -d "$target" ]]; then
  echo "Moving existing installation to Trash..."
  mkdir -p "$data_backup"
  if [[ -d "$old_macos_dir/bin" ]]; then
    echo "Backing up user data (settings, daemon pairing, caches, states)..."
    cp -R "$old_macos_dir/bin" "$data_backup/bin"
  fi
  if [[ -d "$old_macos_dir/logs" ]]; then
    cp -R "$old_macos_dir/logs" "$data_backup/logs"
  fi
  # Move to Trash using AppleScript
  osascript -e "tell application \"Finder\" to move POSIX file \"$target\" to trash" 2>/dev/null || {
    # Fallback if osascript fails
    echo "Warning: Could not move to Trash, removing directly..."
    rm -rf "$target"
  }
fi

echo "Installing..."
cp -R "$app_path" "$target"

# Ядро и шаблон ЭТОГО релиза — сразу на место, чтобы первый запуск не ходил
# в сеть. Версия ядра берётся из констант кода на теге релиза (то, что
# лаунчер и так потребовал бы), шаблон — из того же тега. Всё best-effort:
# не вышло — лаунчер докачает сам, как раньше.
#
# Ядро — в папку данных: там его ищет лаунчер в первую очередь, и старое
# ядро оттуда перекрыло бы новое в бандле. Шаблон — в bin/ бандла вместе с
# маркером wizard_template.version: это поставляемый шаблон, который после
# обновления лаунчера побеждает скачанный прошлой версией.
bin_dir="$target/Contents/MacOS/bin"
mkdir -p "$bin_dir"
core_installed=""
raw_base="https://raw.githubusercontent.com/${REPO}/${VERSION}"
core_ver="$(curl -fsSL "${raw_base}/internal/constants/constants.go" 2>/dev/null | sed -n 's/.*RequiredCoreVersion = "\([^"]*\)".*/\1/p' | head -n 1 || true)"
arch="$(uname -m)"
# Regular darwin cores need macOS 13 (libcronet). Below 13 an Intel Mac gets
# the legacy core (minimum macOS 10.13, no naive) — the same asset the launcher
# picks (core/core_downloader.go: legacyMacOSCoreSuffix); Apple Silicon gets
# none: the fork publishes no legacy arm64 core.
os_major="$(sw_vers -productVersion | awk -F. '{print $1}')"
core_skip_reason=""
case "$arch" in
  arm64)
    if [[ "$os_major" -lt 13 ]]; then
      core_suffix=""; core_skip_reason="Apple Silicon needs macOS 13 for the core"
    else
      core_suffix="darwin-arm64"
    fi ;;
  x86_64)
    if [[ "$os_major" -lt 13 ]]; then
      core_suffix="darwin-amd64-legacy-macos-10.13"
    else
      core_suffix="darwin-amd64"
    fi ;;
  *)      core_suffix="" ;;
esac
core_present="$(core_version "$DATA_BIN/sing-box")"
if core_is_newer "$core_present" "$core_ver"; then
  core_installed="$DATA_BIN/sing-box"
  echo "Core kept: $core_present is newer than ${core_ver} of this release"
elif [[ -n "$core_skip_reason" ]]; then
  echo "$core_skip_reason"
elif [[ -n "$core_ver" && -n "$core_suffix" ]]; then
  core_url="https://github.com/Leadaxe/sing-box-lx/releases/download/v${core_ver}/sing-box-${core_ver}-${core_suffix}.tar.gz"
  echo "Downloading core sing-box ${core_ver} (${core_suffix})..."
  if curl -fL "$core_url" -o "$tmp/core.tgz" && check_sum "$tmp/core.tgz" "sing-box-${core_ver}-${core_suffix}.tar.gz" "https://github.com/Leadaxe/sing-box-lx/releases/download/v${core_ver}/SHA256SUMS" && tar -xzf "$tmp/core.tgz" -C "$tmp" 2>/dev/null; then
    core_bin="$(find "$tmp" -maxdepth 2 -type f -name sing-box | head -n 1 || true)"
    if [[ -n "$core_bin" ]]; then
      mkdir -p "$DATA_BIN"
      # Через временный файл и mv: запущенное ядро держит старый образ и не
      # мешает замене.
      cp "$core_bin" "$DATA_BIN/.sing-box.new"
      chmod 755 "$DATA_BIN/.sing-box.new"
      mv -f "$DATA_BIN/.sing-box.new" "$DATA_BIN/sing-box"
      if [[ "$(id -u)" == "0" && "$TARGET_USER" != "root" ]]; then
        chown -R "$TARGET_USER" "${TARGET_HOME}/Library/Application Support/singbox-launcher"
      fi
      core_installed="$DATA_BIN/sing-box"
      echo "Core installed: $core_installed ${core_ver}"
    else
      echo "Warning: sing-box not found in the core archive — the launcher will download it on first start"
    fi
  else
    echo "Warning: core download failed (${core_url}) — the launcher will download it on first start"
  fi
else
  echo "Note: core is not pre-installed for this machine (${arch}) — the launcher will download it on first start"
fi
echo "Downloading config template..."
if curl -fsSL "${raw_base}/bin/wizard_template.json" -o "$tmp/wizard_template.json" && [[ -s "$tmp/wizard_template.json" ]]; then
  cp "$tmp/wizard_template.json" "$bin_dir/wizard_template.json"
  printf '%s\n' "$VERSION" > "$bin_dir/wizard_template.version"
  echo "Template installed: bin/wizard_template.json"
else
  echo "Warning: template download failed — the launcher will download it on first start"
fi

# Restore user data (automatically, no questions). --ignore-existing: файлы
# из нового архива всегда важнее одноимённых старых. Старое ядро не
# возвращается: при переезде данных из бандла (установка до v2.3) лаунчер
# перенёс бы его в папку данных поверх только что скачанного.
if [[ -d "$data_backup/bin" || -d "$data_backup/logs" ]]; then
  echo "Restoring user data..."
  if command -v rsync >/dev/null 2>&1; then
    [[ -d "$data_backup/bin" ]] && rsync -a --ignore-existing --exclude '/sing-box' "$data_backup/bin/" "$target/Contents/MacOS/bin/"
    [[ -d "$data_backup/logs" ]] && rsync -a --ignore-existing "$data_backup/logs/" "$target/Contents/MacOS/logs/"
  else
    # rsync есть на всех поддерживаемых macOS; fallback на случай урезанных
    # окружений — прежнее поведение (хотя бы wizard_states).
    if [[ -d "$data_backup/bin/wizard_states" && ! -d "$target/Contents/MacOS/bin/wizard_states" ]]; then
      mkdir -p "$target/Contents/MacOS/bin"
      cp -R "$data_backup/bin/wizard_states" "$target/Contents/MacOS/bin/wizard_states"
    fi
  fi
  echo "User data restored"
fi

echo "Fixing macOS attributes and permissions..."
xattr -cr "$target" || true

# Verify launcher binary exists before setting executable permissions
if [[ ! -f "$target/$BIN_REL" ]]; then
  echo "Error: launcher binary not found at $BIN_REL"
  exit 1
fi

chmod +x "$target/$BIN_REL"

# The template put into the bundle above is not in the seal of the release. A seal
# that does not match takes the permissions of the app away (local network), so the
# bundle is sealed again; --deep is for the template, which lies next to the program.
codesign --force --deep --sign - --identifier com.leadaxe.singbox-launcher "$target" 2>/dev/null \
  || echo "Warning: could not sign $target again"

echo "Installed: $target"

# Защищённая копия ядра для TUN. TUN — режим системного VPN: ядру нужны
# права root, и лаунчер запускает от root только копию, которой владеет
# root, — ядро в папке пользователя может подменить любая его программа.
# Копию делает само ядро; при установленной службе демона её обновляет
# команда установки службы. Спрашиваем только из терминала: под пайпом
# `curl | bash` ответ читается с /dev/tty.
if [[ -n "$core_installed" ]]; then
  copy_args="lxd --service=copy"
  if [[ -e "$DAEMON_PLIST" ]]; then
    copy_args="lxd --service=install"
  fi
  copy_cmd="sudo '$core_installed' $copy_args"
  new_sum="$(shasum -a 256 "$core_installed" | awk '{print $1}')"
  old_sum="$(shasum -a 256 "$CORE_COPY" 2>/dev/null | awk '{print $1}' || true)"
  copy_ver="$(core_version "$CORE_COPY")"
  if core_is_newer "$copy_ver" "$(core_version "$core_installed")"; then
    echo "TUN core copy kept: $copy_ver is newer than the launcher core"
  elif [[ -n "$old_sum" && "$old_sum" == "$new_sum" ]]; then
    echo "TUN core copy is up to date: $CORE_COPY"
  else
    echo ""
    echo "TUN mode is a system-wide VPN: the core needs root to create the"
    echo "network interface and routes. For safety the launcher starts it with"
    echo "root only from a root-owned copy: $CORE_COPY"
    if [[ -n "$old_sum" ]]; then
      echo "The existing copy is outdated and must be updated for TUN to work."
    fi
    echo "Proxy mode without TUN works without this copy."
    answer=""
    if ( : </dev/tty ) 2>/dev/null; then
      printf "Create the TUN core copy now? It asks for the administrator password. [y/N] "
      read -r answer </dev/tty || answer=""
    fi
    case "$answer" in
      y|Y|yes|YES)
        if [[ "$(id -u)" == "0" ]]; then
          "$core_installed" $copy_args && echo "TUN core copy created: $CORE_COPY" \
            || echo "Warning: could not create the TUN core copy. Run later: $copy_cmd"
        else
          sudo "$core_installed" $copy_args && echo "TUN core copy created: $CORE_COPY" \
            || echo "Warning: could not create the TUN core copy. Run later: $copy_cmd"
        fi
        ;;
      *)
        echo "Skipped. The launcher asks for it on the first TUN start, or run:"
        echo "  $copy_cmd"
        ;;
    esac
  fi
fi
echo "Opening Finder..."
open "$INSTALL_DIR"

