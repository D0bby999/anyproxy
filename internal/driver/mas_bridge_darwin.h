// SPDX-License-Identifier: AGPL-3.0-or-later

#ifndef ANYPROXY_MAS_BRIDGE_DARWIN_H
#define ANYPROXY_MAS_BRIDGE_DARWIN_H

int anyproxy_mas_available(const char *extBundleID);
int anyproxy_mas_start(const char *extBundleID, const char *localizedName, const char *proxyHost, int proxyPort, char *errBuf, int errLen);
int anyproxy_mas_stop(char *errBuf, int errLen);
int anyproxy_mas_status(int *outState, char *msgBuf, int msgLen);

#endif
