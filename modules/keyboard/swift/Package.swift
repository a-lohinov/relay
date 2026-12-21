// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Keyboard",
    platforms: [.macOS(.v14)],
    products: [.library(name: "Keyboard", type: .dynamic, targets: ["Keyboard"])],
    dependencies: [],
    targets: [
        .target(name: "Keyboard"),
    ],
    swiftLanguageModes: [.v5]
)
