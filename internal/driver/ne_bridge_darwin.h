// SPDX-License-Identifier: AGPL-3.0-or-later

#ifndef ANYPROXY_NE_BRIDGE_DARWIN_H
#define ANYPROXY_NE_BRIDGE_DARWIN_H

int anyproxy_ne_available(const char *extBundleID);

int anyproxy_ne_start(const char *extBundleID, const char *localizedName, char *errBuf, int errLen);

int anyproxy_ne_stop(char *errBuf, int errLen);

int anyproxy_ne_status(int *outState, char *msgBuf, int msgLen);

int anyproxy_ne_send_message(const char *jsonStr, char *outBuf, int outLen, char *errBuf, int errLen);

#endif
