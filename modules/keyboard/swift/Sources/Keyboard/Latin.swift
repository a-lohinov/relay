import AppKit
import Carbon.HIToolbox

/// Returns event with the character its key types in the user's Latin layout
/// (QWERTY, Dvorak…), when it is a shortcut typed in a layout of another
/// script; else event itself.
func latinShortcut(_ event: NSEvent, optionAsAlt: Bool) -> NSEvent {
    let mods = event.modifierFlags
    let shortcut = !mods.isDisjoint(with: [.command, .control])
    guard shortcut || (optionAsAlt && mods.contains(.option)),
          let typed = event.charactersIgnoringModifiers?.unicodeScalars.first,
          // ASCII is Latin already; keys of no character, as the arrows,
          // are in AppKit's private range.
          !typed.isASCII, !(0xF700...0xF8FF).contains(typed.value),
          let latin = latinCharacter(keyCode: event.keyCode, shift: mods.contains(.shift))
    else { return event }

    var characters = latin
    if mods.contains(.control), let scalar = latin.unicodeScalars.first, (0x40...0x7F).contains(scalar.value) {
        characters = String(UnicodeScalar(UInt8(scalar.value & 0x1F))) // as Control types it
    } else if !shortcut {
        characters = event.characters ?? latin // Option still types its symbol in text fields
    }
    return NSEvent.keyEvent(
        with: event.type, location: event.locationInWindow, modifierFlags: mods, timestamp: event.timestamp,
        windowNumber: event.windowNumber, context: nil, characters: characters, charactersIgnoringModifiers: latin,
        isARepeat: event.isARepeat, keyCode: event.keyCode) ?? event
}

/// The character a key types in the Latin layout the user used last.
func latinCharacter(keyCode: UInt16, shift: Bool) -> String? {
    guard let source = TISCopyCurrentASCIICapableKeyboardLayoutInputSource()?.takeRetainedValue(),
          let property = TISGetInputSourceProperty(source, kTISPropertyUnicodeKeyLayoutData)
    else { return nil }
    let data = Unmanaged<CFData>.fromOpaque(property).takeUnretainedValue() as Data
    var dead: UInt32 = 0
    var length = 0
    var units = [UniChar](repeating: 0, count: 4)
    let status = data.withUnsafeBytes { bytes in
        UCKeyTranslate(bytes.bindMemory(to: UCKeyboardLayout.self).baseAddress, keyCode, UInt16(kUCKeyActionDown),
                       shift ? UInt32(shiftKey >> 8) : 0, UInt32(LMGetKbdType()),
                       OptionBits(kUCKeyTranslateNoDeadKeysMask), &dead, units.count, &length, &units)
    }
    guard status == noErr, length > 0 else { return nil }
    let text = String(utf16CodeUnits: units, count: length)
    guard let scalar = text.unicodeScalars.first, scalar.isASCII, scalar.value >= 0x20 else { return nil }
    return text
}
