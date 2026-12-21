// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Settings",
    platforms: [.macOS(.v14)],
    products: [.library(name: "Settings", type: .dynamic, targets: ["Settings"])],
    dependencies: [
        .package(url: "https://github.com/Aeastr/SettingsKit.git", from: "4.0.0"),
    ],
    targets: [
        .target(name: "Settings", dependencies: [
            .product(name: "SettingsKit", package: "SettingsKit"),
        ]),
    ],
    swiftLanguageModes: [.v5]
)
