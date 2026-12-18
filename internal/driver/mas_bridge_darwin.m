// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin && mas && mas_tunnel

#import <Foundation/Foundation.h>
#import <NetworkExtension/NetworkExtension.h>
#include <string.h>
#include "mas_bridge_darwin.h"

static void mas_write_cstr(char *buf, int len, NSString *str) {
    if (!buf || len <= 0) return;
    if (!str) {
        buf[0] = '\0';
        return;
    }
    const char *utf8 = [str UTF8String];
    if (!utf8) {
        buf[0] = '\0';
        return;
    }
    strlcpy(buf, utf8, (size_t)len);
}

static BOOL mas_wait_sema(dispatch_semaphore_t sema, double timeoutSec) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:timeoutSec];
    if ([NSThread isMainThread]) {
        while (dispatch_semaphore_wait(sema, DISPATCH_TIME_NOW) != 0) {
            if ([deadline timeIntervalSinceNow] <= 0) return NO;
            @autoreleasepool {
                [[NSRunLoop currentRunLoop] runMode:NSDefaultRunLoopMode beforeDate:[NSDate dateWithTimeIntervalSinceNow:0.02]];
            }
        }
        return YES;
    }
    return dispatch_semaphore_wait(sema, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(timeoutSec * NSEC_PER_SEC))) == 0;
}

static BOOL mas_wait_tunnel_status(NETunnelProviderSession *session, BOOL wantConnected, double timeoutSec) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:timeoutSec];
    while ([deadline timeIntervalSinceNow] > 0) {
        NEVPNStatus st = session.status;
        if (wantConnected) {
            if (st == NEVPNStatusConnected) return YES;
            if (st == NEVPNStatusDisconnected || st == NEVPNStatusInvalid) return NO;
        } else {
            if (st == NEVPNStatusDisconnected || st == NEVPNStatusInvalid) return YES;
        }
        if ([NSThread isMainThread]) {
            @autoreleasepool {
                [[NSRunLoop currentRunLoop] runMode:NSDefaultRunLoopMode beforeDate:[NSDate dateWithTimeIntervalSinceNow:0.05]];
            }
        } else {
            [NSThread sleepForTimeInterval:0.05];
        }
    }
    return wantConnected ? (session.status == NEVPNStatusConnected)
                         : (session.status == NEVPNStatusDisconnected || session.status == NEVPNStatusInvalid);
}

static NETunnelProviderManager *mas_load_manager(NSError **outErr) {
    __block NETunnelProviderManager *found = nil;
    __block NSError *loadErr = nil;
    dispatch_semaphore_t sema = dispatch_semaphore_create(0);
    [NETunnelProviderManager loadAllFromPreferencesWithCompletionHandler:^(NSArray<NETunnelProviderManager *> *managers, NSError *error) {
        loadErr = error;
        if (managers.count > 0) {
            found = managers.firstObject;
        }
        dispatch_semaphore_signal(sema);
    }];
    if (!mas_wait_sema(sema, 10.0)) {
        if (outErr) {
            *outErr = [NSError errorWithDomain:@"AnyProxyMAS" code:-1 userInfo:@{NSLocalizedDescriptionKey: @"Timed out loading Packet Tunnel preferences"}];
        }
        return nil;
    }
    if (outErr) *outErr = loadErr;
    return found;
}

int anyproxy_mas_available(const char *extBundleID) {
    @autoreleasepool {
        if (!extBundleID) return 0;
        NSString *extID = [NSString stringWithUTF8String:extBundleID];
        NSString *plugIns = [[NSBundle mainBundle] builtInPlugInsPath];
        if (!plugIns) return 0;
        NSString *extPath = [plugIns stringByAppendingPathComponent:[NSString stringWithFormat:@"%@.appex", extID]];
        BOOL isDir = NO;
        return ([[NSFileManager defaultManager] fileExistsAtPath:extPath isDirectory:&isDir] && isDir) ? 1 : 0;
    }
}

int anyproxy_mas_start(const char *extBundleID, const char *localizedName, const char *proxyHost, int proxyPort, char *errBuf, int errLen) {
    @autoreleasepool {
        NSString *extID = extBundleID ? [NSString stringWithUTF8String:extBundleID] : @"dev.anyproxy.app.tunnel";
        NSString *desc = localizedName ? [NSString stringWithUTF8String:localizedName] : @"AnyProxy Tunnel";
        NSString *host = (proxyHost && proxyHost[0] != '\0') ? [NSString stringWithUTF8String:proxyHost] : @"127.0.0.1";
        int port = (proxyPort > 0 && proxyPort <= 65535) ? proxyPort : 10800;

        NSError *err = nil;
        NETunnelProviderManager *manager = mas_load_manager(&err);
        if (err) {
            mas_write_cstr(errBuf, errLen, err.localizedDescription);
            return -1;
        }
        if (!manager) {
            manager = [[NETunnelProviderManager alloc] init];
        }

        NETunnelProviderProtocol *proto = [[NETunnelProviderProtocol alloc] init];
        proto.providerBundleIdentifier = extID;
        proto.serverAddress = @"127.0.0.1";
        proto.providerConfiguration = @{
            @"proxyHost": host,
            @"proxyPort": @(port),
        };
        manager.protocolConfiguration = proto;
        manager.localizedDescription = desc;
        manager.enabled = YES;

        __block NSError *saveErr = nil;
        dispatch_semaphore_t saveSema = dispatch_semaphore_create(0);
        [manager saveToPreferencesWithCompletionHandler:^(NSError *error) {
            saveErr = error;
            dispatch_semaphore_signal(saveSema);
        }];
        if (!mas_wait_sema(saveSema, 10.0) || saveErr) {
            mas_write_cstr(errBuf, errLen, saveErr ? saveErr.localizedDescription : @"Timed out saving Packet Tunnel preferences");
            return -1;
        }

        manager = mas_load_manager(&err);
        if (!manager || err) {
            mas_write_cstr(errBuf, errLen, err ? err.localizedDescription : @"Failed to reload Packet Tunnel manager");
            return -1;
        }

        NETunnelProviderSession *session = (NETunnelProviderSession *)manager.connection;
        if (session.status == NEVPNStatusConnected) {
            return 0;
        }

        NSError *startErr = nil;
        if (![session startVPNTunnelAndReturnError:&startErr]) {
            mas_write_cstr(errBuf, errLen, startErr ? startErr.localizedDescription : @"Failed to start Packet Tunnel");
            return -1;
        }
        if (!mas_wait_tunnel_status(session, YES, 15.0)) {
            [session stopVPNTunnel];
            mas_write_cstr(errBuf, errLen, @"Timed out waiting for Packet Tunnel to connect");
            return -1;
        }
        return 0;
    }
}

int anyproxy_mas_stop(char *errBuf, int errLen) {
    @autoreleasepool {
        NSError *err = nil;
        NETunnelProviderManager *manager = mas_load_manager(&err);
        if (err) {
            mas_write_cstr(errBuf, errLen, err.localizedDescription);
            return -1;
        }
        if (!manager) return 0;

        NETunnelProviderSession *session = (NETunnelProviderSession *)manager.connection;
        NEVPNStatus before = session.status;
        if (before != NEVPNStatusDisconnected && before != NEVPNStatusInvalid) {
            [session stopVPNTunnel];
            if (!mas_wait_tunnel_status(session, NO, 10.0)) {
                mas_write_cstr(errBuf, errLen, @"Timed out waiting for Packet Tunnel to stop");
                return -1;
            }
        }
        return 0;
    }
}

int anyproxy_mas_status(int *outState, char *msgBuf, int msgLen) {
    @autoreleasepool {
        NSError *err = nil;
        NETunnelProviderManager *manager = mas_load_manager(&err);
        if (err) {
            if (outState) *outState = 0;
            mas_write_cstr(msgBuf, msgLen, err.localizedDescription);
            return -1;
        }
        if (!manager) {
            if (outState) *outState = 0;
            mas_write_cstr(msgBuf, msgLen, @"Packet Tunnel not configured");
            return 0;
        }
        if (outState) *outState = (int)manager.connection.status;
        mas_write_cstr(msgBuf, msgLen, @"");
        return 0;
    }
}
