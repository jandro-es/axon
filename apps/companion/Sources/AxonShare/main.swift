import Foundation

// This file never runs. An app extension's entry point is NSExtensionMain,
// which Package.swift selects with `-Xlinker -e -Xlinker _NSExtensionMain`.
//
// It exists to define a symbol. SwiftPM's classic build system (the default
// through Xcode 26) links every executable target with
// `-alias _AxonShare_main _main`, pointing the C entry point at the module's
// Swift entry point — a symbol the compiler emits only for a target that has
// top-level code or an @main type. With neither, that alias dangles and the
// link fails: "Undefined symbols: _AxonShare_main, referenced from _main in
// command-line-aliases-file". Xcode 27's SwiftPM builds through swift-build,
// which emits no alias, which is why the break looked toolchain-specific and
// only ever surfaced in CI.
//
// Defining the symbol costs one dead instruction and keeps both build systems
// linking. If the -e flag is ever dropped the appex would start HERE instead
// of in NSExtensionMain, so exit loudly rather than present a share sheet that
// silently does nothing.
exit(EXIT_FAILURE)
