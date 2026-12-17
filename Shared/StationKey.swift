import SwiftUI

enum Station {
    static let paper = Color(red: 0.973, green: 0.969, blue: 0.953)
    static let ink = Color(white: 0.105)
}

struct StationWordmark: View {
    var body: some View {
        HStack(alignment: .center, spacing: 6) {
            Image("PulseMark").resizable().scaledToFit().frame(width: 29, height: 29).accessibilityHidden(true)
            Image("SharkodeWordmark").resizable().scaledToFit().frame(width: 106, height: 25)
                .accessibilityLabel("Sharkode")
        }.foregroundStyle(Station.ink)
    }
}

struct StationKey: ButtonStyle {
    var primary = false
    var compact = false
    @Environment(\.isEnabled) private var enabled
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(compact ? .subheadline : .headline, weight: .medium))
            .foregroundStyle(primary ? .white : Station.ink)
            .padding(.horizontal, compact ? 12 : 21)
            .frame(minHeight: compact ? 40 : 50)
            .background(primary ? Station.ink : Color.black.opacity(0.055), in: Capsule())
            .opacity(enabled ? (configuration.isPressed ? 0.74 : 1) : 0.4)
    }
}
