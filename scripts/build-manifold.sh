#!/usr/bin/env bash
# Builds Manifold's C API (manifoldc) with CMake into third_party/install. Only needed
# for -tags manifold_system; the default build compiles the bundled csrc/ instead.
# Works on Linux (gcc/clang) and Windows (MinGW-w64 gcc via Git Bash/MSYS2).
set -euo pipefail

MANIFOLD_VERSION="${MANIFOLD_VERSION:-v3.5.5}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/third_party/manifold"
BUILD="$ROOT/third_party/build"
PREFIX="$ROOT/third_party/install"

if [ ! -d "$SRC" ]; then
  git clone --depth 1 --branch "$MANIFOLD_VERSION" https://github.com/elalish/manifold.git "$SRC"
fi

# MANIFOLD_DOWNLOADS=ON: the C API requires CrossSection, which needs Clipper2;
# Manifold fetches a pinned Clipper2 version via FetchContent.
cmake -S "$SRC" -B "$BUILD" -G Ninja \
  -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_INSTALL_PREFIX="$PREFIX" \
  -DBUILD_SHARED_LIBS=OFF \
  -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
  -DMANIFOLD_CBIND=ON \
  -DMANIFOLD_PAR=OFF \
  -DMANIFOLD_TEST=OFF \
  -DMANIFOLD_PYBIND=OFF \
  -DMANIFOLD_DOWNLOADS=ON
cmake --build "$BUILD" --parallel
cmake --install "$BUILD"
echo "Installed to $PREFIX"
