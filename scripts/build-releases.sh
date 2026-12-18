#!/bin/sh
# Cross-builds the laptop binaries served by `web serve` (GET /download/remote-android).
# Usage: scripts/build-releases.sh [DIR] [VERSION]
# DIR defaults to the web console's release directory, ~/.config/remote-android/web/releases.
set -eu
cd "$(dirname "$0")/.."
dir=${1:-"${XDG_CONFIG_HOME:-$HOME/.config}/remote-android/web/releases"}
version=${2:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
if [ ! -f internal/web/static/bundle/app.js ]; then
	echo "Build the web console first: npm ci --prefix web && npm run build --prefix web" >&2
	exit 1
fi
mkdir -p "$dir"
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
	os=${target%/*}
	arch=${target#*/}
	name=remote-android_${os}_${arch}
	if [ "$os" = windows ]; then name=$name.exe; fi
	# CGO_ENABLED=0 keeps every target a static, cross-compilable build.
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
		-ldflags "-s -w -X main.version=$version" -o "$dir/$name.tmp" ./cmd/remote-android
	mv -f "$dir/$name.tmp" "$dir/$name"
	echo "$dir/$name"
done

# Android Studio plugin (GET /download/droidpier-studio.zip). It compiles against an installed Android Studio
# and its bundled JBR; set ANDROID_STUDIO_PATH/JAVA_HOME, or DROIDPIER_SKIP_STUDIO_PLUGIN=1 to skip.
if [ "${DROIDPIER_SKIP_STUDIO_PLUGIN:-}" != 1 ]; then
	studio=${ANDROID_STUDIO_PATH:-}
	if [ -z "$studio" ]; then
		for candidate in "/Applications/Android Studio.app" "$HOME/Applications/Android Studio.app" \
			/opt/android-studio "$HOME/android-studio" /usr/local/android-studio; do
			if [ -d "$candidate" ]; then studio=$candidate; break; fi
		done
	fi
	java_home=${JAVA_HOME:-}
	if [ -n "$studio" ] && [ -z "$java_home" ]; then
		for jbr in "$studio/Contents/jbr/Contents/Home" "$studio/jbr"; do
			if [ -x "$jbr/bin/java" ]; then java_home=$jbr; break; fi
		done
	fi
	if [ -z "$studio" ] || [ -z "$java_home" ]; then
		echo "warning: Android Studio 또는 JDK를 찾지 못해 Studio 플러그인 빌드를 건너뜁니다 (ANDROID_STUDIO_PATH, JAVA_HOME 지정)." >&2
	elif (cd studio-plugin && JAVA_HOME=$java_home ANDROID_STUDIO_PATH=$studio ./gradlew --quiet --console=plain clean buildPlugin); then
		plugin=$(ls studio-plugin/build/distributions/droidpier-studio-*.zip | tail -n 1)
		cp "$plugin" "$dir/droidpier-studio.zip.tmp"
		mv -f "$dir/droidpier-studio.zip.tmp" "$dir/droidpier-studio.zip"
		echo "$dir/droidpier-studio.zip"
	else
		echo "warning: Studio 플러그인 빌드가 실패해 건너뜁니다." >&2
	fi
fi

(
	cd "$dir"
	set -- remote-android_*
	if [ -f droidpier-studio.zip ]; then set -- "$@" droidpier-studio.zip; fi
	if command -v sha256sum >/dev/null 2>&1; then sha256sum "$@"; else shasum -a 256 "$@"; fi > SHA256SUMS
)
