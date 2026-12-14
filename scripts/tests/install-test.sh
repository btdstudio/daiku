#!/bin/sh
# Test scripts/install.sh against a goreleaser snapshot.
#
#   install-test.sh <snapshot dir> <version>      e.g. dist v0.9.3-snapshot.abc1234
#
# INSTALLER_SH picks the shell that runs the installer (default sh). Every case gets
# its own throwaway home, so the real HOME and shell files are never touched.
set -eu

dist=${1:?usage: install-test.sh <snapshot dir> <version>}
version=${2:?usage: install-test.sh <snapshot dir> <version>}
dist=$(cd "$dist" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
installer="$here/../install.sh"
sh_bin=${INSTALLER_SH:-sh}
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT

fail() {
	printf 'FAIL: %s: %s\n' "$case_name" "$*" >&2
	exit 1
}
ok() { printf 'ok   %s\n' "$case_name"; }

# The host's archive name.
case "$(uname -s)-$(uname -m)" in
Darwin-arm64) host=darwin-arm64 ;;
Darwin-x86_64) host=darwin-amd64 ;;
Linux-x86_64) host=linux-amd64 ;;
*) echo "unsupported host" >&2; exit 1 ;;
esac
archive="daiku-$host.tar.gz"

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi
}

n=0
new_home() {
	n=$((n + 1))
	home="$root/h$n"
	mkdir -p "$home/.config"
	out="$root/out$n"
	errf="$root/err$n"
}

# install <shell> <base> [VAR=value ...]: runs the installer in $home. Sets rc.
install() {
	sh_name=$1
	base=$2
	shift 2
	rc=0
	env -u GITHUB_PATH -u DAIKU_VERSION -u DAIKU_INSTALL_DIR -u DAIKU_NO_MODIFY_PATH \
		HOME="$home" ZDOTDIR="$home" XDG_CONFIG_HOME="$home/.config" SHELL="$sh_name" \
		DAIKU_DOWNLOAD_BASE="$base" "$@" \
		"$sh_bin" "$installer" >"$out" 2>"$errf" || rc=$?
}

marks() { grep -c '^# added by daiku installer$' "$1" || true; }

# --- default install, bash
case_name="default bash"
new_home
install /bin/bash "$dist"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
bin="$home/.local/bin/daiku"
[ -x "$bin" ] || fail "no $bin"
got=$("$bin" version)
[ "$got" = "daiku $version" ] || fail "daiku version printed '$got'"
[ "$(marks "$home/.bashrc")" = 1 ] || fail ".bashrc lacks one marked line"
[ "$(marks "$home/.profile")" = 1 ] || fail ".profile lacks one marked line"
found=$(HOME="$home" sh -c '. "$HOME/.bashrc"; command -v daiku')
[ "$found" = "$bin" ] || fail "sourcing .bashrc finds '$found'"
grep -q "installed daiku and daiku-tui " "$out" || fail "install message: $(cat "$out")"
[ -x "$home/.local/bin/daiku-tui" ] || fail "no daiku-tui"
tui_got=$("$home/.local/bin/daiku-tui" --version)
[ "$tui_got" = "$version" ] || fail "daiku-tui --version printed '$tui_got'"
ok

case_name="rerun adds nothing twice"
install /bin/bash "$dist"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ "$(marks "$home/.bashrc")" = 1 ] || fail ".bashrc has a second marked line"
[ "$(marks "$home/.profile")" = 1 ] || fail ".profile has a second marked line"
ok

case_name="bash with .bash_profile"
new_home
: >"$home/.bash_profile"
install /bin/bash "$dist"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ "$(marks "$home/.bash_profile")" = 1 ] || fail ".bash_profile lacks the line"
[ ! -e "$home/.profile" ] || fail ".profile was written"
ok

# --- zsh
case_name="default zsh"
new_home
install /bin/zsh "$dist"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ "$(marks "$home/.zshenv")" = 1 ] || fail ".zshenv lacks one marked line"
if command -v zsh >/dev/null 2>&1; then
	found=$(HOME="$home" ZDOTDIR="$home" zsh -c 'command -v daiku')
	[ "$found" = "$home/.local/bin/daiku" ] || fail "zsh finds '$found'"
fi
ok

# --- fish
case_name="default fish"
new_home
install /usr/bin/fish "$dist"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
conf="$home/.config/fish/conf.d/daiku.fish"
[ "$(marks "$conf")" = 1 ] || fail "conf.d/daiku.fish lacks the marked line"
grep -qxF "fish_add_path '$home/.local/bin'" "$conf" || fail "fish_add_path line wrong"
ok

# --- other shell
case_name="unknown shell uses .profile"
new_home
install /bin/dash "$dist"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ "$(marks "$home/.profile")" = 1 ] || fail ".profile lacks the line"
ok

# --- already on PATH
case_name="folder already on PATH"
new_home
install /bin/bash "$dist" "PATH=$home/.local/bin:$PATH"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ ! -e "$home/.bashrc" ] || fail ".bashrc was written"
ok

# --- NO_MODIFY_PATH
case_name="DAIKU_NO_MODIFY_PATH=1"
new_home
install /bin/bash "$dist" DAIKU_NO_MODIFY_PATH=1
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ -x "$home/.local/bin/daiku" ] || fail "daiku not installed"
extra=$(find "$home" -type f ! -path "$home/.local/bin/*")
[ -z "$extra" ] || fail "files outside the install folder: $extra"
ok

# --- DAIKU_INSTALL_DIR
case_name="DAIKU_INSTALL_DIR"
new_home
install /bin/bash "$dist" "DAIKU_INSTALL_DIR=$root/custom$n"
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ -x "$root/custom$n/daiku" ] || fail "daiku not in the custom folder"
[ ! -e "$home/.local" ] || fail "the default folder was created"
ok

# --- extra executable
case_name="every executable is installed"
new_home
extra_dist="$root/extra-dist"
mkdir -p "$extra_dist" "$root/unpack"
cp "$dist"/*.tar.gz "$dist"/*.zip "$dist/sha256.sum" "$extra_dist/"
tar -xzf "$dist/$archive" -C "$root/unpack"
printf '#!/bin/sh\necho extra\n' >"$root/unpack/daiku-extra"
chmod 755 "$root/unpack/daiku-extra"
(cd "$root/unpack" && tar -czf "$extra_dist/$archive" ./*)
{
	grep -v "  $archive\$" "$dist/sha256.sum" || true
	printf '%s  %s\n' "$(sha256 "$extra_dist/$archive")" "$archive"
} >"$extra_dist/sha256.sum"
install /bin/bash "$extra_dist" DAIKU_NO_MODIFY_PATH=1
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
[ -x "$home/.local/bin/daiku" ] || fail "daiku missing"
[ -x "$home/.local/bin/daiku-extra" ] || fail "daiku-extra missing"
for doc in README.md LICENSE CHANGELOG.md; do
	[ ! -e "$home/.local/bin/$doc" ] || fail "$doc was installed"
done
ok

# --- checksum failures
case_name="corrupted archive"
new_home
bad="$root/bad-dist"
mkdir -p "$bad"
cp "$dist"/*.tar.gz "$dist/sha256.sum" "$bad/"
printf x >>"$bad/$archive"
install /bin/bash "$bad"
[ "$rc" != 0 ] || fail "exit 0"
grep -qi checksum "$errf" || fail "stderr does not name the checksum: $(cat "$errf")"
[ ! -e "$home/.local" ] || fail "something was installed"
ok

case_name="sha256.sum without the line"
new_home
nol="$root/noline-dist"
mkdir -p "$nol"
cp "$dist"/*.tar.gz "$nol/"
grep -v "  $archive\$" "$dist/sha256.sum" >"$nol/sha256.sum" || true
install /bin/bash "$nol"
[ "$rc" != 0 ] || fail "exit 0"
grep -qi checksum "$errf" || fail "stderr does not name the checksum: $(cat "$errf")"
[ ! -e "$home/.local" ] || fail "something was installed"
ok

# --- platform stubs
stubs="$root/stubs"
mkdir -p "$stubs"
stub_platform() { # <uname -s> <uname -m> <sysctl output or empty>
	cat >"$stubs/uname" <<STUB
#!/bin/sh
case "\$1" in
-s) echo $1 ;;
-m) echo $2 ;;
*) echo $1 ;;
esac
STUB
	cat >"$stubs/sysctl" <<STUB
#!/bin/sh
echo "$3"
STUB
	chmod 755 "$stubs/uname" "$stubs/sysctl"
}

case_name="unsupported OS"
new_home
stub_platform FreeBSD amd64 ""
install /bin/bash "$dist" "PATH=$stubs:$PATH"
[ "$rc" != 0 ] || fail "exit 0"
grep -q "unsupported platform: FreeBSD" "$errf" || fail "stderr: $(cat "$errf")"
grep -q "linux amd64" "$errf" || fail "stderr does not list the supported targets"
ok

case_name="unsupported linux arm64"
new_home
stub_platform Linux aarch64 ""
install /bin/bash "$dist" "PATH=$stubs:$PATH"
[ "$rc" != 0 ] || fail "exit 0"
grep -q "unsupported platform: Linux aarch64" "$errf" || fail "stderr: $(cat "$errf")"
ok

case_name="Rosetta picks arm64"
new_home
stub_platform Darwin x86_64 1
install /bin/bash "$dist" "PATH=$stubs:$PATH" DAIKU_NO_MODIFY_PATH=1
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
grep -q "daiku-darwin-arm64.tar.gz" "$out" || fail "stdout: $(cat "$out")"
ok

case_name="darwin x86_64 without Rosetta picks amd64"
new_home
stub_platform Darwin x86_64 0
install /bin/bash "$dist" "PATH=$stubs:$PATH" DAIKU_NO_MODIFY_PATH=1
[ "$rc" = 0 ] || fail "exit $rc: $(cat "$errf")"
grep -q "daiku-darwin-amd64.tar.gz" "$out" || fail "stdout: $(cat "$out")"
ok

# --- bad input
case_name="relative DAIKU_INSTALL_DIR"
new_home
install /bin/bash "$dist" DAIKU_INSTALL_DIR=relative/bin
[ "$rc" != 0 ] || fail "exit 0"
grep -q DAIKU_INSTALL_DIR "$errf" || fail "stderr: $(cat "$errf")"
ok

case_name="http base"
new_home
install /bin/bash "http://example.com/x"
[ "$rc" != 0 ] || fail "exit 0"
grep -q DAIKU_DOWNLOAD_BASE "$errf" || fail "stderr: $(cat "$errf")"
ok

case_name="bad DAIKU_VERSION"
new_home
install /bin/bash "$dist" 'DAIKU_VERSION=1.0;rm -rf'
[ "$rc" != 0 ] || fail "exit 0"
grep -q DAIKU_VERSION "$errf" || fail "stderr: $(cat "$errf")"
ok

case_name="empty HOME without DAIKU_INSTALL_DIR"
new_home
install /bin/bash "$dist" HOME=
[ "$rc" != 0 ] || fail "exit 0"
grep -q HOME "$errf" || fail "stderr: $(cat "$errf")"
[ ! -e /.local ] || fail "/.local exists"
ok

echo "all install.sh cases passed"
