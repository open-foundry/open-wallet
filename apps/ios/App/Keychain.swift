import Foundation
import LocalAuthentication
import Security

final class Keychain: DeviceStore, Biometrics {
    private enum Failure: Error { case unavailable }

    /// Reused after a successful prompt so reading a protected item doesn't ask twice.
    private var context = LAContext()

    private var key: [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "OpenWallet.device",
            kSecAttrAccount as String: "pairing",
            kSecAttrSynchronizable as String: false
        ]
    }

    var kind: Biometry {
        let probe = LAContext()
        guard probe.canEvaluatePolicy(.deviceOwnerAuthentication, error: nil) else { return .none }
        _ = probe.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
        switch probe.biometryType {
        case .faceID: return .faceID
        case .touchID: return .touchID
        case .opticID: return .opticID
        default: return .passcode
        }
    }

    // Biometrics with the device passcode as fallback, matching `.userPresence` on the item.
    func authenticate(reason: String) async -> Bool {
        let attempt = LAContext()
        do {
            guard try await attempt.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: reason) else { return false }
            context = attempt
            return true
        } catch {
            return false
        }
    }

    func exists() throws -> Bool {
        let probe = LAContext()
        probe.interactionNotAllowed = true
        var query = key
        query[kSecUseAuthenticationContext as String] = probe
        switch SecItemCopyMatching(query as CFDictionary, nil) {
        case errSecSuccess, errSecInteractionNotAllowed: return true
        case errSecItemNotFound: return false
        default: throw Failure.unavailable
        }
    }

    func read() throws -> Device? {
        var query = key
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        query[kSecUseAuthenticationContext as String] = context
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound { return nil }
        guard status == errSecSuccess, let data = result as? Data else { throw Failure.unavailable }
        return try JSONDecoder().decode(Device.self, from: data)
    }

    func save(_ device: Device, protected: Bool) throws {
        var query = key
        if protected {
            guard let access = SecAccessControlCreateWithFlags(
                nil, kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, .userPresence, nil
            ) else { throw Failure.unavailable }
            query[kSecAttrAccessControl as String] = access
            query[kSecUseAuthenticationContext as String] = context
        } else {
            query[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        }
        query[kSecValueData as String] = try JSONEncoder().encode(device)
        guard SecItemAdd(query as CFDictionary, nil) == errSecSuccess else { throw Failure.unavailable }
    }

    func remove() throws {
        let status = SecItemDelete(key as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else { throw Failure.unavailable }
    }
}
