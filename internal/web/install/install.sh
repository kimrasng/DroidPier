#!/bin/sh
# DroidPier 노트북 설치 스크립트: remote-android를 내려받고 웹 콘솔에 연결합니다.
set -eu
base_url=@BASE_URL@
if [ "$#" -lt 1 ]; then
	echo "사용법: curl -fsSL $base_url/install.sh | sh -s -- <설치 토큰>" >&2
	exit 2
fi
token=$1
shift
case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) echo "지원하지 않는 OS입니다: $(uname -s). macOS 또는 Linux에서 실행하세요." >&2; exit 1 ;;
esac
case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) echo "지원하지 않는 CPU입니다: $(uname -m)" >&2; exit 1 ;;
esac
bin_dir=${DROIDPIER_BIN_DIR:-"$HOME/.local/bin"}
mkdir -p "$bin_dir"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
echo "remote-android ($os/$arch) 내려받는 중: $base_url"
curl -fsSL -o "$tmp/remote-android" "$base_url/download/remote-android?os=$os&arch=$arch"
expected=$(curl -fsSL "$base_url/download/remote-android.sha256?os=$os&arch=$arch")
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/remote-android" | cut -d ' ' -f 1)
else
	actual=$(shasum -a 256 "$tmp/remote-android" | cut -d ' ' -f 1)
fi
if [ "$actual" != "$expected" ]; then
	echo "체크섬이 일치하지 않습니다. 설치를 중단합니다." >&2
	exit 1
fi
chmod 755 "$tmp/remote-android"
mv -f "$tmp/remote-android" "$bin_dir/remote-android"
echo "설치됨: $bin_dir/remote-android"
"$bin_dir/remote-android" join "$base_url" "$token" "$@"

# Installs the DroidPier plugin into every Android Studio 2026.1 or newer. Failures only print a notice.
install_studio_plugin() {
	case "$os" in
	darwin) set -- "$HOME/Library/Application Support/Google"/AndroidStudio* ;;
	*) set -- "${XDG_DATA_HOME:-$HOME/.local/share}/Google"/AndroidStudio* "${XDG_CONFIG_HOME:-$HOME/.config}/Google"/AndroidStudio* ;;
	esac
	targets=
	for dir in "$@"; do
		[ -d "$dir" ] || continue
		name=$(basename "$dir")
		version=$(echo "$name" | sed -n 's/^AndroidStudio[A-Za-z]*\([0-9][0-9]*\)\.\([0-9][0-9]*\).*/\1 \2/p')
		[ -n "$version" ] || continue
		set -- $version
		if [ "$1" -lt 2026 ] || { [ "$1" -eq 2026 ] && [ "$2" -lt 1 ]; }; then
			continue
		fi
		# macOS keeps plugins in <config>/plugins; Linux keeps them directly in ~/.local/share/Google/<name>.
		if [ "$os" = darwin ]; then
			plugins="$dir/plugins"
		else
			plugins="${XDG_DATA_HOME:-$HOME/.local/share}/Google/$name"
		fi
		case "
$targets
" in *"
$plugins
"*) continue ;; esac
		targets="$targets
$plugins"
	done
	if [ -z "$targets" ]; then
		echo "Android Studio 2026.1 이상을 찾지 못해 DroidPier 플러그인 설치를 건너뜁니다. Studio를 한 번 실행한 뒤 설치 명령을 다시 실행하면 설치됩니다."
		return 0
	fi
	if ! curl -fsSL -o "$tmp/droidpier-studio.zip" "$base_url/download/droidpier-studio.zip" 2>/dev/null; then
		echo "웹 콘솔에 Android Studio 플러그인이 없어 설치를 건너뜁니다."
		return 0
	fi
	expected=$(curl -fsSL "$base_url/download/droidpier-studio.zip.sha256") || return 1
	if command -v sha256sum >/dev/null 2>&1; then
		actual=$(sha256sum "$tmp/droidpier-studio.zip" | cut -d ' ' -f 1)
	else
		actual=$(shasum -a 256 "$tmp/droidpier-studio.zip" | cut -d ' ' -f 1)
	fi
	if [ "$actual" != "$expected" ]; then
		echo "플러그인 체크섬이 일치하지 않아 설치하지 않았습니다." >&2
		return 1
	fi
	mkdir -p "$tmp/plugin"
	if command -v unzip >/dev/null 2>&1; then
		unzip -q -o "$tmp/droidpier-studio.zip" -d "$tmp/plugin" || return 1
	elif command -v ditto >/dev/null 2>&1; then
		ditto -x -k "$tmp/droidpier-studio.zip" "$tmp/plugin" || return 1
	elif command -v python3 >/dev/null 2>&1; then
		python3 -m zipfile -e "$tmp/droidpier-studio.zip" "$tmp/plugin" || return 1
	else
		echo "unzip이 없어 Android Studio 플러그인 설치를 건너뜁니다." >&2
		return 1
	fi
	[ -d "$tmp/plugin/droidpier-studio" ] || return 1
	echo "$targets" | while IFS= read -r plugins; do
		[ -n "$plugins" ] || continue
		mkdir -p "$plugins" || continue
		# The previous version moves out of the plugins directory first so Studio never sees two copies.
		if [ -e "$plugins/droidpier-studio" ]; then
			old=$(mktemp -d "$tmp/old.XXXXXX") && mv "$plugins/droidpier-studio" "$old/" || continue
		fi
		cp -R "$tmp/plugin/droidpier-studio" "$plugins/droidpier-studio" && echo "Android Studio 플러그인 설치됨: $plugins/droidpier-studio"
	done
	echo "Android Studio를 다시 시작하면 DroidPier 기기가 Device Manager에 표시됩니다."
}
install_studio_plugin || echo "Android Studio 플러그인을 설치하지 못했습니다. 노트북 연결은 정상입니다. docs/studio-plugin.ko.md를 참고해 직접 설치할 수 있습니다." >&2

case ":$PATH:" in
	*":$bin_dir:"*) ;;
	*) echo "터미널에서 remote-android를 바로 쓰려면 PATH에 추가하세요: export PATH=\"$bin_dir:\$PATH\"" ;;
esac
