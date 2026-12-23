// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Tips",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Tips", type: .dynamic, targets: ["Tips"])],
    dependencies: [],
    targets: [
        .target(name: "Tips"),
    ],
    swiftLanguageModes: [.v5]
)
