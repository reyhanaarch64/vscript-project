#!/bin/sh
set -eu

REPOSITORY="reyhanaarch64/geats-lang"
RELEASE_URL="https://github.com/${REPOSITORY}/releases/latest/download"

if ! command -v curl >/dev/null 2>&1; then
    echo "error: curl belum terpasang" >&2
    exit 1
fi

case "$(uname -s)" in
    Linux)  platform="linux" ;;
    Darwin) platform="darwin" ;;
    *)
        echo "error: OS ini belum didukung installer otomatis; download binary manual dari halaman releases." >&2
        exit 1
        ;;
esac

case "$(uname -m)" in
    x86_64|amd64) architecture="amd64" ;;
    aarch64|arm64) architecture="arm64" ;;
    i386|i486|i586|i686) architecture="386" ;;
    *)
        echo "error: arsitektur $(uname -m) belum didukung." >&2
        exit 1
        ;;
esac

if [ "$platform" = "darwin" ] && [ "$architecture" = "386" ]; then
    echo "error: macOS 32-bit tidak didukung." >&2
    exit 1
fi

if ! command -v tar >/dev/null 2>&1; then
    echo "error: tar belum terpasang" >&2
    exit 1
fi

archive="geats-${platform}-${architecture}.tar.gz"
temporary_directory="$(mktemp -d "${TMPDIR:-/tmp}/geats-install.XXXXXX")"
trap 'rm -rf "$temporary_directory"' 0 HUP INT TERM

echo "mengunduh geats untuk ${platform}/${architecture}..."
curl --fail --location --silent --show-error --retry 3 \
    "${RELEASE_URL}/${archive}" \
    --output "${temporary_directory}/${archive}"
tar -xzf "${temporary_directory}/${archive}" -C "$temporary_directory"

if [ -n "${PREFIX:-}" ]; then
    install_directory="${PREFIX}/bin"
else
    install_directory="${HOME}/.local/bin"
fi

mkdir -p "$install_directory"
install -m 755 "${temporary_directory}/geats" "${install_directory}/geats"
echo "geats berhasil dipasang di ${install_directory}/geats"

case ":${PATH}:" in
    *":${install_directory}:"*) ;;
    *)
        echo "tambahkan folder ini ke PATH kamu: ${install_directory}"
        ;;
esac

echo "jalankan 'geats --version' untuk memeriksa instalasi."
