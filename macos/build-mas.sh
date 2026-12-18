#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
set -euo pipefail

mode=${1:-build-mas}
[[ $mode == build-mas || $mode == package-mas ]] || { echo 'Use make build-mas or make package-mas' >&2; exit 1; }
: "${VERSION:?Use make build-mas or make package-mas}"
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Expected major.minor.patch' >&2; exit 1; }
mkdir -p dist
work=$(mktemp -d "$PWD/dist/mas.XXXXXX")
trap 'rm -rf "$work"' EXIT
app="$work/AnyProxy.app"
contents="$app/Contents"
resources="$contents/Resources"
plist="$contents/Info.plist"
entitlements="$work/entitlements.plist"
mkdir -p "$contents/MacOS" "$resources" "$work/icon.iconset"
cp build/darwin/AnyProxy.mas.entitlements "$entitlements"
bundle=dev.anyproxy.app
number=$VERSION
output=dist/AnyProxy-mas-test.pkg
signer=-
installer=()
if [[ $mode == package-mas ]]; then
    [[ -f ${APP_PROVISION_PROFILE:-} ]] || { echo 'Set APP_PROVISION_PROFILE to the Mac App Store distribution profile' >&2; exit 1; }
    [[ ${MAS_BUILD_NUMBER:-} =~ ^[1-9][0-9]{0,3}(\.[0-9]{1,2}){0,2}$ ]] || { echo 'Invalid MAS_BUILD_NUMBER' >&2; exit 1; }
    number=$MAS_BUILD_NUMBER
    output=dist/AnyProxy-mas.pkg
    # macOS cp preserves browser quarantine even with -X; Apple rejects it (91109).
    cat "$APP_PROVISION_PROFILE" > "$contents/embedded.provisionprofile"
    security cms -D -i "$contents/embedded.provisionprofile" -o "$work/profile.plist"
    python3 macos/mas_signing.py "$work/profile.plist" "$bundle" "$entitlements" > "$work/identities"
    signer=$(head -1 "$work/identities")
    installer=(--sign "$(tail -1 "$work/identities")")
fi

MACOSX_DEPLOYMENT_TARGET=11.0 "${WAILS:-wails}" build -platform darwin/universal -nopackage -tags mas -o AnyProxy-mas \
    -ldflags "-s -w -X github.com/D0bby999/anyproxy/internal/update.Current=$VERSION"
cp build/bin/AnyProxy-mas "$contents/MacOS/AnyProxy"
for arch in arm64 x86_64; do
    xcrun lipo "$contents/MacOS/AnyProxy" -verify_arch "$arch"
done
cp LICENSE NOTICE "$resources/"
/usr/libexec/PlistBuddy -c 'Add :CFBundlePackageType string APPL' \
    -c 'Add :CFBundleName string AnyProxy' -c 'Add :CFBundleExecutable string AnyProxy' \
    -c "Add :CFBundleIdentifier string $bundle" -c "Add :CFBundleVersion string $number" \
    -c "Add :CFBundleShortVersionString string $VERSION" -c 'Add :CFBundleIconFile string icon.icns' \
    -c 'Add :LSApplicationCategoryType string public.app-category.utilities' \
    -c 'Add :LSMinimumSystemVersion string 11.0' -c 'Add :NSHighResolutionCapable bool true' \
    -c 'Add :NSLocalNetworkUsageDescription string AnyProxy connects to proxy servers you configure on your local network.' "$plist"
for size in 16 32 128 256 512; do
    sips -Z "$size" build/appicon.png --out "$work/icon.iconset/icon_${size}x${size}.png" >/dev/null
    sips -Z "$((size * 2))" build/appicon.png --out "$work/icon.iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$work/icon.iconset" -o "$resources/icon.icns"
plutil -lint "$plist" "$entitlements"
codesign --force --entitlements "$entitlements" --sign "$signer" "$app"
chmod -R u=rwX,go=rX "$app"
attributes=$(xattr -r "$app")
if [[ $attributes == *com.apple.quarantine* ]]; then
    echo 'Mac App Store bundle contains quarantined files' >&2
    exit 1
fi
codesign --verify --deep --strict "$app"
codesign -d --entitlements - --xml "$app" > "$work/signed.plist"
python3 - "$entitlements" "$work/signed.plist" <<'PY'
import plistlib, sys
from pathlib import Path
expected, signed = (plistlib.loads(Path(path).read_bytes()) for path in sys.argv[1:])
required = ['app-sandbox', 'network.client', 'network.server']
if expected != signed or not all(signed.get('com.apple.security.' + key) is True for key in required):
    sys.exit('Invalid Mac App Store sandbox entitlements')
PY
productbuild --component "$app" /Applications "${installer[@]+"${installer[@]}"}" "$work/AnyProxy.pkg"
if [[ $mode == package-mas ]]; then
    pkgutil --check-signature "$work/AnyProxy.pkg"
fi
mv -f "$work/AnyProxy.pkg" "$output"
echo "Built $output ($bundle $VERSION, build $number)"
