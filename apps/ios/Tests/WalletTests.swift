import XCTest
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import OpenWallet

private final class MemoryStore: DeviceStore {
    var saved: Device?
    var protected: Bool?
    var reads = 0
    var refuseProtection = false

    func read() throws -> Device? {
        reads += 1
        return saved
    }
    func save(_ device: Device, protected: Bool) throws {
        if protected && refuseProtection { throw URLError(.unknown) }
        saved = device
        self.protected = protected
    }
    func remove() throws {
        saved = nil
        protected = nil
    }
    func exists() throws -> Bool { saved != nil }
}

private final class FakeBiometrics: Biometrics {
    var kind = Biometry.faceID
    var allow = true
    var prompts = 0

    func authenticate(reason: String) async -> Bool {
        prompts += 1
        return allow
    }
}

private final class Stub: Transport {
    let origin = "https://wallet.home.arpa:8443"
    let token = UUID().uuidString
    var requests: [URLRequest] = []
    var role = "editor"
    var postStatus = 200
    var reportStatus = 200

    var device: Device { Device(server: origin, pairing: Pairing(token: token, username: "alice")) }
    var writes: [URLRequest] {
        requests.filter { $0.httpMethod == "POST" && $0.url?.path == "/api/v1/transactions" }
    }

    func send(_ request: URLRequest) async throws -> (Data, URLResponse) {
        requests.append(request)
        let url = try XCTUnwrap(request.url)
        XCTAssertEqual(url.scheme, "https")
        XCTAssertEqual(url.host, "wallet.home.arpa")
        XCTAssertEqual(url.port, 8443)
        XCTAssertFalse(url.absoluteString.contains(token))
        XCTAssertNil(request.value(forHTTPHeaderField: "Cookie"))
        let auth = request.value(forHTTPHeaderField: "Authorization")
        if url.path == "/api/v1/pair" {
            XCTAssertNil(auth)
        } else {
            XCTAssertEqual(auth, "Bearer \(token)")
        }
        func response(_ status: Int, _ body: String) -> (Data, URLResponse) {
            let http = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: nil)!
            return (Data(body.utf8), http)
        }
        switch (request.httpMethod, url.path) {
        case ("POST", "/api/v1/pair"):
            return response(200, #"{"username":"alice","token":"\#(token)"}"#)
        case ("GET", "/api/v1/me"):
            return response(200, #"{"username":"alice","spaces":[{"id":"s","name":"Home","role":"\#(role)"}]}"#)
        case ("GET", "/api/v1/report"):
            if reportStatus != 200 { return response(reportStatus, #"{"error":"\#(token)"}"#) }
            return response(200, """
            {"date":"2026-12-30","worth":"11000.00","savings":"1100.00","warnings":["Stale quote"],
             "accounts":[{"id":"a","name":"Cash","currency":"GBP","balance":"87.125"}],
             "budgets":[{"category":"Food","limit":"90","spent":"41.75"}],
             "goals":[{"name":"Holiday","target":"500","saved":"25"}]}
            """)
        case ("GET", "/api/v1/transactions"):
            return response(200, """
            {"transactions":[{"id":"t","date":"2026-12-25","account":"a","kind":"expense",
            "amount":"1.50","category":"Food","note":"Bread"}]}
            """)
        case ("POST", "/api/v1/transactions"):
            if postStatus == 0 { throw URLError(.timedOut) }
            return response(postStatus, postStatus == 200 ? #"{"ok":true}"# : #"{"error":"denied"}"#)
        default:
            XCTFail("Unexpected endpoint")
            throw URLError(.badURL)
        }
    }
}

final class WalletTests: XCTestCase {
    func testPortfolioNewsLinks() throws {
        let json = """
        {"date":"2026-12-30","worth":"100","savings":"25","news":{"status":"","items":[
         {"title":"Example","source":"Markets","symbols":["ABC"],"published":"2026-12-30T08:00:00Z","link":"https://example.org/news"},
         {"title":"Untrusted","source":"Markets","symbols":["ABC"],"published":"2026-12-30T07:00:00Z","link":"file:///private"}
        ]}}
        """
        let report = try JSONDecoder().decode(Report.self, from: Data(json.utf8))
        let items = try XCTUnwrap(report.news?.items)
        XCTAssertEqual(items.compactMap { $0.destination?.host }, ["example.org"])
        XCTAssertEqual(items.first?.symbols, ["ABC"])
    }

    func testAccountValueGainAndSigns() throws {
        let json = """
        {"date":"2026-12-30","worth":"-50.00","savings":"25","income":"100","expenses":"75",
         "trend":[{"date":"2026-11-30","worth":"10","stale":true},{"date":"2026-12-30","worth":"-50.00"}],
         "accounts":[
          {"id":"e","name":"ETF","currency":"EUR","balance":"120","kind":"brokerage","value":"5592.00","gain":"-214.00","share":"100"},
          {"id":"c","name":"Cash","currency":"GBP","balance":"87.125"}],
         "budgets":[{"category":"Food","limit":"90","spent":"91.5"}]}
        """
        let report = try JSONDecoder().decode(Report.self, from: Data(json.utf8))
        let ireland = Locale(identifier: "en_IE")
        let etf = try XCTUnwrap(report.accounts?.first)
        XCTAssertEqual(etf.sign, .down, "a positive value that lost money must read as losing")
        XCTAssertEqual(report.accounts?.last?.sign, .up)
        XCTAssertEqual(Sign(report.worth), .down)
        XCTAssertEqual(report.trend?.first?.stale, true)
        XCTAssertEqual(Sign(try XCTUnwrap(report.budgets?.first).left), .down)
        XCTAssertEqual(money("5592.00", locale: ireland), "€5,592.00")
        XCTAssertEqual(signedMoney("-214.00", locale: ireland), "−€214.00")
        XCTAssertEqual(signedMoney("0", locale: ireland), "+€0.00")
        XCTAssertEqual(money("n/a"), "n/a EUR")
    }

    private func entry(_ amount: String = "0012,30") -> Entry? {
        Entry(date: Date(), account: "a", kind: .expense, amount: amount, category: "Food", note: "Lunch")
    }

    func testOnlyHTTPSOrigins() throws {
        for invalid in ["http://wallet", "https:///wallet", "https://user:password@wallet",
                        "https://wallet/api/v1", "https://wallet?token", "https://wallet#anchor",
                        "https://wallet:0", "https://wallet:65536", "https://wallet:",
                        "https://wallet%40name", "https://wallet\\path", "https://bad host"] {
            XCTAssertThrowsError(try Server(invalid), invalid)
        }
        for valid in ["https://192.168.1.10:8443", "https://[fd00::1]/", "https://wallet.home.arpa"] {
            XCTAssertNoThrow(try Server(valid))
        }
    }

    func testSessionDeclinesRedirects() throws {
        let url = try XCTUnwrap(URL(string: "https://wallet.home.arpa/api/v1/pair"))
        let session = URLSession(configuration: .ephemeral)
        defer { session.invalidateAndCancel() }
        let task = session.dataTask(with: url)
        let response = try XCTUnwrap(HTTPURLResponse(url: url, statusCode: 307, httpVersion: nil, headerFields: nil))
        let other = try XCTUnwrap(URL(string: "https://another.home.arpa/"))
        var declined = false
        SessionPolicy().urlSession(session, task: task, willPerformHTTPRedirection: response,
                                   newRequest: URLRequest(url: other)) { declined = $0 == nil }
        XCTAssertTrue(declined)
    }

    func testExactPositiveAmounts() {
        for invalid in ["", "-1", "0", "0.00", "0e9", "1.2.3", "1,234.56", ".5", "1.1234567890123"] {
            XCTAssertNil(entry(invalid), invalid)
        }
        XCTAssertEqual(entry()?.amount, "12.30")
        XCTAssertEqual(entry("0,000000000001")?.amount, "0.000000000001")
        XCTAssertEqual(entry("999999999999999999.99")?.amount, "999999999999999999.99")
    }

    @MainActor
    func testPairingRequiresConfirmationAndRevocationForgetsDevice() async throws {
        let store = MemoryStore(), api = Stub()
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        let code = UUID().uuidString
        try await wallet.pair(server: Server(api.origin), code: code)
        guard case .confirming = wallet.phase else { return XCTFail("Missing confirmation") }
        XCTAssertEqual(wallet.server, api.origin)
        XCTAssertEqual(wallet.username, "alice")
        XCTAssertNil(store.saved)
        XCTAssertEqual(api.requests.count, 1)
        let body = try XCTUnwrap(api.requests.first?.httpBody)
        XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: body), ["code": code])
        await wallet.confirm()
        XCTAssertEqual(store.saved?.pairing.token, api.token)
        XCTAssertEqual(api.requests.last?.url?.query, "space=personal")
        api.reportStatus = 401
        await wallet.refresh()
        guard case .unpaired = wallet.phase else { return XCTFail("Expected pairing prompt") }
        XCTAssertNil(store.saved)
        XCTAssertEqual(wallet.username, "")
        XCTAssertFalse(wallet.notice?.contains(api.token) ?? false)
    }

    @MainActor
    func testSpaceHistoryAndViewerReadOnly() async throws {
        let store = MemoryStore(), api = Stub()
        store.saved = api.device
        api.role = "viewer"
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        let item = try XCTUnwrap(entry())
        await wallet.submit(item, in: "s")
        let date = Date()
        await wallet.select(spaceID: "s", date: date, offset: 50)
        guard case .ready(let dashboard) = wallet.phase else { return XCTFail("Missing data") }
        XCTAssertEqual(dashboard.report.worth, "11000.00")
        XCTAssertEqual(dashboard.report.budgets?.first?.spent, "41.75")
        XCTAssertEqual(dashboard.report.goals?.first?.target, "500")
        XCTAssertEqual(dashboard.account(try XCTUnwrap(dashboard.history.first?.account))?.currency, "GBP")
        XCTAssertEqual(api.requests.dropLast().last?.url?.query, "space=s&date=\(bookingDate(date))")
        XCTAssertEqual(api.requests.last?.url?.query, "space=s&offset=50")
        await wallet.submit(item, in: "s")
        XCTAssertTrue(api.writes.isEmpty)
        XCTAssertNil(wallet.pending)
    }

    @MainActor
    func testBiometricLockGuardsPairingAndResume() async throws {
        let store = MemoryStore(), api = Stub(), face = FakeBiometrics()
        let defaults = try XCTUnwrap(UserDefaults(suiteName: UUID().uuidString))
        store.saved = api.device
        face.allow = false
        let wallet = Wallet(store: store, transport: api, biometrics: face, defaults: defaults)
        await wallet.start()
        XCTAssertTrue(wallet.sealed)
        XCTAssertEqual(store.reads, 0, "the token must not be read before authentication")
        XCTAssertTrue(api.requests.isEmpty)
        face.allow = true
        await wallet.unlock()
        guard case .ready = wallet.phase else { return XCTFail("Unlock must load the dashboard") }
        XCTAssertFalse(wallet.sealed)
        XCTAssertEqual(store.protected, true, "an existing pairing moves under biometric protection")

        wallet.background()
        XCTAssertTrue(wallet.sealed)
        let loaded = api.requests.count
        await wallet.unlock()
        XCTAssertFalse(wallet.sealed)
        XCTAssertGreaterThan(api.requests.count, loaded, "unlocking after background refreshes")

        face.allow = false
        await wallet.setLock(false)
        XCTAssertTrue(wallet.lockEnabled, "turning the lock off requires authentication")
        XCTAssertEqual(store.protected, true)
        face.allow = true
        await wallet.setLock(false)
        XCTAssertFalse(wallet.lockEnabled)
        XCTAssertEqual(store.protected, false)
        wallet.background()
        XCTAssertFalse(wallet.sealed)

        store.refuseProtection = true
        await wallet.setLock(true)
        XCTAssertFalse(wallet.lockEnabled)
        XCTAssertEqual(store.saved?.pairing.token, api.token, "a failed protection change keeps the pairing")
        XCTAssertNotNil(wallet.notice)

        let plain = Wallet(store: MemoryStore(), transport: Stub())
        XCTAssertFalse(plain.lockAvailable)
    }

    @MainActor
    func testPairingWipedWithPasscodeAsksToRevoke() async throws {
        let defaults = try XCTUnwrap(UserDefaults(suiteName: UUID().uuidString))
        defaults.set(true, forKey: Wallet.protectedKey)
        let wallet = Wallet(store: MemoryStore(), transport: Stub(), defaults: defaults)
        await wallet.start()
        guard case .unpaired = wallet.phase else { return XCTFail("Expected pairing prompt") }
        XCTAssertTrue(wallet.notice?.contains("Revoke this device") ?? false)
        XCTAssertFalse(defaults.bool(forKey: Wallet.protectedKey))
    }

    @MainActor
    func testForegroundRefreshWaitsForOpenEntryForm() async throws {
        let store = MemoryStore(), api = Stub()
        store.saved = api.device
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        let loaded = api.requests.count
        wallet.beginEditing()
        await wallet.resume()
        guard case .ready = wallet.phase else { return XCTFail("Form would be dismissed") }
        XCTAssertEqual(api.requests.count, loaded)
        await wallet.endEditing()
        XCTAssertGreaterThan(api.requests.count, loaded, "deferred refresh must run when the form closes")
        let refreshed = api.requests.count
        wallet.beginEditing()
        await wallet.endEditing()
        XCTAssertEqual(api.requests.count, refreshed, "closing a form without a pending refresh must not reload")
        await wallet.resume()
        XCTAssertGreaterThan(api.requests.count, refreshed)
    }

    @MainActor
    func testCancelPairingAndBlockRedirectWithoutExposingResponse() async throws {
        let store = MemoryStore(), api = Stub()
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        try await wallet.pair(server: Server(api.origin), code: UUID().uuidString)
        wallet.forget()
        await wallet.confirm()
        XCTAssertNil(store.saved)
        XCTAssertEqual(api.requests.count, 1)

        api.reportStatus = 307
        try await wallet.pair(server: Server(api.origin), code: UUID().uuidString)
        await wallet.confirm()
        guard case .disconnected = wallet.phase else { return XCTFail("Unexpected session state") }
        XCTAssertEqual(wallet.notice, WalletError.redirect.errorDescription)
        XCTAssertEqual(api.requests.count, 4)
    }

    @MainActor
    func testTimeoutRetryReusesOriginalPayloadAndChecksCurrentRole() async throws {
        let store = MemoryStore(), api = Stub()
        store.saved = api.device
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        await wallet.select(spaceID: "s")
        api.postStatus = 0
        let item = try XCTUnwrap(entry())
        await wallet.submit(item, in: "s")
        guard case .disconnected = wallet.phase else { return XCTFail("Should disconnect") }
        XCTAssertEqual(wallet.pending?.entry.id, item.id)
        await wallet.retry()
        api.role = "viewer"
        await wallet.reconnect()
        await wallet.retry()
        api.role = "owner"
        await wallet.refresh()
        XCTAssertEqual(api.writes.count, 1)
        api.postStatus = 200
        await wallet.retry()
        XCTAssertNil(wallet.pending)
        XCTAssertEqual(api.writes.count, 2)
        for request in api.writes {
            XCTAssertEqual(request.url?.query, "space=s")
            let payload = try JSONDecoder().decode([String: String].self, from: XCTUnwrap(request.httpBody))
            XCTAssertNotNil(UUID(uuidString: item.id))
            XCTAssertEqual(payload, ["id": item.id, "account": "a", "date": item.date, "kind": "expense",
                                     "amount": "12.30", "category": "Food", "note": "Lunch"])
        }
    }

    @MainActor
    func testNoOfflineQueueAndNoRetryAfterAcknowledgement() async throws {
        let store = MemoryStore(), api = Stub()
        store.saved = api.device
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        await wallet.select(spaceID: "s")
        let item = try XCTUnwrap(entry())
        wallet.setConnected(false)
        await wallet.submit(item, in: "s")
        XCTAssertNil(wallet.pending)
        wallet.setConnected(true)
        await wallet.reconnect()
        await wallet.select(spaceID: "s")
        XCTAssertTrue(api.writes.isEmpty)
        api.reportStatus = 403
        await wallet.submit(item, in: "s")
        guard case .disconnected = wallet.phase else { return XCTFail("Expected denied refresh") }
        XCTAssertNil(wallet.pending)
        XCTAssertNotNil(store.saved)
        XCTAssertEqual(api.writes.count, 1)
    }

    @MainActor
    func testRevocationWhileWritingDropsRetryDetails() async throws {
        let store = MemoryStore(), api = Stub()
        store.saved = api.device
        let wallet = Wallet(store: store, transport: api)
        await wallet.start()
        await wallet.select(spaceID: "s")
        api.postStatus = 401
        let item = try XCTUnwrap(entry())
        await wallet.submit(item, in: "s")
        guard case .unpaired = wallet.phase else { return XCTFail("Device is still paired") }
        XCTAssertNil(store.saved)
        XCTAssertNil(wallet.pending)
        await wallet.retry()
        XCTAssertEqual(api.writes.count, 1)
    }
}
