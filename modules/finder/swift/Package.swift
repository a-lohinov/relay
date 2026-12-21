// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Finder",
    platforms: [.macOS(.v14)],
    products: [.library(name: "Finder", type: .dynamic, targets: ["Finder"])],
    dependencies: [],
    targets: [
        .target(name: "Finder"),
    ],
    swiftLanguageModes: [.v5]
)
