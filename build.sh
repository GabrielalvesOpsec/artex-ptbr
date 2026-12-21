#!/usr/bin/env bash
# ARTEX cross-platform release builder.
#
# The default mode builds one target and embeds the already-exported frontend.
# `./build.sh --release` builds and packages all supported desktop/server targets.
#
# Environment variables:
#   ARTEX_TARGET_OS=linux             One target OS in single-target mode.
#   ARTEX_TARGET_ARCH=amd64           One target arch in single-target mode.
#   ARTEX_TARGETS=linux/amd64,...     Comma-separated targets for multi-target mode.
#   ARTEX_BUILD_VERSION=v0.3.41       Version embedded in the binary and archive name.
#   ARTEX_OUTPUT=/path/to/artex       Explicit binary path in single-target mode.
#   ARTEX_OUTPUT_DIR=dist             Directory for default binary paths.
#   ARTEX_PACKAGE=1                   Create a zip archive for each target.
#   ARTEX_PACKAGE_DIR=dist            Directory for release archives.
#   ARTEX_COMPRESS=off                UPX mode: off, auto, or required.
#   ARTEX_UPX_ARGS="--best --lzma"    Arguments passed to UPX.
#   ARTEX_SKIP_FRONTEND=1             Reuse server/webui/dist (for CI artifact builds).
#   ARTEX_SKIP_NPM_CI=1               Skip npm ci while rebuilding the frontend.
#   ARTEX_GOSUMDB=sum.golang.org      Go checksum database.
#   ARTEX_UPDATE_REPO=owner/repo      Release repository baked into in-app updates
#                                     (empty = online update disabled, fail closed).
set -euo pipefail

cd "$(cd "$(dirname "$0")" && pwd)"

# shellcheck source=scripts/deploy-lib.sh
. ./scripts/deploy-lib.sh

usage() {
  if [ "$ARTEX_SCRIPT_LANG" = "zh" ]; then
    cat <<'EOF'
用法：
  ./build.sh                         编译当前系统当前架构
  ./build.sh --target linux/amd64   编译一个指定目标
  ./build.sh --release               编译并打包全部支持的目标

选项：
  --release              构建 Linux、macOS、Windows 的 amd64/arm64 目标并生成 zip
  --target OS/ARCH       设置单个目标，例如 windows/amd64
  --upx                  强制使用 UPX 压缩二进制（可能影响部分 Linux 环境兼容性）
  --no-compress          不使用 UPX，仅使用 Go linker 裁剪并压缩 zip
  --help                 显示帮助

多目标列表可通过 ARTEX_TARGETS 覆盖，例如：
  ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
EOF
  elif [ "$ARTEX_SCRIPT_LANG" = "pt-BR" ]; then
    cat <<'EOF'
Uso:
  ./build.sh                         Compila para o SO/arquitetura atual
  ./build.sh --target linux/amd64    Compila para um alvo específico
  ./build.sh --release               Compila e empacota todos os alvos suportados

Opções:
  --release              Compila alvos amd64/arm64 para Linux, macOS e Windows em arquivos zip
  --target OS/ARCH       Define um alvo único, ex.: windows/amd64
  --upx                  Exige compressão UPX do binário (pode afetar alguns ambientes Linux)
  --no-compress          Pula UPX; usa apenas strip do linker Go e compressão zip
  --help                 Exibe esta ajuda

Personalize a lista de alvos via ARTEX_TARGETS, ex.:
  ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
EOF
  else
    cat <<'EOF'
Usage:
  ./build.sh                         Build for current OS/ARCH
  ./build.sh --target linux/amd64    Build for a specific target
  ./build.sh --release               Build and package all supported targets

Options:
  --release              Build amd64/arm64 targets for Linux, macOS, Windows and create zips
  --target OS/ARCH       Set a single target, e.g. windows/amd64
  --upx                  Require UPX binary compression (may affect some Linux environments)
  --no-compress          Skip UPX; use Go linker stripping and zip compression only
  --help                 Show this help

Override target list via ARTEX_TARGETS, e.g.:
  ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
EOF
  fi
}

RELEASE_TARGETS_DEFAULT="linux/amd64,linux/arm64,darwin/amd64,darwin/arm64,windows/amd64"
ARTEX_RELEASE="${ARTEX_RELEASE:-0}"
ARTEX_COMPRESS="${ARTEX_COMPRESS:-off}"
ARTEX_PACKAGE="${ARTEX_PACKAGE:-0}"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --release)
      ARTEX_RELEASE=1
      ARTEX_PACKAGE=1
      shift
      ;;
    --target)
      [ "$#" -ge 2 ] || die_l "--target 需要 OS/ARCH 参数" "--target requires an OS/ARCH value" "--target exige um valor OS/ARCH"
      target_arg="$2"
      case "$target_arg" in
        */*)
          ARTEX_TARGET_OS="${target_arg%%/*}"
          ARTEX_TARGET_ARCH="${target_arg##*/}"
          ARTEX_TARGETS="$target_arg"
          ;;
        *) die_l "目标必须是 OS/ARCH，例如 linux/amd64" "Target must be OS/ARCH, e.g. linux/amd64" "O alvo deve estar no formato OS/ARCH, ex.: linux/amd64" ;;
      esac
      shift 2
      ;;
    --no-compress)
      ARTEX_COMPRESS=0
      shift
      ;;
    --upx)
      ARTEX_COMPRESS=required
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *) die_l "未知参数：$1（使用 --help 查看用法）" "Unknown option: $1 (use --help for usage)" "Opção desconhecida: $1 (use --help para ajuda)" ;;
  esac
done

command -v go >/dev/null 2>&1 || die_l "未检测到 Go（项目需要 Go 1.26 或更高版本）" "Go not found (Go 1.26 or newer is required)" "Go não encontrado (é necessário Go 1.26 ou superior)"
ARTEX_GOSUMDB="${ARTEX_GOSUMDB:-sum.golang.org}"
if [ -z "${ARTEX_BUILD_VERSION:-}" ]; then
  if command -v git >/dev/null 2>&1 && git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    ARTEX_BUILD_VERSION="$(git describe --tags --always --dirty)"
  else
    ARTEX_BUILD_VERSION="dev"
  fi
fi
# Release tags are commonly passed as v0.3.3; keep the binary version consistent.
ARTEX_BUILD_VERSION="${ARTEX_BUILD_VERSION#v}"
ARTEX_UPDATE_REPO="${ARTEX_UPDATE_REPO:-}"
UPDATE_LDFLAGS=""
if [ -n "$ARTEX_UPDATE_REPO" ]; then
  if ! printf '%s' "$ARTEX_UPDATE_REPO" | grep -Eq '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'; then
    die_l "ARTEX_UPDATE_REPO 格式无效（应为 owner/repo）" "Invalid ARTEX_UPDATE_REPO (expected owner/repo)" "ARTEX_UPDATE_REPO inválido (esperado owner/repo)"
  fi
  UPDATE_LDFLAGS="-X github.com/Autumn-27/artex/selfupdate.Repo=${ARTEX_UPDATE_REPO}"
  export NEXT_PUBLIC_ARTEX_REPO="$ARTEX_UPDATE_REPO"
else
  warn_l "未设置 ARTEX_UPDATE_REPO：一键在线更新与前端发布源同步已禁用（fail closed）。" \
         "ARTEX_UPDATE_REPO is unset: in-app updates and release-source sync are disabled (fail closed)." \
         "ARTEX_UPDATE_REPO não definido: atualizações online no app permanecem desabilitadas (fail-closed)."
fi
ARTEX_OUTPUT_DIR="${ARTEX_OUTPUT_DIR:-dist}"
ARTEX_PACKAGE_DIR="${ARTEX_PACKAGE_DIR:-$ARTEX_OUTPUT_DIR}"
ARTEX_UPX_ARGS="${ARTEX_UPX_ARGS:---best --lzma}"

if [ "${ARTEX_RELEASE}" = "1" ]; then
  ARTEX_TARGETS="${ARTEX_TARGETS:-$RELEASE_TARGETS_DEFAULT}"
else
  ARTEX_TARGET_OS="${ARTEX_TARGET_OS:-$(GOSUMDB="$ARTEX_GOSUMDB" go env GOOS)}"
  ARTEX_TARGET_ARCH="${ARTEX_TARGET_ARCH:-$(GOSUMDB="$ARTEX_GOSUMDB" go env GOARCH)}"
  ARTEX_TARGETS="${ARTEX_TARGETS:-${ARTEX_TARGET_OS}/${ARTEX_TARGET_ARCH}}"
fi

if [ "${ARTEX_SKIP_FRONTEND:-0}" = "1" ]; then
  [ -d server/webui/dist ] || die_l "ARTEX_SKIP_FRONTEND=1 但 server/webui/dist 不存在" "ARTEX_SKIP_FRONTEND=1 but server/webui/dist does not exist" "ARTEX_SKIP_FRONTEND=1 mas server/webui/dist não existe"
else
  command -v npm >/dev/null 2>&1 || die_l "未检测到 npm（前端静态构建需要 Node.js/npm）" "npm not found (Node.js/npm is required for static frontend build)" "npm não encontrado (Node.js/npm é necessário para compilar o frontend estático)"
  command -v rsync >/dev/null 2>&1 || die_l "未检测到 rsync" "rsync not found" "rsync não encontrado"
  info_l "构建前端静态资源" "Building static frontend assets" "Compilando assets estáticos do frontend"
  if [ "${ARTEX_SKIP_NPM_CI:-0}" != "1" ]; then
    (cd web && npm ci)
  fi
  (cd web && npm run build:static)
  info_l "同步前端资源到 server/webui/dist" "Syncing frontend assets to server/webui/dist" "Sincronizando assets do frontend em server/webui/dist"
  mkdir -p server/webui/dist
  rsync -a --delete web/out/ server/webui/dist/
fi

compress_binary() {
  binary="$1"
  goos="$2"
  case "$ARTEX_COMPRESS" in
    0|off|false|none)
      info_l "跳过 UPX：$binary" "Skipping UPX: $binary" "Pulando UPX: $binary"
      return 0
      ;;
    auto|required|true|1) ;;
    *) die_l "ARTEX_COMPRESS 必须是 off、auto 或 required" "ARTEX_COMPRESS must be off, auto, or required" "ARTEX_COMPRESS deve ser off, auto ou required" ;;
  esac

  if ! command -v upx >/dev/null 2>&1; then
    if [ "$ARTEX_COMPRESS" = "required" ]; then
      die_l "ARTEX_COMPRESS=required 但未检测到 upx" "ARTEX_COMPRESS=required but upx was not found" "ARTEX_COMPRESS=required mas upx não foi encontrado"
    fi
    warn_l "未检测到 upx，保留 linker 压缩结果：$binary" "upx not found; keeping linker-stripped binary: $binary" "upx não encontrado; mantendo binário apenas com strip do linker: $binary"
    return 0
  fi

  before=$(wc -c < "$binary" | tr -d ' ')
  upx_args="$ARTEX_UPX_ARGS"
  [ "$goos" = "darwin" ] && upx_args="$upx_args --force-macos"
  # shellcheck disable=SC2086
  if ! upx $upx_args -- "$binary"; then
    if [ "$ARTEX_COMPRESS" = "required" ]; then
      die_l "UPX 压缩失败：$binary" "UPX compression failed: $binary" "Falha na compressão UPX: $binary"
    fi
    warn_l "UPX 不支持该目标格式，保留未压缩二进制：$binary" "UPX does not support this target; keeping uncompressed binary: $binary" "UPX não suporta este alvo; mantendo binário sem compressão UPX: $binary"
    return 0
  fi
  after=$(wc -c < "$binary" | tr -d ' ')
  ok_l "UPX 压缩完成：$binary (${before} -> ${after} bytes)" "UPX compression complete: $binary (${before} -> ${after} bytes)" "Compressão UPX concluída: $binary (${before} -> ${after} bytes)"
}

package_binary() {
  binary="$1"
  goos="$2"
  goarch="$3"
  package_name="artex-${ARTEX_BUILD_VERSION}-${goos}-${goarch}"
  package_root="${ARTEX_PACKAGE_DIR}/${package_name}"
  archive="${ARTEX_PACKAGE_DIR}/${package_name}.zip"

  command -v zip >/dev/null 2>&1 || die_l "打包需要 zip" "zip is required for packaging" "zip é necessário para empacotamento"
  rm -rf "$package_root" "$archive"
  mkdir -p "$package_root"
  cp "$binary" "$package_root/"
  if [ "$goos" = "windows" ]; then
    cp start.bat "$package_root/"
  else
    cp start.sh "$package_root/"
    chmod +x "$package_root/start.sh"
  fi
  cp -R skills "$package_root/"
  cp config.example.json "$package_root/"
  if [ -f README.md ]; then cp README.md "$package_root/"; fi
  (cd "$ARTEX_PACKAGE_DIR" && zip -q -r -9 "$(basename "$archive")" "$(basename "$package_root")")
  rm -rf "$package_root"
  ok_l "Release 压缩包：$archive" "Release archive: $archive" "Pacote de release: $archive"
}

build_target() {
  target="$1"
  case "$target" in
    */*) ;;
    *) die_l "无效目标：$target（必须是 OS/ARCH）" "Invalid target: $target (must be OS/ARCH)" "Alvo inválido: $target (deve ser OS/ARCH)" ;;
  esac
  goos="${target%%/*}"
  goarch="${target##*/}"
  case "$goos" in
    linux|darwin|windows) ;;
    *) die_l "不支持的系统：$goos（支持 linux、darwin、windows）" "Unsupported OS: $goos (supported: linux, darwin, windows)" "SO não suportado: $goos (suportados: linux, darwin, windows)" ;;
  esac

  binary_name="artex"
  [ "$goos" = "windows" ] && binary_name="artex.exe"
  if [ -n "${ARTEX_OUTPUT:-}" ] && [ "$ARTEX_RELEASE" != "1" ]; then
    output="$ARTEX_OUTPUT"
  else
    output="${ARTEX_OUTPUT_DIR}/artex-${goos}-${goarch}/${binary_name}"
  fi
  mkdir -p "$(dirname "$output")"

  info_l "编译 ${goos}/${goarch}，版本 ${ARTEX_BUILD_VERSION}" "Building ${goos}/${goarch}, version ${ARTEX_BUILD_VERSION}" "Compilando ${goos}/${goarch}, versão ${ARTEX_BUILD_VERSION}"
  GOSUMDB="$ARTEX_GOSUMDB" \
  CGO_ENABLED=0 \
  GOOS="$goos" \
  GOARCH="$goarch" \
  go build \
    -tags embedui \
    -trimpath \
    -ldflags "-s -w -buildid= -X main.version=${ARTEX_BUILD_VERSION} ${UPDATE_LDFLAGS}" \
    -o "$output" \
    ./cmd/artex

  compress_binary "$output" "$goos"
  if command -v file >/dev/null 2>&1; then file "$output"; fi
  if [ "$ARTEX_PACKAGE" = "1" ]; then package_binary "$output" "$goos" "$goarch"; fi
  ok_l "编译完成：$output" "Build complete: $output" "Compilação concluída: $output"
}

write_checksums() {
  [ "$ARTEX_PACKAGE" = "1" ] || return 0
  checksum_file="$ARTEX_PACKAGE_DIR/SHA256SUMS"
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$ARTEX_PACKAGE_DIR" && for archive in *.zip; do sha256sum "$archive"; done > "$(basename "$checksum_file")")
  elif command -v shasum >/dev/null 2>&1; then
    (cd "$ARTEX_PACKAGE_DIR" && for archive in *.zip; do shasum -a 256 "$archive"; done > "$(basename "$checksum_file")")
  else
    warn_l "未检测到 sha256sum 或 shasum，跳过 SHA256SUMS" "Neither sha256sum nor shasum found; skipping SHA256SUMS" "Nem sha256sum nem shasum encontrados; pulando SHA256SUMS"
    return 0
  fi
  ok_l "校验文件：$checksum_file" "Checksums written: $checksum_file" "Arquivo de checksums gerado: $checksum_file"
}

mkdir -p "$ARTEX_OUTPUT_DIR"
if [ "$ARTEX_PACKAGE" = "1" ]; then mkdir -p "$ARTEX_PACKAGE_DIR"; fi

old_ifs="$IFS"
IFS=','
read -r -a targets <<< "$ARTEX_TARGETS"
IFS="$old_ifs"
[ "${#targets[@]}" -gt 0 ] || die_l "ARTEX_TARGETS 不能为空" "ARTEX_TARGETS cannot be empty" "ARTEX_TARGETS não pode estar vazio"
for target in "${targets[@]}"; do
  target="${target//[[:space:]]/}"
  [ -n "$target" ] || continue
  build_target "$target"
done

if [ "$ARTEX_PACKAGE" = "1" ]; then
  write_checksums
  info_l "Release 包已生成于：$ARTEX_PACKAGE_DIR" "Release archives generated in: $ARTEX_PACKAGE_DIR" "Pacotes de release gerados em: $ARTEX_PACKAGE_DIR"
fi
