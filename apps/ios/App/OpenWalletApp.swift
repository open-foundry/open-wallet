import Network
import SwiftUI
import UIKit

@main @MainActor
struct OpenWalletApp: App {
    @Environment(\.scenePhase) private var scene
    @State private var wallet: Wallet
    @State private var wasBackgrounded = false
    private let monitor = NWPathMonitor()

    init() {
        Theme.applyAppearance()
        let keychain = Keychain()
        let model = Wallet(store: keychain, biometrics: keychain)
        _wallet = State(initialValue: model)
        monitor.pathUpdateHandler = { path in
            let available = path.status != .unsatisfied
            Task { @MainActor in model.setConnected(available) }
        }
        monitor.start(queue: DispatchQueue(label: "OpenWallet.connectivity"))
    }

    var body: some Scene {
        WindowGroup {
            ZStack {
                switch wallet.phase {
                case .starting, .busy:
                    ProgressView("Connecting to Open Wallet…")
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .background(Backdrop())
                case .unpaired:
                    PairView(wallet: wallet)
                case .confirming:
                    NavigationStack {
                        Form {
                            Section("Check these details before pairing") {
                                Identity(wallet: wallet)
                                if let notice = wallet.notice { Text(notice).foregroundStyle(Theme.down) }
                            }
                            Section {
                                Button("Confirm and save to Keychain") { Task { await wallet.confirm() } }
                                    .buttonStyle(.glassProminent)
                                    .frame(maxWidth: .infinity)
                                Button("Cancel pairing", role: .cancel) { wallet.forget() }
                                    .buttonStyle(.glass)
                                    .frame(maxWidth: .infinity)
                            } footer: {
                                Text("If the details are wrong, cancel and revoke this device in the web app.")
                            }
                            .listRowBackground(Color.clear)
                        }
                        .scrollContentBackground(.hidden)
                        .background(Backdrop())
                        .navigationTitle("Confirm pairing")
                    }
                case .ready(let dashboard):
                    DashboardView(wallet: wallet, dashboard: dashboard)
                case .disconnected:
                    ContentUnavailableView {
                        Label("Disconnected", systemImage: "wifi.slash")
                    } description: {
                        Text(wallet.notice ?? "Check your connection.")
                        if wallet.pending != nil {
                            Text("Save not confirmed. Reconnect and check history before retrying. Nothing will be sent automatically.")
                        }
                    } actions: {
                        Button("Reconnect") { Task { await wallet.reconnect() } }
                            .buttonStyle(.glassProminent)
                        ForgetButton(wallet: wallet)
                    }
                    .background(Backdrop(sign: .down))
                case .locked:
                    ContentUnavailableView {
                        Label("Keychain unavailable", systemImage: "lock")
                    } description: {
                        Text("Unlock this iPhone and restart the app, or forget the local pairing.")
                    } actions: {
                        ForgetButton(wallet: wallet)
                    }
                    .background(Backdrop())
                }
            }
            .tint(Theme.up)
            .privacySensitive()
            .overlay {
                if wallet.sealed { LockView(wallet: wallet) }
            }
            .overlay {
                if scene != .active { Theme.canvas.ignoresSafeArea() }
            }
            .task { await wallet.start() }
            .onChange(of: scene) { _, phase in
                if phase == .background {
                    wasBackgrounded = true
                    wallet.background()
                }
                if phase == .active && wasBackgrounded {
                    wasBackgrounded = false
                    Task {
                        if wallet.sealed { await wallet.unlock() } else { await wallet.resume() }
                    }
                }
            }
        }
    }
}

struct Identity: View {
    let wallet: Wallet
    var body: some View {
        LabeledContent("User", value: wallet.username)
        LabeledContent("Server", value: wallet.server)
    }
}

struct ForgetButton: View {
    let wallet: Wallet
    @State private var confirming = false

    var body: some View {
        Button("Forget this device", role: .destructive) { confirming = true }
            .confirmationDialog("Forget this device?", isPresented: $confirming) {
                Button("Remove local pairing", role: .destructive) { wallet.forget() }
            } message: {
                Text("This removes the Keychain entry and any retry details. Revoke the device separately in the web app.")
            }
    }
}

private struct PairView: View {
    let wallet: Wallet
    @State private var address = ""
    @State private var code = ""
    @State private var confirming = false
    private var server: Server? { try? Server(address) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("https://wallet.home.arpa", text: $address)
                        .keyboardType(.URL)
                        .textContentType(.URL)
                    SecureField("Single-use pairing code", text: $code)
                        .textContentType(.oneTimeCode)
                } header: {
                    Text("Connect your iPhone")
                } footer: {
                    Text("Connect to your home network or VPN. Enter your trusted HTTPS server address without a path, then generate a short-lived code in the web app. Allow local network access if prompted.")
                }
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                if let notice = wallet.notice { Text(notice).foregroundStyle(Theme.down) }
                if !address.isEmpty && server == nil {
                    Text(WalletError.invalidServer.localizedDescription).foregroundStyle(Theme.down)
                }
                Section {
                    Button("Pair with server") { confirming = true }
                        .buttonStyle(.glassProminent)
                        .frame(maxWidth: .infinity)
                        .disabled(server == nil || code.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                        .confirmationDialog("Send pairing code?", isPresented: $confirming) {
                            Button("Send code") {
                                guard let server else { return }
                                let value = code
                                code = ""
                                Task { await wallet.pair(server: server, code: value) }
                            }
                        } message: {
                            Text("Only continue if you trust \(server?.origin.absoluteString ?? "").")
                        }
                }
                .listRowBackground(Color.clear)
            }
            .scrollContentBackground(.hidden)
            .background(Backdrop())
            .navigationTitle("Open Wallet")
        }
    }
}

/// Covers everything, including an open entry form, until the owner authenticates.
private struct LockView: View {
    let wallet: Wallet

    private var symbol: String {
        switch wallet.biometry {
        case .faceID: return "faceid"
        case .touchID: return "touchid"
        case .opticID: return "opticid"
        default: return "lock"
        }
    }

    var body: some View {
        VStack(spacing: 18) {
            Image(systemName: symbol)
                .font(.system(size: 44, weight: .semibold))
                .foregroundStyle(Theme.up)
                .frame(width: 96, height: 96)
                .glassEffect(.regular.tint(Theme.up.opacity(0.2)), in: .circle)
                .accessibilityHidden(true)
            Text("Open Wallet is locked").display(30, weight: 800, style: .title1)
            Text("Your balances stay hidden until you unlock.")
                .font(.subheadline).foregroundStyle(.secondary)
            Button("Unlock with \(wallet.biometry.name)", systemImage: symbol) {
                Task { await wallet.unlock() }
            }
            .buttonStyle(.glassProminent)
            .controlSize(.large)
        }
        .padding(32)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Backdrop())
    }
}
