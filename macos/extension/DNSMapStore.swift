import Foundation
import Network

final class DNSMapStore {
    static let shared = DNSMapStore()

    private struct Entry {
        let name: String
        var seen: TimeInterval
    }

    private let lock = NSLock()
    private var map: [String: [Entry]] = [:]
    private var order: [String] = []
    private let maxEntries = 1024
    private let maxDomainsPerIP = 8

    private init() {}

    func clear() {
        lock.lock()
        map.removeAll()
        order.removeAll()
        lock.unlock()
        removeLegacyFile()
    }

    func record(domain: String, ips: [String], now: TimeInterval = ProcessInfo.processInfo.systemUptime) {
        let name = domain.lowercased()
        guard !name.isEmpty, !ips.isEmpty else { return }

        lock.lock()
        for ip in ips {
            if map[ip] == nil {
                map[ip] = []
                order.append(ip)
                if order.count > maxEntries {
                    let overflow = order.count - maxEntries + 64
                    for evicted in order.prefix(overflow) { map[evicted] = nil }
                    order.removeFirst(min(overflow, order.count))
                }
            }
            var domains = map[ip] ?? []
            if let existing = domains.firstIndex(where: { $0.name == name }) {
                domains.remove(at: existing)
            } else if domains.count >= maxDomainsPerIP {
                domains.removeFirst()
            }
            domains.append(Entry(name: name, seen: now))
            map[ip] = domains
        }
        lock.unlock()
    }

    func domains(forIP ip: String) -> [String] {
        lock.lock()
        defer { lock.unlock() }
        guard let domains = map[ip] else { return [] }
        return domains.reversed().map { $0.name }
    }

    func latestDomain(forIP ip: String, maxAge: TimeInterval, now: TimeInterval = ProcessInfo.processInfo.systemUptime) -> String? {
        lock.lock()
        defer { lock.unlock() }
        guard let newest = map[ip]?.last, now - newest.seen <= maxAge,
              DNSMapStore.isSafeHostname(newest.name) else { return nil }
        return newest.name
    }

    static func isSafeHostname(_ name: String) -> Bool {
        guard !name.isEmpty, name.utf8.count <= 253, !name.hasPrefix("."), !name.hasSuffix(".") else { return false }
        for byte in name.utf8 {
            switch byte {
            case 0x30...0x39, 0x61...0x7A, 0x41...0x5A, 0x2E, 0x2D, 0x5F: continue
            default: return false
            }
        }
        if IPv4Address(name) != nil || IPv6Address(name) != nil { return false }
        return true
    }

    private func removeLegacyFile() {
        guard let url = FileManager.default
            .containerURL(forSecurityApplicationGroupIdentifier: "group.dev.anytools.shared")?
            .appendingPathComponent("dnsmap.json") else { return }
        try? FileManager.default.removeItem(at: url)
    }
}
