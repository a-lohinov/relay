// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Display",
    platforms: [.macOS(.v14)],
    products: [.library(name: "Display", type: .dynamic, targets: ["Display"])],
    dependencies: [],
    targets: [
        .target(name: "Display"),
    ],
    swiftLanguageModes: [.v5]
)
