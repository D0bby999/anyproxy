# SPDX-License-Identifier: AGPL-3.0-or-later
import datetime
import hashlib
import plistlib
import re
import subprocess
import sys
from pathlib import Path


def signing_identities(profile, bundle, identities, now):
    team = profile['TeamIdentifier'][0]
    grants = profile['Entitlements']
    app_id = grants.get('com.apple.application-identifier')
    if profile['ExpirationDate'] <= now:
        raise ValueError('Mac App Store profile has expired')
    if profile.get('ProvisionedDevices') or profile.get('ProvisionsAllDevices') or grants.get('com.apple.security.get-task-allow'):
        raise ValueError('Expected a Mac App Store distribution profile')
    if 'OSX' not in profile['Platform'] or app_id != f"{profile['ApplicationIdentifierPrefix'][0]}.{bundle}" or grants.get('com.apple.developer.team-identifier') != team:
        raise ValueError('Wrong Mac App Store bundle, platform or team')
    certs = {hashlib.sha1(cert).hexdigest().upper() for cert in profile['DeveloperCertificates']}
    app = installer = None
    for fingerprint, name in re.findall(r'([A-F0-9]{40}) "([^"]+)"', identities):
        if not name.endswith(f'({team})'):
            continue
        if name.startswith(('Apple Distribution:', '3rd Party Mac Developer Application:')) and fingerprint in certs:
            app = fingerprint
        if name.startswith(('3rd Party Mac Developer Installer:', 'Mac Installer Distribution:')):
            installer = name
    if not app or not installer:
        raise ValueError('Missing matching Apple Distribution or Mac Installer Distribution identity with private key')
    return app, installer, {'com.apple.application-identifier': app_id, 'com.apple.developer.team-identifier': team}


if __name__ == '__main__':
    source, bundle, dest = sys.argv[1:]
    profile = plistlib.loads(Path(source).read_bytes())
    identities = subprocess.check_output(['security', 'find-identity', '-v'], text=True)
    try:
        app, installer, grants = signing_identities(profile, bundle, identities, datetime.datetime.now(datetime.timezone.utc).replace(tzinfo=None))
    except (KeyError, IndexError, ValueError) as err:
        sys.exit(f'Cannot sign Mac App Store package: {err}')
    entitlements = plistlib.loads(Path(dest).read_bytes())
    entitlements.update(grants)
    Path(dest).write_bytes(plistlib.dumps(entitlements))
    print(app, installer, sep='\n')
