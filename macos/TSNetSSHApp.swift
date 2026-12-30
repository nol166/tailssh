import SwiftUI
import AppKit
import ServiceManagement

@main
struct TSNetSSHApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate

    var body: some Scene {
        ForwarderMenuBarExtra(controller: appDelegate.controller)
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let controller = ForwarderController()

    func applicationWillTerminate(_ notification: Notification) {
        controller.stop()
    }
}

private struct ForwarderMenuBarExtra: Scene {
    @ObservedObject var controller: ForwarderController

    var body: some Scene {
        MenuBarExtra("TSNetSSH", systemImage: controller.systemImage) {
            ForwarderMenu(controller: controller)
        }
        .menuBarExtraStyle(.menu)
    }
}

private struct ForwarderMenu: View {
    @ObservedObject var controller: ForwarderController

    var body: some View {
        Label(controller.statusText, systemImage: controller.systemImage)
        Divider()

        if case .needsLogin(let url) = controller.state {
            Button("Open Tailscale Login…") {
                NSWorkspace.shared.open(url)
            }
        }

        if case .online(let ip, let dns) = controller.state {
            Button("Copy Tailnet IP") {
                controller.copyToPasteboard(ip)
            }
            Button("Copy MagicDNS") {
                controller.copyToPasteboard(dns)
            }
        }

        if controller.isRunning {
            Button("Stop") {
                controller.stop()
            }
        } else {
            Button("Start") {
                controller.start()
            }
        }

        Toggle("Launch at Login", isOn: Binding(
            get: { controller.launchAtLoginEnabled },
            set: { controller.setLaunchAtLogin($0) }
        ))
        if let errorMessage = controller.launchAtLoginError {
            Text(errorMessage)
                .foregroundStyle(.red)
        }

        Button("Copy Recent Logs") {
            controller.copyRecentLogs()
        }
        Divider()
        Button("Quit") {
            controller.stop()
            NSApp.terminate(nil)
        }
    }
}

enum ForwarderState: Equatable {
    case stopped
    case starting
    case needsLogin(URL)
    case online(ip: String, dns: String)
    case error(String)
}

@MainActor
final class ForwarderController: ObservableObject {
    @Published var state: ForwarderState = .stopped
    @Published private(set) var recentLogs: [String] = []
    @Published private(set) var launchAtLoginEnabled = SMAppService.mainApp.status == .enabled
    @Published var launchAtLoginError: String?

    private var childProcess: Process?
    private var outputPipe: Pipe?
    private var outputBuffer = ""

    private var childBinaryURL: URL? {
        Bundle.main.executableURL?
            .deletingLastPathComponent()
            .appendingPathComponent("tsnet-ssh-forward")
    }

    var isRunning: Bool {
        childProcess != nil
    }

    var statusText: String {
        switch state {
        case .stopped:
            return "Stopped"
        case .starting:
            return "Starting…"
        case .needsLogin:
            return "Tailscale login required"
        case .online(let ip, let dns):
            return "Online · \(ip) · \(dns)"
        case .error(let message):
            return "Error: \(message)"
        }
    }

    var systemImage: String {
        switch state {
        case .stopped:
            return "circle.slash"
        case .starting, .needsLogin:
            return "network"
        case .online:
            return "network.badge.shield.half.filled"
        case .error:
            return "exclamationmark.triangle"
        }
    }

    func start() {
        guard childProcess == nil else { return }
        guard let executableURL = childBinaryURL else {
            state = .error("Bundled child binary not found")
            return
        }

        let child = Process()
        child.executableURL = executableURL
        let pipe = Pipe()
        child.standardOutput = pipe
        child.standardError = pipe

        pipe.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let data = handle.availableData
            guard !data.isEmpty else {
                handle.readabilityHandler = nil
                Task { @MainActor in
                    self?.finishOutput()
                }
                return
            }

            let text = String(decoding: data, as: UTF8.self)
            Task { @MainActor in
                self?.handleOutput(text)
            }
        }
        child.terminationHandler = { [weak self] terminatedProcess in
            Task { @MainActor in
                self?.handleTermination(terminatedProcess)
            }
        }

        do {
            try child.run()
        } catch {
            pipe.fileHandleForReading.readabilityHandler = nil
            child.terminationHandler = nil
            state = .error("Could not start child: \(error.localizedDescription)")
            return
        }

        childProcess = child
        outputPipe = pipe
        outputBuffer = ""
        state = .starting
    }

    func stop() {
        guard let child = childProcess else {
            state = .stopped
            return
        }

        if child.isRunning {
            child.terminate()
        } else {
            handleTermination(child)
        }
    }

    func setLaunchAtLogin(_ enabled: Bool) {
        do {
            if enabled {
                try SMAppService.mainApp.register()
            } else {
                try SMAppService.mainApp.unregister()
            }
            launchAtLoginEnabled = enabled
            launchAtLoginError = nil
        } catch {
            launchAtLoginEnabled = SMAppService.mainApp.status == .enabled
            launchAtLoginError = "Launch at Login: \(error.localizedDescription)"
        }
    }

    func copyToPasteboard(_ value: String) {
        let pasteboard = NSPasteboard.general
        pasteboard.clearContents()
        pasteboard.setString(value, forType: .string)
    }

    func copyRecentLogs() {
        copyToPasteboard(recentLogs.joined(separator: "\n"))
    }

    private func handleOutput(_ text: String) {
        outputBuffer.append(text)
        while let newline = outputBuffer.firstIndex(of: "\n") {
            let rawLine = String(outputBuffer[..<newline])
            outputBuffer.removeSubrange(outputBuffer.startIndex...newline)
            consumeLine(rawLine)
        }
    }

    private func finishOutput() {
        guard !outputBuffer.isEmpty else { return }
        let rawLine = outputBuffer
        outputBuffer = ""
        consumeLine(rawLine)
    }

    private func consumeLine(_ rawLine: String) {
        let line = rawLine.hasSuffix("\r") ? String(rawLine.dropLast()) : rawLine
        guard !line.isEmpty else { return }

        recentLogs.append(line)
        if recentLogs.count > 100 {
            recentLogs.removeFirst(recentLogs.count - 100)
        }
        parseLine(line)
    }

    private func parseLine(_ line: String) {
        if let range = line.range(
            of: #"https://login\.tailscale\.com/\S+"#,
            options: .regularExpression
        ), let url = URL(string: String(line[range])) {
            state = .needsLogin(url)
        }

        guard line.contains("STATUS online ") else { return }
        var ip: String?
        var dns: String?
        for field in line.split(separator: " ") {
            let parts = field.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
            guard parts.count == 2 else { continue }
            switch parts[0] {
            case "ip":
                ip = String(parts[1])
            case "dns":
                dns = String(parts[1])
            default:
                break
            }
        }
        if let ip, let dns {
            state = .online(ip: ip, dns: dns)
        }
    }

    private func handleTermination(_ terminatedProcess: Process) {
        guard childProcess === terminatedProcess else { return }
        finishOutput()
        outputPipe?.fileHandleForReading.readabilityHandler = nil
        terminatedProcess.terminationHandler = nil
        childProcess = nil
        outputPipe = nil
        state = .stopped
    }
}
