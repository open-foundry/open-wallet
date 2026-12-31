import Foundation
import Observation

struct Dashboard {
    let spaces: [Space]
    let space: Space?
    let report: Report
    let date: Date?
    let history: [Transaction]
    let offset: Int

    func account(_ id: String) -> Account? {
        report.accounts?.first { $0.id == id }
    }
}

struct Attempt {
    let space: Space
    let entry: Entry
}

@MainActor @Observable
final class Wallet {
    enum Phase {
        case starting, unpaired, confirming, busy, ready(Dashboard), disconnected, locked
    }

    static let lockKey = "OpenWallet.biometricLock"
    static let protectedKey = "OpenWallet.protectedPairing"

    private let store: any DeviceStore
    private let transport: any Transport
    private let biometrics: any Biometrics
    private let defaults: UserDefaults
    private var unlocking = false
    /// Content stays hidden until the owner authenticates again.
    private(set) var sealed = false
    private(set) var lockPreference: Bool
    private var device: Device?
    private var networkAvailable = true
    private(set) var phase = Phase.starting
    private(set) var notice: String?
    private(set) var pending: Attempt?
    private var editing = false
    private var staleWhileEditing = false
    var server: String { device?.server ?? "" }
    var username: String { device?.pairing.username ?? "" }
    var biometry: Biometry { biometrics.kind }
    var lockAvailable: Bool { biometrics.kind != .none }
    /// On by default wherever the device has a passcode or biometrics.
    var lockEnabled: Bool { lockAvailable && lockPreference }

    init(store: any DeviceStore, transport: any Transport = HTTPS(),
         biometrics: any Biometrics = NoBiometrics(), defaults: UserDefaults = .standard) {
        self.store = store
        self.transport = transport
        self.biometrics = biometrics
        self.defaults = defaults
        lockPreference = defaults.object(forKey: Self.lockKey) as? Bool ?? true
    }

    func start() async {
        guard case .starting = phase else { return }
        do {
            if lockEnabled, try store.exists() {
                sealed = true
                await unlock()
                return
            }
        } catch {
            phase = .locked
            return
        }
        await open()
    }

    private func open() async {
        do {
            device = try store.read()
            guard let device else {
                // iOS deletes passcode-protected items when the passcode is turned off;
                // the server grant is still valid and must be revoked from the web app.
                if defaults.bool(forKey: Self.protectedKey) {
                    defaults.removeObject(forKey: Self.protectedKey)
                    notice = "This iPhone’s pairing was removed because its passcode was turned off. Revoke this device in the web app, then pair again."
                }
                phase = .unpaired
                return
            }
            // Pairings saved before the lock existed, or after it was toggled elsewhere.
            if lockEnabled != defaults.bool(forKey: Self.protectedKey) {
                _ = try? persist(device, protected: lockEnabled)
            }
            await load(device)
        } catch {
            phase = .locked
        }
    }

    func unlock() async {
        guard sealed, !unlocking else { return }
        unlocking = true
        defer { unlocking = false }
        guard await biometrics.authenticate(reason: "Unlock Open Wallet") else { return }
        sealed = false
        if case .starting = phase {
            await open()
        } else {
            await resume()
        }
    }

    /// Called when the app moves to the background.
    func background() {
        if lockEnabled && device != nil { sealed = true }
    }

    func setLock(_ on: Bool) async {
        guard lockAvailable, on != lockEnabled, let device else { return }
        let reason = on ? "Require \(biometry.name) for Open Wallet" : "Stop requiring \(biometry.name)"
        guard await biometrics.authenticate(reason: reason) else { return }
        do {
            guard try persist(device, protected: on) else {
                notice = "Could not protect the pairing. Check that a passcode is set."
                return
            }
            lockPreference = on
            defaults.set(on, forKey: Self.lockKey)
        } catch {
            phase = .locked
        }
    }

    /// Replaces the stored pairing. Falls back to unprotected storage rather than losing it;
    /// returns whether the requested protection is in place.
    @discardableResult
    private func persist(_ device: Device, protected: Bool) throws -> Bool {
        try store.remove()
        if protected, (try? store.save(device, protected: true)) != nil {
            defaults.set(true, forKey: Self.protectedKey)
            return true
        }
        try store.save(device, protected: false)
        defaults.set(false, forKey: Self.protectedKey)
        return !protected
    }

    func pair(server: Server, code: String) async {
        guard case .unpaired = phase else { return }
        phase = .busy
        notice = nil
        do {
            let api = API(server: server, transport: transport)
            let result = try await api.pair(code: code.trimmingCharacters(in: .whitespacesAndNewlines))
            device = Device(server: server.origin.absoluteString, pairing: result)
            phase = .confirming
        } catch {
            notice = error.localizedDescription
            phase = .unpaired
        }
    }

    func confirm() async {
        guard case .confirming = phase, let device else { return }
        do {
            try persist(device, protected: lockEnabled)
            await load(device)
        } catch {
            notice = "Could not save the pairing to Keychain. Unlock the phone and try again."
        }
    }

    func forget() {
        if case .busy = phase { return }
        sealed = false
        defaults.removeObject(forKey: Self.protectedKey)
        device = nil
        pending = nil
        notice = nil
        do {
            try store.remove()
            phase = .unpaired
        } catch {
            phase = .locked
        }
    }

    func setConnected(_ available: Bool) {
        networkAvailable = available
        if !available, case .ready = phase {
            disconnect(WalletError.unavailable)
        }
    }

    func reconnect() async {
        guard case .disconnected = phase, let device else { return }
        await load(device, spaceID: pending?.space.id)
    }

    func refresh() async {
        guard case .ready(let dashboard) = phase else { return }
        await select(spaceID: dashboard.space?.id, date: dashboard.date, offset: dashboard.offset)
    }

    /// Returning to the foreground reloads, except while an entry form is open:
    /// reloading replaces the dashboard and would discard the unsaved input.
    func resume() async {
        if editing {
            staleWhileEditing = true
            return
        }
        await refresh()
    }

    func beginEditing() {
        editing = true
    }

    func endEditing() async {
        editing = false
        guard staleWhileEditing else { return }
        staleWhileEditing = false
        await refresh()
    }

    func select(spaceID: String?, date: Date? = nil, offset: Int = 0) async {
        guard case .ready = phase, let device else { return }
        await load(device, spaceID: spaceID, date: date, offset: offset)
    }

    private func load(_ device: Device, spaceID: String? = nil, date: Date? = nil, offset: Int = 0) async {
        phase = .busy
        notice = nil
        do {
            guard networkAvailable else { throw WalletError.unavailable }
            let api = API(server: try Server(device.server), transport: transport)
            let token = device.pairing.token
            let profile = try await api.profile(token: token)
            guard profile.username == device.pairing.username else { throw WalletError.revoked }
            let spaces = profile.spaces ?? []
            let space = spaces.first { $0.id == spaceID }
            if spaceID != nil && space == nil {
                notice = "This space is no longer available. Showing personal totals."
            }
            let report = try await api.report(token: token, space: space?.id ?? "personal", date: date.map(bookingDate))
            var history: [Transaction] = []
            if let space {
                let page = try await api.history(token: token, space: space.id, offset: offset)
                history = page.transactions ?? []
            }
            guard networkAvailable else { throw WalletError.unavailable }
            phase = .ready(Dashboard(spaces: spaces, space: space, report: report,
                                     date: date, history: history, offset: offset))
        } catch {
            disconnect(error)
        }
    }

    func submit(_ entry: Entry, in spaceID: String) async {
        guard pending == nil, case .ready(let dashboard) = phase,
              let space = dashboard.space, space.id == spaceID, space.canWrite,
              dashboard.account(entry.account) != nil else { return }
        pending = Attempt(space: space, entry: entry)
        await retry()
    }

    // Only an explicit tap can resend a write. Never reconstruct its UUID or change its destination.
    func retry() async {
        guard let device, let pending, case .ready(let dashboard) = phase,
              let space = dashboard.space, space.id == pending.space.id, space.canWrite,
              dashboard.account(pending.entry.account) != nil else { return }
        phase = .busy
        do {
            let api = API(server: try Server(device.server), transport: transport)
            try await api.submit(token: device.pairing.token, space: space.id, entry: pending.entry)
            self.pending = nil
            await load(device, spaceID: space.id)
            notice = ["Transaction saved.", notice].compactMap { $0 }.joined(separator: " ")
        } catch {
            disconnect(error)
        }
    }

    func discardAttempt() {
        guard case .ready = phase else { return }
        pending = nil
    }

    private func disconnect(_ error: Error) {
        phase = .disconnected
        if case WalletError.revoked = error { forget() }
        notice = error.localizedDescription
    }
}
