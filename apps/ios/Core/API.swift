import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

enum WalletError: LocalizedError, Equatable {
    case invalidServer, revoked, forbidden, invalidCode, rejected, conflict, throttled, redirect, response, unavailable

    var errorDescription: String? {
        switch self {
        case .invalidServer: return "Enter the HTTPS server address only, including the port if needed."
        case .revoked: return "This device’s access expired or was revoked. Pair again to continue."
        case .forbidden: return "Access denied. Reconnect to update your spaces and permissions."
        case .invalidCode: return "Pairing failed. Verify the server and request a fresh code in the web app."
        case .rejected: return "The server rejected this request. Check your selection and values."
        case .conflict: return "The transaction ID is already in use. Check history before making another entry."
        case .throttled: return "Too many requests. Wait a moment before trying again."
        case .redirect: return "Redirect blocked. Use the final HTTPS server address."
        case .response: return "Unexpected server response. Check the Open Wallet server version."
        case .unavailable: return "Cannot connect. Check LAN or VPN access, server availability and certificate trust."
        }
    }
}

struct Server {
    let origin: URL

    init(_ input: String) throws {
        let address = input.trimmingCharacters(in: .whitespacesAndNewlines)
        guard address.utf8.allSatisfy({ (33...126).contains($0) }),
              !address.contains("%"), !address.contains("\\"), !address.hasSuffix(":"),
              !address.hasSuffix(":/"),
              let parts = URLComponents(string: address),
              parts.scheme?.lowercased() == "https",
              let host = parts.host, host.wholeMatch(of: #/[a-zA-Z0-9.\-]+|\[[0-9a-fA-F:.]+\]/#) != nil,
              parts.user == nil, parts.password == nil, parts.query == nil, parts.fragment == nil,
              parts.path == "" || parts.path == "/",
              (1...65535).contains(parts.port ?? 443),
              let origin = parts.url else { throw WalletError.invalidServer }
        self.origin = origin
    }
}

protocol Transport {
    func send(_ request: URLRequest) async throws -> (Data, URLResponse)
}

final class SessionPolicy: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}

struct HTTPS: Transport {
    private static let session: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.urlCache = nil
        config.httpCookieStorage = nil
        config.httpShouldSetCookies = false
        config.urlCredentialStorage = nil
        config.timeoutIntervalForRequest = 15
        config.timeoutIntervalForResource = 30
        return URLSession(configuration: config, delegate: SessionPolicy(), delegateQueue: nil)
    }()

    func send(_ request: URLRequest) async throws -> (Data, URLResponse) {
        try await Self.session.data(for: request)
    }
}

struct API {
    let server: Server
    let transport: any Transport

    private struct Code: Encodable { let code: String }
    private struct Receipt: Decodable { let ok: Bool }
    private struct Problem: Decodable { let error: String }

    func pair(code: String) async throws -> Pairing {
        let result: Pairing = try await request("pair", body: JSONEncoder().encode(Code(code: code)))
        guard !result.username.isEmpty, !result.token.isEmpty,
              result.token.utf8.allSatisfy({ (33...126).contains($0) }) else { throw WalletError.response }
        return result
    }

    func profile(token: String) async throws -> Profile {
        try await request("me", token: token)
    }

    func report(token: String, space: String, date: String?) async throws -> Report {
        var query = [URLQueryItem(name: "space", value: space)]
        if let date { query.append(URLQueryItem(name: "date", value: date)) }
        return try await request("report", token: token, query: query)
    }

    func history(token: String, space: String, offset: Int) async throws -> History {
        try await request("transactions", token: token, query: [
            URLQueryItem(name: "space", value: space),
            URLQueryItem(name: "offset", value: String(offset))
        ])
    }

    func submit(token: String, space: String, entry: Entry) async throws {
        let receipt: Receipt = try await request(
            "transactions", token: token, query: [URLQueryItem(name: "space", value: space)],
            body: JSONEncoder().encode(entry)
        )
        guard receipt.ok else { throw WalletError.response }
    }

    private func request<T: Decodable>(_ endpoint: String, token: String? = nil,
                                       query: [URLQueryItem] = [], body: Data? = nil) async throws -> T {
        var url = server.origin.appending(path: "api/v1/\(endpoint)")
        if !query.isEmpty { url.append(queryItems: query) }
        var request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData)
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let token { request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization") }
        if let body {
            request.httpMethod = "POST"
            request.httpBody = body
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request)
        } catch {
            throw WalletError.unavailable
        }
        guard let http = response as? HTTPURLResponse, http.url == url else { throw WalletError.response }
        // Never display a proxy's HTML or arbitrary server error text that may echo a credential.
        switch http.statusCode {
        case 200..<300:
            guard let result = try? JSONDecoder().decode(T.self, from: data) else { throw WalletError.response }
            return result
        case 300..<400: throw WalletError.redirect
        case 401: throw token == nil ? WalletError.invalidCode : WalletError.revoked
        case 403: throw token == nil ? WalletError.invalidCode : WalletError.forbidden
        case 400, 404, 409, 422:
            guard let problem = try? JSONDecoder().decode(Problem.self, from: data) else { throw WalletError.response }
            if problem.error == "Transaction ID already used" { throw WalletError.conflict }
            throw token == nil ? WalletError.invalidCode : WalletError.rejected
        case 429: throw WalletError.throttled
        default: throw WalletError.unavailable
        }
    }
}
