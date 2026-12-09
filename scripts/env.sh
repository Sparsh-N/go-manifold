# Source this in Git Bash on Windows: `. scripts/env.sh`
# Puts the portable Go + MinGW-w64 toolchain (installed under ~/tools) on PATH.
# Not needed on Linux, where the system go and gcc are used.
export PATH="$HOME/tools/go/bin:$HOME/tools/mingw64/bin:$PATH"
export CGO_ENABLED=1
