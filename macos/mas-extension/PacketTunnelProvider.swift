// SPDX-License-Identifier: AGPL-3.0-or-later

import Foundation
import NetworkExtension

/// shortcut: uses NEProxySettings over local inbound instead of an L3 TUN/netstack;
/// upgrade to a full TUN TCP/UDP stack when non-proxy-aware apps or UDP need MAS routing.
final class PacketTunnelProvider: NEPacketTunnelProvider {
    private var proxyHost = "127.0.0.1"
    private var proxyPort = 10800

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        if let proto = protocolConfiguration as? NETunnelProviderProtocol,
           let cfg = proto.providerConfiguration {
            if let host = cfg["proxyHost"] as? String, !host.isEmpty {
                proxyHost = host
            }
            if let port = cfg["proxyPort"] as? Int, port > 0 && port <= 65535 {
                proxyPort = port
            } else if let portNum = cfg["proxyPort"] as? NSNumber, portNum.intValue > 0 && portNum.intValue <= 65535 {
                proxyPort = portNum.intValue
            }
        }

        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        let ipv4 = NEIPv4Settings(addresses: ["198.18.0.1"], subnetMasks: ["255.255.255.0"])
        settings.ipv4Settings = ipv4
        settings.mtu = 1500

        let proxy = NEProxySettings()
        let server = NEProxyServer(address: proxyHost, port: proxyPort)
        proxy.httpEnabled = true
        proxy.httpServer = server
        proxy.httpsEnabled = true
        proxy.httpsServer = server
        proxy.matchDomains = [""]
        proxy.exceptionList = ["127.0.0.1", "localhost", "*.local"]
        settings.proxySettings = proxy

        setTunnelNetworkSettings(settings) { err in
            completionHandler(err)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        completionHandler()
    }

    override func handleAppMessage(_ messageData: Data, completionHandler: ((Data?) -> Void)?) {
        guard let reply = completionHandler else { return }
        let payload: [String: Any] = [
            "ok": true,
            "running": true,
            "proxyHost": proxyHost,
            "proxyPort": proxyPort,
        ]
        reply(try? JSONSerialization.data(withJSONObject: payload))
    }
}
