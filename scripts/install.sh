#!/bin/sh
# daiku installer for macOS and Linux.
#
#   curl --proto '=https' --tlsv1.2 -fsSL https://github.com/btdstudio/daiku/releases/latest/download/install.sh | sh
#
# Supported: darwin arm64, darwin amd64 (Rosetta gets the arm64 build), linux amd64.
#
# Environment variables:
#   DAIKU_INSTALL_DIR      absolute folder to install into (default ~/.local/bin)
#   DAIKU_NO_MODIFY_PATH=1 leave shell files alone
#   DAIKU_VERSION          a tag such as v0.10.0 (default: the latest release)
#   DAIKU_DOWNLOAD_BASE    https:// URL, file:// URL or absolute folder holding the
#                          archive and sha256.sum (for tests and mirrors)
#
# The archive's sha256 is checked against sha256.sum before anything is installed.
set -eu

REPO="btdstudio/daiku"
MARK="# added by daiku installer"
tmp=""

say() { printf '%s\n' "$*"; }
err() { printf 'daiku-install: %s\n' "$*" >&2; }
die() {
	err "$*"
	exit 1
}

cleanup() {
	if [ -n "$tmp" ]; then rm -rf "$tmp"; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

have() { command -v "$1" >/dev/null 2>&1; }

# Platform: the archive name, or a refusal.
os=$(uname -s)
machine=$(uname -m)
supported="darwin arm64, darwin amd64, linux amd64"
case "$os" in
Darwin) goos=darwin ;;
Linux) goos=linux ;;
*) die "unsupported platform: $os $machine (supported: $supported)" ;;
esac
case "$machine" in
x86_64 | amd64) goarch=amd64 ;;
arm64 | aarch64) goarch=arm64 ;;
*) die "unsupported platform: $os $machine (supported: $supported)" ;;
esac
if [ "$goos" = linux ] && [ "$goarch" != amd64 ]; then
	die "unsupported platform: $os $machine (supported: $supported)"
fi
if [ "$goos" = darwin ] && [ "$goarch" = amd64 ]; then
	rosetta=$(sysctl -n hw.optional.arm64 2>/dev/null || true)
	if [ "$rosetta" = 1 ]; then
		say "Rosetta detected: installing the arm64 build"
		goarch=arm64
	fi
fi
archive="daiku-$goos-$goarch.tar.gz"

# Environment.
if [ -z "${DAIKU_INSTALL_DIR:-}" ] && [ -z "${HOME:-}" ]; then
	die "HOME is not set; set DAIKU_INSTALL_DIR to an absolute folder"
fi
install_dir=${DAIKU_INSTALL_DIR:-$HOME/.local/bin}
case "$install_dir" in
/*) ;;
*) die "DAIKU_INSTALL_DIR must be an absolute path, got '$install_dir'" ;;
esac
version=${DAIKU_VERSION:-}
if [ -n "$version" ]; then
	case "$version" in v*) ;; *) version="v$version" ;; esac
	printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' ||
		die "DAIKU_VERSION '$version' is not a version like v0.10.0"
fi
base=${DAIKU_DOWNLOAD_BASE:-}
case "$base" in
"" | https://*) ;;
file://*) base=${base#file://} ;;
/*) ;;
*) die "DAIKU_DOWNLOAD_BASE must be an https:// URL, a file:// URL or an absolute path" ;;
esac
base=${base%/}

# Tools.
have tar || die "tar is required but was not found"
if have sha256sum; then
	sha256() { sha256sum "$1" | cut -d ' ' -f 1; }
elif have shasum; then
	sha256() { shasum -a 256 "$1" | cut -d ' ' -f 1; }
else
	die "sha256sum or shasum is required but neither was found"
fi

# Remote fetching needs curl or wget.
if have curl; then
	fetcher=curl
elif have wget; then
	fetcher=wget
else
	fetcher=""
fi
need_fetcher() {
	[ -n "$fetcher" ] || die "curl or wget is required but neither was found"
}

# fetch <url or path> <dest>
fetch() {
	case "$1" in
	https://*)
		need_fetcher
		if [ "$fetcher" = curl ]; then
			curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$2" "$1"
		else
			wget --https-only -q -O "$2" "$1"
		fi
		;;
	*) cp "$1" "$2" ;;
	esac
}

# The tag the latest release points at, by following the redirect.
resolve_latest() {
	url="https://github.com/$REPO/releases/latest"
	need_fetcher
	if [ "$fetcher" = curl ]; then
		final=$(curl --proto '=https' --tlsv1.2 -fsSLI -o /dev/null -w '%{url_effective}' "$url") ||
			die "could not look up the latest release"
	else
		final=$(wget --spider -S --max-redirect=0 "$url" 2>&1 | grep -i '^ *location:' | head -n 1 | sed 's/^ *[Ll]ocation: *//' | tr -d '\r') || true
	fi
	tag=${final##*/}
	printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' ||
		die "could not work out the latest release from '$final'"
	printf '%s\n' "$tag"
}

if [ -z "$base" ]; then
	[ -n "$version" ] || version=$(resolve_latest)
	base="https://github.com/$REPO/releases/download/$version"
	shown=$version
else
	shown="${version:-(from $base)}"
fi

tmp=$(mktemp -d)
say "downloading $archive from $base"
if ! fetch "$base/$archive" "$tmp/$archive"; then
	err "could not download $base/$archive"
	err "releases before the Go switchover used daiku-cli-installer, not this script"
	exit 1
fi
fetch "$base/sha256.sum" "$tmp/sha256.sum" || die "could not download $base/sha256.sum"

# Checksum, before anything is extracted or installed.
lines=$(awk -v n="$archive" 'NF == 2 && $2 == n { print $1 }' "$tmp/sha256.sum")
count=$(printf '%s\n' "$lines" | grep -c . || true)
[ "$count" = 1 ] || die "checksum: sha256.sum has $count lines for $archive, want 1"
want=$(printf '%s' "$lines" | tr 'A-F' 'a-f')
got=$(sha256 "$tmp/$archive" | tr 'A-F' 'a-f')
[ "$got" = "$want" ] || die "checksum mismatch for $archive: got $got, sha256.sum says $want"

# Extract and install every executable at the top level.
mkdir "$tmp/x"
tar -xzf "$tmp/$archive" -C "$tmp/x"
mkdir -p "$install_dir"
names=""
count=0
for f in "$tmp"/x/*; do
	if [ -f "$f" ] && [ -x "$f" ]; then
		name=$(basename "$f")
		cp "$f" "$install_dir/.$name.tmp"
		chmod 755 "$install_dir/.$name.tmp"
		if ! mv -f "$install_dir/.$name.tmp" "$install_dir/$name"; then
			rm -f "$install_dir/.$name.tmp"
			die "could not replace $name in $install_dir"
		fi
		names="$names $name"
		count=$((count + 1))
	fi
done
[ "$count" -gt 0 ] || die "the archive holds no executable"
# Join the names as "a", "a and b" or "a, b and c".
list=""
i=0
for name in $names; do
	i=$((i + 1))
	if [ "$i" = 1 ]; then
		list=$name
	elif [ "$i" = "$count" ]; then
		list="$list and $name"
	else
		list="$list, $name"
	fi
done
say "installed $list $shown to $install_dir"

# PATH.
add_line() { # <file> <line>
	if [ -f "$1" ] && grep -qxF -- "$2" "$1"; then
		say "$1 already updates PATH"
	else
		mkdir -p "$(dirname "$1")"
		printf '\n%s\n%s\n' "$MARK" "$2" >>"$1"
		say "added $install_dir to PATH in $1"
		changed=1
	fi
}

if [ "${DAIKU_NO_MODIFY_PATH:-}" = 1 ]; then
	exit 0
fi
case ":${PATH:-}:" in
*":$install_dir:"*) exit 0 ;;
esac
case "$install_dir" in
*"'"* | *'
'*)
	say "$install_dir is not on your PATH. Add it by hand."
	exit 0
	;;
esac

changed=0
export_line="export PATH='$install_dir':\"\$PATH\""
case "$(basename "${SHELL:-sh}")" in
zsh) add_line "${ZDOTDIR:-${HOME:-}}/.zshenv" "$export_line" ;;
bash)
	add_line "${HOME:-}/.bashrc" "$export_line"
	if [ -f "${HOME:-}/.bash_profile" ]; then
		add_line "${HOME:-}/.bash_profile" "$export_line"
	else
		add_line "${HOME:-}/.profile" "$export_line"
	fi
	;;
fish)
	add_line "${XDG_CONFIG_HOME:-${HOME:-}/.config}/fish/conf.d/daiku.fish" "fish_add_path '$install_dir'"
	;;
*) add_line "${HOME:-}/.profile" "$export_line" ;;
esac
if [ "$changed" = 1 ]; then
	say "open a new shell to use daiku"
fi
