import NetworkExtension

enum FlowFailure {
    static func make(_ code: NEAppProxyFlowError.Code) -> NSError {
        NSError(domain: NEAppProxyFlowError.errorDomain, code: code.rawValue, userInfo: nil)
    }

    static var proxyUnreachable: NSError { make(.hostUnreachable) }
    static var refused: NSError { make(.refused) }
    static var timedOut: NSError { make(.timedOut) }

    static func socks(_ rep: UInt8) -> NSError {
        switch rep {
        case 0x02, 0x05, 0x07, 0x08:
            return make(.refused)
        case 0x06:
            return make(.timedOut)
        default:
            return make(.hostUnreachable)
        }
    }

    static func http(_ status: Int?) -> NSError {
        guard let status = status else { return make(.hostUnreachable) }
        switch status {
        case 408, 504:
            return make(.timedOut)
        case 502, 503:
            return make(.hostUnreachable)
        case 400..<500:
            return make(.refused)
        default:
            return make(.hostUnreachable)
        }
    }
}
