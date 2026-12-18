# SPDX-License-Identifier: AGPL-3.0-or-later
import datetime
import hashlib
import unittest

from mas_signing import signing_identities


class SigningTests(unittest.TestCase):
    def test_requires_matching_store_profile_and_identities(self):
        now = datetime.datetime(2026, 1, 1)
        cert = b'test application certificate'
        fingerprint = hashlib.sha1(cert).hexdigest().upper()
        installer = '3rd Party Mac Developer Installer: Test (TEAM)'
        identities = f'{fingerprint} "Apple Distribution: Test (TEAM)"\n{"A" * 40} "{installer}"'
        profile = {
            'ApplicationIdentifierPrefix': ['TEAM'], 'TeamIdentifier': ['TEAM'], 'Platform': ['OSX'],
            'ExpirationDate': now + datetime.timedelta(days=1), 'DeveloperCertificates': [cert],
            'Entitlements': {'com.apple.application-identifier': 'TEAM.dev.anyproxy.app',
                             'com.apple.developer.team-identifier': 'TEAM'},
        }
        app, pkg, grants = signing_identities(profile, 'dev.anyproxy.app', identities, now)
        self.assertEqual((app, pkg, grants), (fingerprint, installer, profile['Entitlements']))
        for overrides in [{'ExpirationDate': now}, {'Platform': ['iOS']}, {'ProvisionedDevices': ['device']},
                          {'DeveloperCertificates': [b'wrong']}, {'TeamIdentifier': ['OTHER']}, {'ProvisionsAllDevices': True}]:
            with self.subTest(overrides=overrides), self.assertRaises(ValueError):
                signing_identities({**profile, **overrides}, 'dev.anyproxy.app', identities, now)
        with self.assertRaises(ValueError):
            signing_identities(profile, 'wrong.bundle', identities, now)
        with self.assertRaises(ValueError):
            signing_identities(profile, 'dev.anyproxy.app', identities.replace(installer, 'Developer ID Installer: Test (TEAM)'), now)
