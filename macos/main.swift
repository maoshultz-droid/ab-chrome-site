import AppKit
import SwiftUI
import ServiceManagement

func tr(_ ru: String, _ en: String) -> String {
    Locale.preferredLanguages.first?.hasPrefix("ru") == true ? ru : en
}

let helper = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/abchrome")
struct Settings: Codable {
    var enabled, network, cosmetic: Bool
    var subscriptions: [String]
    var updates: Bool
    var disable_app_updates: Bool?
    var interval_hours: Int
    var statistics, log_file: Bool
    var allowlist, custom_rules: [String]
}

func command(_ flag: String, input: Data? = nil) throws -> Data {
    let task = Process(), output = Pipe(), pipe = Pipe()
    task.executableURL = helper
    task.arguments = [flag]
    task.standardOutput = output
    task.standardInput = pipe
    try task.run()
    if let data = input { try pipe.fileHandleForWriting.write(contentsOf: data) }
    pipe.fileHandleForWriting.closeFile()
    let result = output.fileHandleForReading.readDataToEndOfFile()
    task.waitUntilExit()
    guard task.terminationStatus == 0 else { throw CocoaError(.fileReadCorruptFile) }
    return result
}

func lines(_ text: String) -> [String] {
    text.components(separatedBy: .newlines).map {
        $0.trimmingCharacters(in: .whitespaces)
    }.filter { !$0.isEmpty }
}

struct LatencyText: Decodable {
    let Menu, Details: String
}

final class SessionMetrics: ObservableObject {
    @Published var text: LatencyText?
    func read(_ payload: String) {
        let values = try? JSONDecoder().decode([String:LatencyText].self, from: Data(payload.utf8))
        text = values?[tr("ru","en")]
    }
}

struct Preferences: View {
    @ObservedObject var metrics: SessionMetrics
    @State var config: Settings
    @State var domains: String
    @State var rules: String
    @State var login = SMAppService.mainApp.status == .enabled
    @State var message = ""
    var close: () -> Void

    let lists = [("easylist","EasyList"), ("easyprivacy","EasyPrivacy"),
                 ("ruadlist","RU AdList"), ("cookie","EasyList Cookie"), ("annoyance","Fanboy’s Annoyance")]

    func save() {
        do {
            config.allowlist = lines(domains)
            config.custom_rules = lines(rules)
            _ = try command("-save-settings", input: JSONEncoder().encode(config))
            close()
        } catch { message = tr("Не удалось сохранить. Проверьте домены и интервал.", "Could not save. Check domains and interval.") }
    }

    func editor(_ title: String, _ text: Binding<String>) -> some View {
        VStack(alignment: .leading) {
            Text(title).foregroundStyle(.secondary)
            TextEditor(text: text).font(.system(.body, design: .monospaced)).padding(6)
                .background(Color(nsColor: .textBackgroundColor)).cornerRadius(6)
        }.padding()
    }

    var body: some View {
        VStack {
            TabView {
                Form {
                    Toggle(tr("Включить защиту","Enable protection"), isOn: $config.enabled)
                    Toggle(tr("Сетевая фильтрация","Network filtering"), isOn: $config.network)
                    Toggle(tr("Скрытие элементов","Element hiding"), isOn: $config.cosmetic)
                    Toggle(tr("Статистика сеанса","Session statistics"), isOn: $config.statistics)
                    Toggle(tr("Журнал без адресов страниц","Log without page URLs"), isOn: $config.log_file)
                    Toggle(tr("Автообновление AB Chrome при выходе","Update AB Chrome on quit"), isOn: Binding(
                        get: { !(config.disable_app_updates ?? false) },
                        set: { config.disable_app_updates = $0 ? nil : true }))
                    Toggle(tr("Открывать меню при входе","Open menu at login"), isOn: Binding(get: {login}, set: { value in
                        do {
                            if value { try SMAppService.mainApp.register() }
                            else { try SMAppService.mainApp.unregister() }
                            login = SMAppService.mainApp.status == .enabled
                            if SMAppService.mainApp.status == .requiresApproval {
                                SMAppService.openSystemSettingsLoginItems()
                            }
                        } catch { message = error.localizedDescription }
                    }))
                }.formStyle(.grouped).tabItem { Text(tr("Основные","General")) }
                Form {
                    ForEach(lists, id: \.0) { item in
                        Toggle(item.1, isOn: Binding(get: {config.subscriptions.contains(item.0)}, set: { value in
                            config.subscriptions.removeAll {$0 == item.0}
                            if value { config.subscriptions.append(item.0) }
                        }))
                    }
                    Toggle(tr("Обновлять списки","Update lists automatically"), isOn: $config.updates)
                    Stepper(tr("Интервал, ч. ","Interval, hours ") + String(config.interval_hours),
                            value: $config.interval_hours, in: 1...8760)
                }.formStyle(.grouped).tabItem { Text(tr("Подписки","Lists")) }
                editor(tr("Один домен в строке, например example.org","One domain per line, e.g. example.org"), $domains)
                    .tabItem { Text(tr("Исключения","Allowlist")) }
                editor(tr("Одно правило в строке","One rule per line"), $rules)
                    .tabItem { Text(tr("Мои правила","My rules")) }
                ScrollView {
                    Text(metrics.text?.Details ?? tr("Нет данных","No data"))
                        .monospacedDigit().textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading).padding()
                }.tabItem { Text(tr("Задержка","Latency")) }
            }
            if !message.isEmpty { Text(message).foregroundStyle(.red) }
            HStack {
                Text(tr("Изменения фильтров — со следующего запуска Chrome.","Filter changes apply next time Chrome starts."))
                    .foregroundStyle(.secondary).font(.caption)
                Spacer()
                Button(tr("Отмена","Cancel"), action: close).keyboardShortcut(.cancelAction)
                Button(tr("Сохранить","Save"), action: save).keyboardShortcut(.defaultAction)
            }
        }.padding(18).frame(width: 550, height: 440)
    }
}

final class MenuController: NSObject, NSApplicationDelegate, NSMenuDelegate {
    let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    var task: Process?
    var input: Pipe?
    var window: NSWindow?
    var state = "idle"
    let metrics = SessionMetrics()
    var blocked = "-", allowed = "-"
    var canUpdate = false
    var update = ""
    var quitting = false
    var updater: Process?
    var updateInput: Pipe?
    var nextVersion = ""

    func watchUpdates() {
        let child = Process(), input = Pipe(), output = Pipe()
        child.executableURL = helper
        child.arguments = ["-app-updater"]
        child.standardInput = input
        child.standardOutput = output
        output.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let data = handle.availableData
            guard !data.isEmpty else { handle.readabilityHandler = nil; return }
            let version = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            DispatchQueue.main.async { self?.nextVersion = version }
        }
        do {
            try child.run()
            updater = child
            updateInput = input
        } catch { output.fileHandleForReading.readabilityHandler = nil }
    }

    func finishQuit() {
        if let updater, updater.isRunning {
            try? updateInput?.fileHandleForWriting.write(contentsOf: Data("apply\n".utf8))
            try? updateInput?.fileHandleForWriting.close()
            updater.waitUntilExit()
            if updater.terminationStatus != 0 {
                alert(tr("Не удалось обновить AB Chrome. Повторим при следующем запуске.",
                         "AB Chrome could not update. It will retry on next launch."))
            }
        }
        NSApp.terminate(nil)
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        let menu = NSMenu()
        menu.delegate = self
        menu.autoenablesItems = false
        item.menu = menu
        icon()
        let edit = NSMenu(title: tr("Правка","Edit"))
        for (name, action, key) in [(tr("Вырезать","Cut"),"cut:","x"),(tr("Копировать","Copy"),"copy:","c"),(tr("Вставить","Paste"),"paste:","v"),(tr("Выбрать всё","Select All"),"selectAll:","a")] {
            edit.addItem(withTitle: name, action: NSSelectorFromString(action), keyEquivalent: key)
        }
        let main = NSMenu()
        main.addItem(NSMenuItem())
        main.addItem(NSMenuItem())
        main.items[1].submenu = edit
        NSApp.mainMenu = main
        if !CommandLine.arguments.contains("--ui-test") { watchUpdates() }
        if CommandLine.arguments.contains("--ui-test") {
            DispatchQueue.main.async {
                self.menuNeedsUpdate(menu)
                precondition(self.item.button?.image != nil && menu.items.count >= 5)
                self.receive("AB active 42 108 true")
                self.menuNeedsUpdate(menu)
                precondition(menu.items.contains { $0.title.hasSuffix("42") })
                self.settings()
                guard let window = self.window else { fatalError("No preferences window") }
                for name in [NSAppearance.Name.aqua, .darkAqua] {
                    window.appearance = NSAppearance(named: name)
                    window.displayIfNeeded()
                    precondition(window.isVisible && window.contentView != nil)
                }
                window.close()
                print("Menu and preferences window OK")
                NSApp.terminate(nil)
            }
        }
    }

    func icon() {
        let symbol = state == "active" ? "checkmark.shield.fill" : state == "paused" ? "pause.circle" : "shield"
        item.button?.image = NSImage(systemSymbolName: symbol, accessibilityDescription: "AB Chrome")
        item.button?.toolTip = "AB Chrome"
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        func row(_ text: String, _ action: Selector? = nil) {
            let entry = menu.addItem(withTitle: text, action: action, keyEquivalent: "")
            entry.target = self
            entry.isEnabled = action != nil
        }
        let labels = ["idle":tr("Остановлен","Stopped"),"active":tr("Защита включена","Protected"),
                      "off":tr("Без защиты","Protection off"),"paused":tr("Пауза","Paused"),
                      "starting":tr("Запуск…","Starting…"),"stopping":tr("Закрытие…","Closing…")]
        row("AB Chrome  ·  " + (labels[state] ?? state))
        if blocked != "-" {
            row(tr("Заблокировано","Blocked") + "   " + blocked)
            row(tr("Разрешено","Allowed") + "   " + allowed)
        }
        menu.addItem(.separator())
        if let text = metrics.text { row(text.Menu) }
        if task == nil { row(tr("Запустить Chrome","Start Chrome"), #selector(start)) }
        else if state != "stopping" {
            if state == "active" || state == "paused" {
                row(state == "active" ? tr("Приостановить защиту","Pause protection") : tr("Возобновить защиту","Resume protection"), #selector(toggle))
                row(tr("Для смены стилей обновите страницу","Reload pages to refresh styles"))
            }
            if canUpdate {
                row(tr("Обновить списки","Update lists"), update == "busy" ? nil : #selector(refresh))
                if !update.isEmpty {
                    row(update == "busy" ? tr("Проверка…","Checking…") : update == "updated" ? tr("Списки проверены","Lists checked") : tr("Ошибка обновления","Update failed"))
                }
            }
            row(tr("Закрыть управляемый Chrome","Close managed Chrome"), #selector(stop))
        }
        menu.addItem(.separator())
        row(tr("Настройки…","Settings…"), #selector(settings))
        if !nextVersion.isEmpty { row(tr("При выходе установится ","Will update on quit to ") + nextVersion) }
        row(tr("Выйти из AB Chrome","Quit AB Chrome"), #selector(quit))
    }

    func alert(_ text: String) {
        NSApp.activate(ignoringOtherApps: true)
        let box = NSAlert()
        box.messageText = text
        box.runModal()
    }

    func receive(_ line: String) {
        let fields = line.split(separator:" ", maxSplits:5).map(String.init)
        guard fields.first == "AB", fields.count >= 2, state != "stopping" else {return}
        if fields.count == 2 { update = fields[1]; return }
        guard fields.count >= 5 else {return}
        metrics.read(fields.count == 6 ? fields[5] : "{}")
        state = fields[1]; blocked = fields[2]; allowed = fields[3]; canUpdate = fields[4] == "true"
        icon()
    }

    @objc func start() {
        guard task == nil else { return }
        let child = Process(), output = Pipe(), pipe = Pipe()
        child.executableURL = helper
        child.arguments = ["-menu"]
        child.standardInput = pipe
        child.standardOutput = output
        child.terminationHandler = { [weak self] process in
            DispatchQueue.main.async {
                guard let self = self else {return}
                self.task = nil; self.input = nil
                let unexpected = self.state != "stopping" && process.terminationStatus != 0
                self.metrics.text = nil; self.blocked = "-"; self.allowed = "-"
                self.state = "idle"; self.icon()
                if self.quitting { self.finishQuit() }
                else if unexpected { self.alert(tr("Проверьте установку Chrome, настройки, сеть и занятость профиля.","Check Chrome installation, settings, network and whether the profile is in use.")) }
            }
        }
        do {
            try child.run()
            task = child; input = pipe; state = "starting"
            blocked = "-"; allowed = "-"; update = ""; canUpdate = false
            Task { @MainActor in
                for try await line in output.fileHandleForReading.bytes.lines {
                    if self.task === child {self.receive(line)}
                }
            }
        } catch { alert(error.localizedDescription) }
    }

    func send(_ text: String) {
        do { try input?.fileHandleForWriting.write(contentsOf: Data((text+"\n").utf8)) }
        catch { alert(error.localizedDescription) }
    }
    @objc func toggle() { send(state == "paused" ? "resume" : "pause") }
    @objc func refresh() { update = "busy"; send("update") }
    @objc func stop() { state = "stopping"; icon(); input?.fileHandleForWriting.closeFile(); input = nil }
    @objc func quit() {
        if task == nil { finishQuit() }
        else { quitting = true; stop() }
    }
    @objc func settings() {
        NSApp.activate(ignoringOtherApps: true)
        if let w = window, w.isVisible { w.makeKeyAndOrderFront(nil); return }
        do {
            let cfg = try JSONDecoder().decode(Settings.self, from: command("-settings"))
            let view = Preferences(metrics: metrics, config: cfg, domains: cfg.allowlist.joined(separator:"\n"),
                                   rules: cfg.custom_rules.joined(separator:"\n"), close: { [weak self] in self?.window?.close() })
            let w = NSWindow(contentViewController: NSHostingController(rootView: view))
            w.title = "AB Chrome"
            w.styleMask = [.titled, .closable, .miniaturizable]
            w.isReleasedWhenClosed = false
            window = w
            w.center(); w.makeKeyAndOrderFront(nil)
        } catch { alert(tr("Проверьте config.json","Check config.json")) }
    }
}

if CommandLine.arguments.contains("--self-test") {
    let data = try command("-settings")
    let cfg = try JSONDecoder().decode(Settings.self, from: data)
    _ = try command("-validate", input: JSONEncoder().encode(cfg))
    precondition(lines(" abc \n\ndef") == ["abc","def"])
    let metrics = SessionMetrics()
    metrics.read(#"{"en":{"Menu":"A","Details":"B C"},"ru":{"Menu":"A","Details":"B C"}}"#)
    precondition(metrics.text?.Details == "B C")
    print("Settings round trip OK")
} else {
    let application = NSApplication.shared
    let delegate = MenuController()
    application.delegate = delegate
    application.run()
}
