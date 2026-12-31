// swift-tools-version: 5.10
import PackageDescription

// Exercise the same client and state machine outside the iOS app host.
let package = Package(
    name: "OpenWallet",
    platforms: [.iOS("26.0"), .macOS(.v14)],
    targets: [
        .target(name: "OpenWallet", path: "Core"),
        .testTarget(name: "OpenWalletTests", dependencies: ["OpenWallet"], path: "Tests")
    ]
)
