// 快鸽 · 局域网快传 —— macOS 原生界面（AppKit）
// 内核为同目录下的 qp-core（Go 实现，负责设备发现与文件传输）

import AppKit
import Darwin

// MARK: - 主题

enum C {
    static let bg      = NSColor(srgbRed: 0.043, green: 0.051, blue: 0.071, alpha: 1)
    static let panel   = NSColor(srgbRed: 0.071, green: 0.082, blue: 0.110, alpha: 1)
    static let panel2  = NSColor(srgbRed: 0.086, green: 0.098, blue: 0.133, alpha: 1)
    static let line    = NSColor(srgbRed: 0.141, green: 0.165, blue: 0.216, alpha: 1)
    static let text    = NSColor(srgbRed: 0.910, green: 0.925, blue: 0.957, alpha: 1)
    static let muted   = NSColor(srgbRed: 0.545, green: 0.576, blue: 0.655, alpha: 1)
    static let muted2  = NSColor(srgbRed: 0.373, green: 0.408, blue: 0.475, alpha: 1)
    static let accent  = NSColor(srgbRed: 0.310, green: 0.549, blue: 1.0, alpha: 1)
    static let ok      = NSColor(srgbRed: 0.204, green: 0.827, blue: 0.600, alpha: 1)
    static let danger  = NSColor(srgbRed: 0.973, green: 0.443, blue: 0.443, alpha: 1)
}

// MARK: - 小工具

func humanSize(_ n: Int64) -> String {
    if n < 1024 { return "\(n) B" }
    let units = ["KB", "MB", "GB", "TB"]
    var v = Double(n)
    var i = -1
    repeat { v /= 1024; i += 1 } while v >= 1024 && i < units.count - 1
    return v < 10 ? String(format: "%.2f %@", v, units[i]) : String(format: "%.1f %@", v, units[i])
}

func timeAgo(_ ts: Int64) -> String {
    let now = Int64(Date().timeIntervalSince1970)
    let d = now - ts
    if d < 60 { return "刚刚" }
    if d < 3600 { return "\(d / 60) 分钟前" }
    if d < 86400 { return "\(d / 3600) 小时前" }
    let f = DateFormatter()
    f.dateFormat = "M/d HH:mm"
    return f.string(from: Date(timeIntervalSince1970: TimeInterval(ts)))
}

func osLabel(_ os: String) -> String {
    switch os {
    case "darwin": return "macOS"
    case "windows": return "Windows"
    case "linux": return "Linux"
    default: return os.isEmpty ? "未知" : os
    }
}

func hashColor(_ s: String) -> NSColor {
    var h: UInt32 = 0
    for c in s.unicodeScalars { h = h &* 31 &+ c.value }
    let hue = CGFloat(h % 360) / 360.0
    return NSColor(hue: hue, saturation: 0.62, brightness: 0.72, alpha: 1)
}

func label(_ text: String, size: CGFloat, weight: NSFont.Weight = .regular, color: NSColor = C.text) -> NSTextField {
    let l = NSTextField(labelWithString: text)
    l.font = NSFont.systemFont(ofSize: size, weight: weight)
    l.textColor = color
    l.lineBreakMode = .byTruncatingTail
    return l
}

final class FlippedView: NSView {
    override var isFlipped: Bool { true }
}

final class RoundView: NSView {
    var fill: NSColor = C.panel
    var radius: CGFloat = 12
    var border: NSColor? = C.line
    override func draw(_ dirtyRect: NSRect) {
        let path = NSBezierPath(roundedRect: bounds.insetBy(dx: 0.5, dy: 0.5), xRadius: radius, yRadius: radius)
        fill.setFill()
        path.fill()
        if let b = border {
            b.setStroke()
            path.lineWidth = 1
            path.stroke()
        }
    }
}

// MARK: - 应用

final class AppDelegate: NSObject, NSApplicationDelegate {
    var controller: MainController!

    func applicationDidFinishLaunching(_ notification: Notification) {
        controller = MainController()
        controller.show()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationWillTerminate(_ notification: Notification) {
        controller?.core.shutdown()
    }
}

// MARK: - 主界面

final class MainController: NSObject, NSWindowDelegate {
    let core = Core()
    var window: NSWindow!

    var selfInfo: SelfInfo?
    var peers: [Peer] = []
    var selected: Peer?
    var queue: [SendItem] = []
    var sending = false

    var peerRows: [String: PeerRow] = [:]
    let peerStack = NSStackView()
    let fileStack = NSStackView()
    let queueStack = NSStackView()

    let selfNameLabel = label("—", size: 13.5, weight: .medium)
    let selfAddrLabel = label("—", size: 12, color: C.muted)
    let peerCountLabel = label("0 台在线", size: 11.5, color: C.ok)
    let targetLabel = label("未选择设备", size: 12.5, color: C.muted)
    let sendButton = NSButton(title: "发送", target: nil, action: nil)
    let progress = NSProgressIndicator()
    let progressLabel = label("", size: 12, color: C.muted)

    let dropZone = DropZone()
    let autoSwitch = NSButton(checkboxWithTitle: "自动接收", target: nil, action: nil)

    // MARK: 构建窗口

    func show() {
        window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 1200, height: 840),
            styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
            backing: .buffered, defer: false)
        window.title = "快鸽 · 局域网快传"
        window.titlebarAppearsTransparent = true
        window.titleVisibility = .hidden
        window.appearance = NSAppearance(named: .darkAqua)
        window.backgroundColor = C.bg
        window.minSize = NSSize(width: 900, height: 620)
        window.delegate = self
        window.contentView = buildRoot()
        window.center()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)

        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "1" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { self.dumpLayout() }
        }
        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "6" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { self.openSettings() }
        }
        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "7" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { self.selfCheckSettings() }
        }
        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "2" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 10.0) { self.selfCheckHit() }
        }
        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "3" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 10.0) { self.selfCheckSend() }
        }
        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "5" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 10.0) { self.selfCheckRealClick() }
        }
        if ProcessInfo.processInfo.environment["QP_UI_CHECK"] == "4" {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { self.selfCheckQueue() }
        }

        let name = Host.current().localizedName ?? "我的 Mac"
        if core.boot(displayName: name) {
            startPolling()
        } else {
            let a = NSAlert()
            a.messageText = "内核启动失败"
            a.informativeText = "找不到或无法运行 qp-core，请确认它位于程序包的 Resources 目录内。"
            a.alertStyle = .critical
            a.runModal()
            NSApp.terminate(nil)
        }
    }

    /// 发送自检：选中首台设备，把 /tmp/qp-ui-src 整个目录加入队列并实际发送
    func selfCheckSend() {
        var lines: [String] = []
        lines.append("发现设备数: \(peers.count)")
        // 只发本机测试接收端，避免把测试数据发到用户的真实设备上
        guard let p = peers.first(where: { $0.name.contains("测试接收端") }) else {
            lines.append("没有找到测试接收端（名字含「测试接收端」），自检跳过")
            try? lines.joined(separator: "\n").write(toFile: "/tmp/qp-ui-send.txt", atomically: true, encoding: .utf8)
            NSApp.terminate(nil)
            return
        }
        selected = p
        lines.append("选中设备: \(p.name) \(p.ip):\(p.port)")

        enqueue([URL(fileURLWithPath: "/tmp/qp-ui-src")])
        lines.append("队列条目数: \(queue.count)")
        for q in queue { lines.append("  \(q.rel)  \(q.size)") }

        handleSend()
        DispatchQueue.main.asyncAfter(deadline: .now() + 8) {
            lines.append("进度文字: \(self.progressLabel.stringValue)")
            lines.append("队列剩余: \(self.queue.count)")
            try? lines.joined(separator: "\n").write(toFile: "/tmp/qp-ui-send.txt", atomically: true, encoding: .utf8)
            NSApp.terminate(nil)
        }
    }

    /// 布局自检：把窗口内各视图的实际位置写入 /tmp/qp-layout.txt
    /// 自检：从窗口顶层做完整 hitTest，并用真实 NSEvent 点击设备行确认事件链路可用。
    /// 注意：以前这里直接调 onClick()，绕过了 hitTest/mouseDown，曾导致「自检通过但实际点不动」。
    func selfCheckHit() {
        var lines: [String] = []
        let rows = peerStack.arrangedSubviews.compactMap { $0 as? PeerRow }
        lines.append("PeerRow 数量: \(rows.count)")
        if let first = rows.first, let root = window.contentView {
            // 关键回归项：documentView 高度为 0 时行会被绘制但收不到点击
            if let clip = peerStack.enclosingScrollView?.contentView, let doc = clip.documentView {
                lines.append("文档视图高度: \(doc.frame.height) (必须 > 0)")
            }
            // 从 contentView 的父视图（NSThemeFrame）做顶层 hitTest，坐标要传它自己的坐标系
            let centerInRoot = first.convert(NSPoint(x: first.bounds.midX, y: first.bounds.midY), to: root)
            let inTheme = root.superview?.convert(centerInRoot, from: root) ?? centerInRoot
            let hit = root.superview?.hitTest(inTheme)
            var chain: [String] = []
            var cur: NSView? = hit
            while let c = cur { chain.append(String(describing: type(of: c))); cur = c.superview }
            lines.append("顶层 hitTest 命中: \(hit.map { String(describing: type(of: $0)) } ?? "nil")")
            lines.append("命中链路含 PeerRow: \(chain.contains("PeerRow"))")

            // 用真实事件点击，而不是直接调闭包
            selected = nil
            renderPeers()
            updateSendState()
            root.layoutSubtreeIfNeeded()
            let fresh = peerStack.arrangedSubviews.compactMap { $0 as? PeerRow }.first
            let centerWin = (fresh ?? first).convert(NSPoint(x: (fresh ?? first).bounds.midX, y: (fresh ?? first).bounds.midY), to: nil)
            if let ev = NSEvent.mouseEvent(with: .leftMouseDown, location: centerWin,
                                           modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime,
                                           windowNumber: window.windowNumber, context: nil,
                                           eventNumber: 1, clickCount: 1, pressure: 1) {
                window.sendEvent(ev)
            }
            lines.append("真实事件点击后 selected: \(selected?.name ?? "nil")")
            lines.append("发送按钮可用: \(sendButton.isEnabled)")
            lines.append("目标文案: \(targetLabel.stringValue)")
        }
        try? lines.joined(separator: "\n").write(toFile: "/tmp/qp-hit.txt", atomically: true, encoding: .utf8)
        NSApp.terminate(nil)
    }

    /// 真实点击自检：用 NSEvent 走 window.sendEvent 的完整分发链（hitTest → mouseDown），
    /// 再用 CGEvent 发一次真正的系统鼠标点击，两层都记下来。之前的 =2 是直接调 onClick，绕过了事件分发。
    func selfCheckRealClick() {
        var lines: [String] = []
        let rows = peerStack.arrangedSubviews.compactMap { $0 as? PeerRow }
        lines.append("PeerRow 数量: \(rows.count)")
        guard let row = rows.first else {
            lines.append("没有可点的行")
            try? lines.joined(separator: "\n").write(toFile: "/tmp/qp-realclick.txt", atomically: true, encoding: .utf8)
            NSApp.terminate(nil)
            return
        }
        lines.append("行 frame(窗口内): \(row.convert(row.bounds, to: nil))")
        lines.append("初始 selected: \(selected?.name ?? "nil")")
        // 放一个文件在队列里，模拟用户真实场景（有文件待发但设备未选）
        try? "realclick".write(toFile: "/tmp/qp-realclick-src.txt", atomically: true, encoding: .utf8)
        enqueue([URL(fileURLWithPath: "/tmp/qp-realclick-src.txt")])
        selected = nil
        renderPeers()
        updateSendState()
        lines.append("入队后(未选设备) 队列: \(queue.count), 发送按钮可用: \(sendButton.isEnabled)")

        // 回归项：滚动文档视图必须有高度，否则行被绘制但收不到点击（1.2.0 的真实 bug）
        if let clip = peerStack.enclosingScrollView?.contentView, let doc = clip.documentView {
            lines.append("文档视图高度: \(doc.frame.height) (必须 > 0)")
        }

        // ---- 第 1 层：window.sendEvent 完整分发（点第 2 行，期望 selected 切到它）----
        let target = rows.count >= 2 ? rows[1] : rows[0]
        lines.append("第 1 层目标行: \(target.peer.name)")
        let centerWin = target.convert(NSPoint(x: target.bounds.midX, y: target.bounds.midY), to: nil)
        if let ev = NSEvent.mouseEvent(with: .leftMouseDown, location: centerWin,
                                       modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime,
                                       windowNumber: window.windowNumber, context: nil,
                                       eventNumber: 1, clickCount: 1, pressure: 1) {
            window.sendEvent(ev)
            lines.append("sendEvent 后 selected: \(selected?.name ?? "nil")")
        } else {
            lines.append("构造 NSEvent 失败")
        }

        // 复原，避免影响下一层判断
        selected = nil
        renderPeers()
        updateSendState()

        // ---- 第 2 层：真实系统鼠标点击（CGEvent）----
        // 必须让 runloop 跑一轮完成布局，否则新行的 bounds 还是 0，落点会算错
        window.level = .floating          // 置顶，避免被其他窗口挡住
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) {
            self.window.contentView?.layoutSubtreeIfNeeded()
            let rows2 = self.peerStack.arrangedSubviews.compactMap { $0 as? PeerRow }
            let target2 = rows2.count >= 2 ? rows2[1] : rows2[0]
            lines.append("第 2 层目标行: \(target2.peer.name) bounds: \(target2.bounds)")
            let screenRect = self.window.convertToScreen(target2.convert(target2.bounds, to: nil))
            let primary = NSScreen.screens.first
            let pt = CGPoint(x: screenRect.midX, y: (primary?.frame.maxY ?? 0) - screenRect.midY)
            lines.append("CGEvent 落点: \(pt)")
            let src = CGEventSource(stateID: .hidSystemState)
            CGEvent(mouseEventSource: src, mouseType: .mouseMoved, mouseCursorPosition: pt, mouseButton: .left)?.post(tap: .cghidEventTap)
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                CGEvent(mouseEventSource: src, mouseType: .leftMouseDown, mouseCursorPosition: pt, mouseButton: .left)?.post(tap: .cghidEventTap)
                CGEvent(mouseEventSource: src, mouseType: .leftMouseUp, mouseCursorPosition: pt, mouseButton: .left)?.post(tap: .cghidEventTap)

                DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) {
                    lines.append("CGEvent 真实点击后 selected: \(self.selected?.name ?? "nil")")
                    lines.append("发送按钮可用: \(self.sendButton.isEnabled)")
                    lines.append("目标文案: \(self.targetLabel.stringValue)")
                    lines.append("AXIsProcessTrusted: \(AXIsProcessTrusted())")
                    try? lines.joined(separator: "\n").write(toFile: "/tmp/qp-realclick.txt", atomically: true, encoding: .utf8)
                    NSApp.terminate(nil)
                }
            }
        }
    }

    /// 自检：入队一个目录，检查是否折叠成单行，并停留一段时间便于截图
    func selfCheckQueue() {
        var lines: [String] = []
        if let p = ProcessInfo.processInfo.environment["QP_CHECK_SRC"], !p.isEmpty {
            enqueue([URL(fileURLWithPath: p)])
        }
        lines.append("队列 \(queue.count) 项")
        func texts(_ v: NSView, _ pad: String) {
            if let tf = v as? NSTextField, !tf.stringValue.isEmpty { lines.append(pad + "\"" + tf.stringValue + "\"") }
            for s in v.subviews { texts(s, pad + "  ") }
        }
        for row in queueStack.arrangedSubviews {
            lines.append("行 \(type(of: row))")
            texts(row, "  ")
        }
        let out = ProcessInfo.processInfo.environment["QP_CHECK_OUT"] ?? "/tmp/qp-queue.txt"
        try? lines.joined(separator: "\n").write(toFile: out, atomically: true, encoding: .utf8)
        NSLog("队列自检写入 \(out)")
    }

    func dumpLayout() {        guard let root = window.contentView else { return }
        var lines: [String] = ["window: \(window.frame.size.width)x\(window.frame.size.height)"]
        func walk(_ v: NSView, _ depth: Int) {
            let f = v.convert(v.bounds, to: root)
            let pad = String(repeating: "  ", count: depth)
            let cls = String(describing: type(of: v))
            var tag = ""
            if let tf = v as? NSTextField, !tf.stringValue.isEmpty { tag = " \"\(tf.stringValue)\" " }
            if let b = v as? NSButton, !b.title.isEmpty { tag = " [\(b.title)] " }
            lines.append("\(pad)\(cls) @(\(Int(f.minX)),\(Int(f.minY))) \(Int(f.width))x\(Int(f.height))\(tag)")
            for sub in v.subviews { walk(sub, depth + 1) }
        }
        for sub in root.subviews { walk(sub, 1) }
        try? lines.joined(separator: "\n").write(toFile: "/tmp/qp-layout.txt", atomically: true, encoding: .utf8)
        NSLog("布局已写入 /tmp/qp-layout.txt")
    }

    func windowWillClose(_ notification: Notification) {
        core.shutdown()
        NSApp.terminate(nil)
    }

    func buildRoot() -> NSView {
        let root = FlippedView()
        root.wantsLayer = true
        root.layer?.backgroundColor = C.bg.cgColor

        // ---- 顶栏 ----
        let header = NSView()
        header.translatesAutoresizingMaskIntoConstraints = false

        let logoBox = RoundView()
        logoBox.fill = C.accent
        logoBox.radius = 10
        logoBox.border = nil
        logoBox.translatesAutoresizingMaskIntoConstraints = false

        let bird = NSImageView()
        bird.image = NSImage(systemSymbolName: "paperplane.fill", accessibilityDescription: nil)
        bird.contentTintColor = .white
        bird.imageScaling = .scaleProportionallyDown
        bird.translatesAutoresizingMaskIntoConstraints = false
        logoBox.addSubview(bird)

        let title = label("快鸽", size: 17, weight: .semibold)
        title.translatesAutoresizingMaskIntoConstraints = false
        let sub = label("局域网文件快传", size: 11.5, color: C.muted2)
        sub.translatesAutoresizingMaskIntoConstraints = false

        selfNameLabel.translatesAutoresizingMaskIntoConstraints = false
        selfAddrLabel.translatesAutoresizingMaskIntoConstraints = false
        peerCountLabel.translatesAutoresizingMaskIntoConstraints = false

        let dot = NSView()
        dot.wantsLayer = true
        dot.layer?.backgroundColor = C.ok.cgColor
        dot.layer?.cornerRadius = 3
        dot.translatesAutoresizingMaskIntoConstraints = false

        let gearBtn = NSButton(title: "", target: self, action: #selector(openSettings))
        gearBtn.image = NSImage(systemSymbolName: "gearshape", accessibilityDescription: "设置")
        gearBtn.isBordered = false
        gearBtn.contentTintColor = C.muted2
        gearBtn.translatesAutoresizingMaskIntoConstraints = false

        let quitBtn = NSButton(title: "", target: self, action: #selector(handleQuit))
        quitBtn.image = NSImage(systemSymbolName: "power", accessibilityDescription: "退出")
        quitBtn.isBordered = false
        quitBtn.contentTintColor = C.muted2
        quitBtn.translatesAutoresizingMaskIntoConstraints = false

        let nameBtn = NSButton(title: "", target: self, action: #selector(renameSelf))
        nameBtn.isBordered = false
        nameBtn.image = NSImage(systemSymbolName: "pencil", accessibilityDescription: "改名")
        nameBtn.contentTintColor = C.muted2
        nameBtn.translatesAutoresizingMaskIntoConstraints = false

        [logoBox, title, sub, selfNameLabel, nameBtn, selfAddrLabel, dot, peerCountLabel, gearBtn, quitBtn].forEach { header.addSubview($0) }

        // ---- 左侧 ----
        let sidebar = RoundView()
        sidebar.fill = C.panel
        sidebar.translatesAutoresizingMaskIntoConstraints = false

        let sideTitle = label("附近设备", size: 11.5, weight: .medium, color: C.muted2)
        sideTitle.translatesAutoresizingMaskIntoConstraints = false

        peerStack.orientation = .vertical
        peerStack.alignment = .leading
        peerStack.spacing = 4
        peerStack.translatesAutoresizingMaskIntoConstraints = false

        let peerScroll = NSScrollView()
        peerScroll.drawsBackground = false
        peerScroll.hasVerticalScroller = true
        peerScroll.autohidesScrollers = true
        peerScroll.translatesAutoresizingMaskIntoConstraints = false
        let peerClip = FlippedView()
        peerClip.translatesAutoresizingMaskIntoConstraints = false
        peerClip.addSubview(peerStack)
        peerScroll.documentView = peerClip

        let addBtn = NSButton(title: "＋ 手动添加设备", target: self, action: #selector(handleAddPeer))
        addBtn.isBordered = false
        addBtn.font = NSFont.systemFont(ofSize: 12.5)
        addBtn.contentTintColor = C.muted
        addBtn.translatesAutoresizingMaskIntoConstraints = false

        [sideTitle, peerScroll, addBtn].forEach { sidebar.addSubview($0) }

        // ---- 右侧 ----
        let mainArea = NSView()
        mainArea.translatesAutoresizingMaskIntoConstraints = false

        dropZone.translatesAutoresizingMaskIntoConstraints = false
        dropZone.onFiles = { [weak self] urls in self?.enqueue(urls) }

        queueStack.orientation = .vertical
        queueStack.alignment = .leading
        queueStack.spacing = 6
        queueStack.translatesAutoresizingMaskIntoConstraints = false

        targetLabel.translatesAutoresizingMaskIntoConstraints = false
        sendButton.target = self
        sendButton.action = #selector(handleSend)
        sendButton.bezelStyle = .rounded
        sendButton.keyEquivalent = "\r"
        sendButton.isEnabled = false
        sendButton.translatesAutoresizingMaskIntoConstraints = false

        progress.isIndeterminate = false
        progress.minValue = 0
        progress.maxValue = 1
        progress.doubleValue = 0
        progress.isHidden = true
        progress.translatesAutoresizingMaskIntoConstraints = false
        progressLabel.translatesAutoresizingMaskIntoConstraints = false

        let recvCard = RoundView()
        recvCard.fill = C.panel
        recvCard.translatesAutoresizingMaskIntoConstraints = false

        let recvTitle = label("接收的文件", size: 13, weight: .medium)
        recvTitle.translatesAutoresizingMaskIntoConstraints = false

        autoSwitch.target = self
        autoSwitch.action = #selector(toggleAuto)
        autoSwitch.font = NSFont.systemFont(ofSize: 12)
        autoSwitch.contentTintColor = C.muted
        autoSwitch.translatesAutoresizingMaskIntoConstraints = false

        let openDirBtn = NSButton(title: "打开目录", target: self, action: #selector(openSaveDir))
        openDirBtn.bezelStyle = .rounded
        openDirBtn.controlSize = .small
        openDirBtn.translatesAutoresizingMaskIntoConstraints = false

        fileStack.orientation = .vertical
        fileStack.alignment = .leading
        fileStack.spacing = 2
        fileStack.translatesAutoresizingMaskIntoConstraints = false

        let fileScroll = NSScrollView()
        fileScroll.drawsBackground = false
        fileScroll.hasVerticalScroller = true
        fileScroll.autohidesScrollers = true
        fileScroll.translatesAutoresizingMaskIntoConstraints = false
        let fileClip = FlippedView()
        fileClip.translatesAutoresizingMaskIntoConstraints = false
        fileClip.addSubview(fileStack)
        fileScroll.documentView = fileClip

        [recvTitle, autoSwitch, openDirBtn, fileScroll].forEach { recvCard.addSubview($0) }

        [dropZone, queueStack, targetLabel, sendButton, progress, progressLabel, recvCard].forEach { mainArea.addSubview($0) }
        [header, sidebar, mainArea].forEach { root.addSubview($0) }

        NSLayoutConstraint.activate([
            header.topAnchor.constraint(equalTo: root.topAnchor, constant: 30),
            header.leadingAnchor.constraint(equalTo: root.leadingAnchor, constant: 22),
            header.trailingAnchor.constraint(equalTo: root.trailingAnchor, constant: -22),
            header.heightAnchor.constraint(equalToConstant: 56),

            logoBox.leadingAnchor.constraint(equalTo: header.leadingAnchor),
            logoBox.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            logoBox.widthAnchor.constraint(equalToConstant: 38),
            logoBox.heightAnchor.constraint(equalToConstant: 38),
            bird.centerXAnchor.constraint(equalTo: logoBox.centerXAnchor),
            bird.centerYAnchor.constraint(equalTo: logoBox.centerYAnchor),
            bird.widthAnchor.constraint(equalToConstant: 20),
            bird.heightAnchor.constraint(equalToConstant: 20),

            title.leadingAnchor.constraint(equalTo: logoBox.trailingAnchor, constant: 11),
            title.topAnchor.constraint(equalTo: logoBox.topAnchor, constant: 1),
            sub.leadingAnchor.constraint(equalTo: title.leadingAnchor),
            sub.topAnchor.constraint(equalTo: title.bottomAnchor, constant: 1),

            quitBtn.trailingAnchor.constraint(equalTo: header.trailingAnchor),
            quitBtn.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            quitBtn.widthAnchor.constraint(equalToConstant: 26),
            quitBtn.heightAnchor.constraint(equalToConstant: 26),

            gearBtn.trailingAnchor.constraint(equalTo: quitBtn.leadingAnchor, constant: -6),
            gearBtn.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            gearBtn.widthAnchor.constraint(equalToConstant: 26),
            gearBtn.heightAnchor.constraint(equalToConstant: 26),

            peerCountLabel.trailingAnchor.constraint(equalTo: gearBtn.leadingAnchor, constant: -12),
            peerCountLabel.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            dot.trailingAnchor.constraint(equalTo: peerCountLabel.leadingAnchor, constant: -5),
            dot.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            dot.widthAnchor.constraint(equalToConstant: 6),
            dot.heightAnchor.constraint(equalToConstant: 6),

            selfAddrLabel.trailingAnchor.constraint(equalTo: dot.leadingAnchor, constant: -14),
            selfAddrLabel.centerYAnchor.constraint(equalTo: header.centerYAnchor),

            nameBtn.trailingAnchor.constraint(equalTo: selfAddrLabel.leadingAnchor, constant: -14),
            nameBtn.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            nameBtn.widthAnchor.constraint(equalToConstant: 18),

            selfNameLabel.trailingAnchor.constraint(equalTo: nameBtn.leadingAnchor, constant: -3),
            selfNameLabel.centerYAnchor.constraint(equalTo: header.centerYAnchor),

            sidebar.topAnchor.constraint(equalTo: header.bottomAnchor, constant: 8),
            sidebar.leadingAnchor.constraint(equalTo: root.leadingAnchor, constant: 22),
            sidebar.bottomAnchor.constraint(equalTo: root.bottomAnchor, constant: -22),
            sidebar.widthAnchor.constraint(equalToConstant: 280),

            sideTitle.topAnchor.constraint(equalTo: sidebar.topAnchor, constant: 14),
            sideTitle.leadingAnchor.constraint(equalTo: sidebar.leadingAnchor, constant: 14),

            peerScroll.topAnchor.constraint(equalTo: sideTitle.bottomAnchor, constant: 8),
            peerScroll.leadingAnchor.constraint(equalTo: sidebar.leadingAnchor, constant: 8),
            peerScroll.trailingAnchor.constraint(equalTo: sidebar.trailingAnchor, constant: -8),
            peerScroll.bottomAnchor.constraint(equalTo: addBtn.topAnchor, constant: -6),

            peerClip.leadingAnchor.constraint(equalTo: peerScroll.contentView.leadingAnchor),
            peerClip.trailingAnchor.constraint(equalTo: peerScroll.contentView.trailingAnchor),
            peerClip.topAnchor.constraint(equalTo: peerScroll.contentView.topAnchor),
            // documentView 必须有高度，否则它 bounds 为 0，行虽被绘制却收不到点击
            peerClip.heightAnchor.constraint(greaterThanOrEqualTo: peerScroll.contentView.heightAnchor),
            peerStack.leadingAnchor.constraint(equalTo: peerClip.leadingAnchor),
            peerStack.trailingAnchor.constraint(equalTo: peerClip.trailingAnchor),
            peerStack.topAnchor.constraint(equalTo: peerClip.topAnchor, constant: 2),
            peerClip.bottomAnchor.constraint(equalTo: peerStack.bottomAnchor, constant: 4),

            addBtn.leadingAnchor.constraint(equalTo: sidebar.leadingAnchor, constant: 10),
            addBtn.trailingAnchor.constraint(equalTo: sidebar.trailingAnchor, constant: -10),
            addBtn.bottomAnchor.constraint(equalTo: sidebar.bottomAnchor, constant: -8),
            addBtn.heightAnchor.constraint(equalToConstant: 30),

            mainArea.topAnchor.constraint(equalTo: header.bottomAnchor, constant: 8),
            mainArea.leadingAnchor.constraint(equalTo: sidebar.trailingAnchor, constant: 16),
            mainArea.trailingAnchor.constraint(equalTo: root.trailingAnchor, constant: -22),
            mainArea.bottomAnchor.constraint(equalTo: root.bottomAnchor, constant: -22),

            dropZone.topAnchor.constraint(equalTo: mainArea.topAnchor),
            dropZone.leadingAnchor.constraint(equalTo: mainArea.leadingAnchor),
            dropZone.trailingAnchor.constraint(equalTo: mainArea.trailingAnchor),
            dropZone.heightAnchor.constraint(equalToConstant: 168),

            queueStack.topAnchor.constraint(equalTo: dropZone.bottomAnchor, constant: 12),
            queueStack.leadingAnchor.constraint(equalTo: mainArea.leadingAnchor),
            queueStack.trailingAnchor.constraint(equalTo: mainArea.trailingAnchor),

            targetLabel.topAnchor.constraint(equalTo: queueStack.bottomAnchor, constant: 12),
            targetLabel.leadingAnchor.constraint(equalTo: mainArea.leadingAnchor, constant: 2),

            sendButton.centerYAnchor.constraint(equalTo: targetLabel.centerYAnchor),
            sendButton.trailingAnchor.constraint(equalTo: mainArea.trailingAnchor),
            sendButton.widthAnchor.constraint(equalToConstant: 92),

            progress.topAnchor.constraint(equalTo: targetLabel.bottomAnchor, constant: 10),
            progress.leadingAnchor.constraint(equalTo: mainArea.leadingAnchor),
            progress.trailingAnchor.constraint(equalTo: mainArea.trailingAnchor),
            progress.heightAnchor.constraint(equalToConstant: 6),

            progressLabel.topAnchor.constraint(equalTo: progress.bottomAnchor, constant: 4),
            progressLabel.leadingAnchor.constraint(equalTo: mainArea.leadingAnchor),
            progressLabel.trailingAnchor.constraint(equalTo: mainArea.trailingAnchor),

            recvCard.topAnchor.constraint(equalTo: progressLabel.bottomAnchor, constant: 14),
            recvCard.leadingAnchor.constraint(equalTo: mainArea.leadingAnchor),
            recvCard.trailingAnchor.constraint(equalTo: mainArea.trailingAnchor),
            recvCard.bottomAnchor.constraint(equalTo: mainArea.bottomAnchor),

            recvTitle.topAnchor.constraint(equalTo: recvCard.topAnchor, constant: 14),
            recvTitle.leadingAnchor.constraint(equalTo: recvCard.leadingAnchor, constant: 16),

            openDirBtn.trailingAnchor.constraint(equalTo: recvCard.trailingAnchor, constant: -14),
            openDirBtn.centerYAnchor.constraint(equalTo: recvTitle.centerYAnchor),

            autoSwitch.trailingAnchor.constraint(equalTo: openDirBtn.leadingAnchor, constant: -14),
            autoSwitch.centerYAnchor.constraint(equalTo: recvTitle.centerYAnchor),

            fileScroll.topAnchor.constraint(equalTo: recvTitle.bottomAnchor, constant: 8),
            fileScroll.leadingAnchor.constraint(equalTo: recvCard.leadingAnchor, constant: 8),
            fileScroll.trailingAnchor.constraint(equalTo: recvCard.trailingAnchor, constant: -8),
            fileScroll.bottomAnchor.constraint(equalTo: recvCard.bottomAnchor, constant: -8),

            fileClip.leadingAnchor.constraint(equalTo: fileScroll.contentView.leadingAnchor),
            fileClip.trailingAnchor.constraint(equalTo: fileScroll.contentView.trailingAnchor),
            fileClip.topAnchor.constraint(equalTo: fileScroll.contentView.topAnchor),
            fileClip.heightAnchor.constraint(greaterThanOrEqualTo: fileScroll.contentView.heightAnchor),
            fileStack.leadingAnchor.constraint(equalTo: fileClip.leadingAnchor, constant: 8),
            fileStack.trailingAnchor.constraint(equalTo: fileClip.trailingAnchor, constant: -8),
            fileStack.topAnchor.constraint(equalTo: fileClip.topAnchor, constant: 2),
            fileClip.bottomAnchor.constraint(equalTo: fileStack.bottomAnchor, constant: 4),
        ])

        return root
    }

    // MARK: 轮询

    func startPolling() {
        refreshPeers()
        refreshFiles()
        refreshConfig()
        Timer.scheduledTimer(withTimeInterval: 1.5, repeats: true) { _ in self.refreshPeers() }
        Timer.scheduledTimer(withTimeInterval: 2.0, repeats: true) { _ in self.refreshFiles() }
        Timer.scheduledTimer(withTimeInterval: 1.2, repeats: true) { _ in self.checkOffers() }
    }

    var lastOfferID: String?
    var saveDir: String = ""     // 内核当前默认保存目录，接收弹窗里展示/可改

    func refreshPeers() {
        guard let r = core.get("/api/peers", as: PeersResp.self) else { return }
        DispatchQueue.main.async {
            self.selfInfo = r.selfInfo
            self.peers = r.peers
            if let sel = self.selected, !r.peers.contains(where: { $0.id == sel.id }) {
                self.selected = nil
            }
            if self.selected == nil, !r.peers.isEmpty, self.peerRows.isEmpty {
                self.selected = r.peers[0]
            }
            self.selfNameLabel.stringValue = r.selfInfo.name
            self.selfAddrLabel.stringValue = "\(r.selfInfo.ips.first ?? "127.0.0.1"):\(r.selfInfo.port)"
            self.peerCountLabel.stringValue = "\(r.peers.count) 台在线"
            self.renderPeers()
            self.updateSendState()
        }
    }

    func refreshFiles() {
        guard let r = core.get("/api/files", as: FilesResp.self) else { return }
        DispatchQueue.main.async { self.renderFiles(r.files) }
    }

    var settings: SettingsController?

    /// 自检：填一份设置并保存，把落盘结果写到 /tmp/qpset/savecheck.txt
    func selfCheckSettings() {
        openSettings()
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) {
            guard let s = self.settings else { return }
            s.nameField.stringValue = "测试机甲"
            s.portField.stringValue = "8899"
            s.chosenDir = NSTemporaryDirectory() + "qpset/收件"
            s.dirValue.stringValue = s.chosenDir
            s.autoRecv.state = .on
            s.timeoutField.stringValue = "60"
            s.autoDisc.state = .off
            s.multicastField.stringValue = "239.255.77.66:8766"
            s.proxyMode.selectItem(at: 2)
            s.proxyField.stringValue = "socks5://127.0.0.1:1080"
            s.bypassLan.state = .on
            s.proxyModeChanged()
            DispatchQueue.global().asyncAfter(deadline: .now() + 2.5) {
                let txt = (try? String(contentsOfFile: NSTemporaryDirectory() + "qpset/quickpigeon.json", encoding: .utf8)) ?? "NOFILE"
                let cfg = (s.core.getJSON("/api/config") ?? [:])
                let extra = "\n--- /api/config ---\nname=\(cfg["config"] as? [String: Any] ?? [:])"
                try? (txt + extra).write(toFile: NSTemporaryDirectory() + "qpset/savecheck.txt", atomically: true, encoding: .utf8)
                exit(0)
            }
            s.saveSettings()
        }
    }

    @objc func openSettings() {
        if settings == nil {
            settings = SettingsController(core: core, host: self)
        }
        settings?.show()
    }

    func refreshConfig() {
        guard let d = core.get("/api/config", as: [String: AnyDecodable].self) else { return }
        DispatchQueue.main.async {
            self.autoSwitch.state = (d["auto_accept"]?.boolValue ?? false) ? .on : .off
            if let dir = d["dir"]?.stringValue { self.saveDir = dir }
        }
    }

    func checkOffers() {
        guard let r = core.get("/api/offers", as: OffersResp.self), let o = r.offers.first else { return }
        if o.offer_id == lastOfferID { return }
        lastOfferID = o.offer_id
        presentOffer(o, dir: nil)
    }

    /// 展示接收确认。dir 为空表示用内核默认目录；用户选过目录则带上来直接确认。
    func presentOffer(_ o: Offer, dir: String?) {
        DispatchQueue.main.async {
            let alert = NSAlert()
            alert.messageText = "\(o.from_name) 想发送文件"
            let total = o.files.reduce(Int64(0)) { $0 + $1.size }
            let names = o.files.prefix(6).map { "  \($0.name)  ·  \(humanSize($0.size))" }.joined(separator: "\n")
            let more = o.files.count > 6 ? "\n  …等 \(o.files.count) 个文件" : ""
            let where_ = dir ?? (self.saveDir.isEmpty ? "默认下载目录" : self.saveDir)
            alert.informativeText = "\(osLabel(o.from_os)) · \(o.from_ip)\n\(o.files.count) 个文件，共 \(humanSize(total))\n\n\(names)\(more)\n\n保存到：\(where_)"
            alert.addButton(withTitle: "接收")
            alert.addButton(withTitle: "拒绝")
            alert.addButton(withTitle: "更改位置…")
            alert.alertStyle = .informational

            switch alert.runModal() {
            case .alertFirstButtonReturn:
                self.decide(o, accept: true, dir: dir)
            case .alertThirdButtonReturn:
                self.pickSaveDir { picked in
                    self.presentOffer(o, dir: picked)
                }
            default:
                self.decide(o, accept: false, dir: nil)
            }
        }
    }

    /// 选一个保存目录；取消则回调 nil，回到原确认框
    func pickSaveDir(_ done: @escaping (String?) -> Void) {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.canCreateDirectories = true
        panel.allowsMultipleSelection = false
        panel.prompt = "保存到这里"
        panel.message = "选择接收文件的保存位置"
        if !saveDir.isEmpty { panel.directoryURL = URL(fileURLWithPath: saveDir) }
        panel.begin { r in
            done(r == .OK ? panel.url?.path : nil)
        }
    }

    func decide(_ o: Offer, accept: Bool, dir: String?) {
        var body: [String: Any] = ["offer_id": o.offer_id, "action": accept ? "accept" : "reject"]
        if let d = dir, !d.isEmpty { body["dir"] = d }
        DispatchQueue.global().async {
            _ = self.core.postJSON("/api/decision", body)
            self.lastOfferID = nil
        }
    }

    // MARK: 渲染

    func renderPeers() {
        peerStack.arrangedSubviews.forEach { $0.removeFromSuperview() }
        peerRows.removeAll()

        if peers.isEmpty {
            let empty = label("正在搜索局域网设备…\n请确保其他设备上也打开了快鸽", size: 12.5, color: C.muted2)
            empty.maximumNumberOfLines = 2
            empty.alignment = .center
            empty.translatesAutoresizingMaskIntoConstraints = false
            let wrap = NSView()
            wrap.translatesAutoresizingMaskIntoConstraints = false
            wrap.addSubview(empty)
            NSLayoutConstraint.activate([
                wrap.widthAnchor.constraint(equalToConstant: 256),
                wrap.heightAnchor.constraint(equalToConstant: 72),
                empty.centerXAnchor.constraint(equalTo: wrap.centerXAnchor),
                empty.centerYAnchor.constraint(equalTo: wrap.centerYAnchor),
                empty.widthAnchor.constraint(equalToConstant: 210),
            ])
            peerStack.addArrangedSubview(wrap)
            return
        }

        for p in peers {
            let row = PeerRow(peer: p, selected: selected?.id == p.id)
            row.onClick = { [weak self] in
                guard let self = self else { return }
                self.selected = (self.selected?.id == p.id) ? nil : p
                self.renderPeers()
                self.updateSendState()
            }
            peerRows[p.id] = row
            row.translatesAutoresizingMaskIntoConstraints = false
            peerStack.addArrangedSubview(row)
            row.widthAnchor.constraint(equalToConstant: 264).isActive = true
            row.heightAnchor.constraint(equalToConstant: 52).isActive = true
        }
    }

    func renderFiles(_ files: [FileRec]) {
        fileStack.arrangedSubviews.forEach { $0.removeFromSuperview() }
        if files.isEmpty {
            let empty = label("还没有收到文件", size: 12.5, color: C.muted2)
            empty.alignment = .center
            empty.translatesAutoresizingMaskIntoConstraints = false
            let wrap = NSView()
            wrap.translatesAutoresizingMaskIntoConstraints = false
            wrap.addSubview(empty)
            NSLayoutConstraint.activate([
                wrap.heightAnchor.constraint(equalToConstant: 56),
                empty.centerXAnchor.constraint(equalTo: wrap.centerXAnchor),
                empty.centerYAnchor.constraint(equalTo: wrap.centerYAnchor),
            ])
            fileStack.addArrangedSubview(wrap)
            wrap.widthAnchor.constraint(equalTo: fileStack.widthAnchor).isActive = true
            return
        }
        for f in files {
            let row = FileRow(rec: f)
            row.onOpen = { [weak self] in
                DispatchQueue.global().async {
                    _ = self?.core.postJSON("/api/reveal", ["name": f.name])
                }
            }
            row.translatesAutoresizingMaskIntoConstraints = false
            fileStack.addArrangedSubview(row)
            row.widthAnchor.constraint(equalTo: fileStack.widthAnchor).isActive = true
            row.heightAnchor.constraint(equalToConstant: 46).isActive = true
        }
    }

    func renderQueue() {
        queueStack.arrangedSubviews.forEach { $0.removeFromSuperview() }
        guard !queue.isEmpty else {
            dropZone.subtitle = "或点击选择文件 · 支持多选与文件夹"
            return
        }
        dropZone.subtitle = "已选 \(queue.count) 个文件，共 \(humanSize(queue.reduce(Int64(0)) { $0 + $1.size }))"

        // 按来源分组：拖入的目录折叠成一行，只显示最外层目录名
        var order: [String] = []
        var groups: [String: [SendItem]] = [:]
        for it in queue {
            let key = it.root != nil ? "D:" + it.root! : "F:" + it.url.path
            if groups[key] == nil { groups[key] = []; order.append(key) }
            groups[key]!.append(it)
        }

        for key in order {
            let items = groups[key]!
            let folder = items[0].root != nil
            let title = folder ? items[0].root! : items[0].rel
            let gsize = items.reduce(Int64(0)) { $0 + $1.size }
            let meta = folder ? "\(items.count) 个文件 · \(humanSize(gsize))" : humanSize(gsize)
            let group = items
            let row = QueueRow(title: title, meta: meta, isFolder: folder)
            row.onRemove = { [weak self] in
                guard let self = self else { return }
                self.queue.removeAll { q in group.contains { $0.url == q.url && $0.rel == q.rel } }
                self.renderQueue()
                self.updateSendState()
            }
            row.translatesAutoresizingMaskIntoConstraints = false
            queueStack.addArrangedSubview(row)
            row.widthAnchor.constraint(equalTo: queueStack.widthAnchor).isActive = true
            row.heightAnchor.constraint(equalToConstant: 40).isActive = true
        }
        updateSendState()
    }

    func fileSize(_ u: URL) -> Int64 {
        let v = try? u.resourceValues(forKeys: [.fileSizeKey])
        return Int64(v?.fileSize ?? 0)
    }

    func updateSendState() {
        sendButton.isEnabled = selected != nil && !queue.isEmpty && !sending
        if let s = selected {
            targetLabel.stringValue = "发送给 \(s.name) · \(s.ip)"
            targetLabel.textColor = C.text
        } else {
            targetLabel.stringValue = queue.isEmpty ? "先选择左侧设备，再拖入文件" : "请选择接收设备"
            targetLabel.textColor = C.muted
        }
    }

    // MARK: 交互

    /// 拖入文件或整个文件夹：文件夹会递归展开，并保留原有目录结构
    func enqueue(_ urls: [URL]) {
        for u in urls {
            var isDir: ObjCBool = false
            if FileManager.default.fileExists(atPath: u.path, isDirectory: &isDir), isDir.boolValue {
                // 用父目录作基准，保证 /tmp 与 /private/tmp 这类符号链接差异也能得到正确相对路径
                let parent = u.deletingLastPathComponent().path
                let parentReal = u.deletingLastPathComponent().resolvingSymlinksInPath().path
                if let e = FileManager.default.enumerator(at: u, includingPropertiesForKeys: [.isRegularFileKey, .fileSizeKey]) {
                    for case let f as URL in e {
                        let v = try? f.resourceValues(forKeys: [.isRegularFileKey, .fileSizeKey])
                        guard v?.isRegularFile == true else { continue }
                        var rel = f.path
                        if let cut = rel.range(of: parent + "/", options: .anchored) {
                            rel = String(rel[cut.upperBound...])
                        } else if let cut = rel.range(of: parentReal + "/", options: .anchored) {
                            rel = String(rel[cut.upperBound...])
                        } else if let r = rel.range(of: u.lastPathComponent + "/") {
                            rel = String(rel[r.lowerBound...])
                        } else {
                            rel = u.lastPathComponent + "/" + f.lastPathComponent
                        }
                        queue.append(SendItem(url: f, rel: rel, size: Int64(v?.fileSize ?? 0), root: u.lastPathComponent))
                    }
                }
            } else {
                let sz = Int64((try? u.resourceValues(forKeys: [.fileSizeKey]))?.fileSize ?? 0)
                queue.append(SendItem(url: u, rel: u.lastPathComponent, size: sz))
            }
        }
        renderQueue()
    }

    @objc func handleSend() {
        guard let peer = selected, !queue.isEmpty, !sending else { return }
        guard let me = selfInfo else { return }
        sending = true
        updateSendState()
        progress.isHidden = false
        progress.doubleValue = 0
        progressLabel.stringValue = "正在请求对方接收…"

        let files = queue
        let total = max(1, files.reduce(Int64(0)) { $0 + $1.size })

        DispatchQueue.global().async {
            let info = files.map { ($0.rel, $0.size) }
            guard let offer = self.core.requestOffer(to: peer, files: info, selfName: me.name, selfID: me.id, selfOS: me.os) else {
                DispatchQueue.main.async { self.finishSend(error: "无法连接对方设备") }
                return
            }
            let status = offer["status"] as? String ?? ""
            guard status == "accepted", let oid = offer["offer_id"] as? String else {
                let msg = status == "rejected" ? "对方拒绝接收" : (status == "expired" ? "等待确认超时" : "对方未接受")
                DispatchQueue.main.async { self.finishSend(error: msg) }
                return
            }

            // 对方是否为新版内核（支持目录结构与断点续传），老版本走 multipart 兼容上传
            let modern = Core.supportsResume(offer)
            // 对方已经收过的部分，从断点继续
            let resume = Core.resumeMap(from: offer)
            var done: Int64 = 0
            var skipped = 0
            for f in files {
                let size = f.size
                let start = min(resume[f.rel] ?? 0, size)
                if size > 0 && start >= size {
                    done += size
                    skipped += 1
                    continue
                }
                let ok = self.core.upload(to: peer, file: f.url, rel: f.rel, offset: start, offerID: oid,
                                          selfName: me.name, legacy: !modern) { p in
                    let overall = (Double(done) + p * Double(size - start)) / Double(total)
                    DispatchQueue.main.async {
                        self.progress.doubleValue = overall
                        let tip = start > 0 ? "续传" : "正在发送"
                        self.progressLabel.stringValue = "\(tip) \((f.rel as NSString).lastPathComponent) · \(Int(overall * 100))%"
                    }
                }
                if !ok {
                    DispatchQueue.main.async { self.finishSend(error: "传输中断：\((f.rel as NSString).lastPathComponent)，重新发送可续传") }
                    return
                }
                done += size
            }

            DispatchQueue.main.async {
                self.progress.doubleValue = 1
                self.progressLabel.stringValue = "发送完成 · \(files.count) 个文件" + (skipped > 0 ? "（\(skipped) 个之前已收到）" : "")
                self.queue.removeAll()
                self.renderQueue()
                self.finishSend(error: nil)
            }
        }
    }

    func finishSend(error: String?) {
        sending = false
        updateSendState()
        if let e = error {
            progressLabel.stringValue = e
            progressLabel.textColor = C.danger
        } else {
            progressLabel.textColor = C.ok
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.5) {
            self.progress.isHidden = true
            self.progressLabel.stringValue = ""
            self.progressLabel.textColor = C.muted
        }
    }

    @objc func toggleAuto() {
        let on = autoSwitch.state == .on
        DispatchQueue.global().async {
            _ = self.core.postJSON("/api/config", ["auto_accept": on])
        }
    }

    @objc func openSaveDir() {
        DispatchQueue.global().async { _ = self.core.postJSON("/api/reveal", [:]) }
    }

    @objc func handleQuit() {
        core.shutdown()
        NSApp.terminate(nil)
    }

    @objc func renameSelf() {
        let alert = NSAlert()
        alert.messageText = "修改本机名称"
        alert.informativeText = "同一局域网内的设备会看到这个名称"
        let input = NSTextField(frame: NSRect(x: 0, y: 0, width: 260, height: 24))
        input.stringValue = selfInfo?.name ?? ""
        alert.accessoryView = input
        alert.addButton(withTitle: "保存")
        alert.addButton(withTitle: "取消")
        if alert.runModal() == .alertFirstButtonReturn {
            let v = input.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
            if !v.isEmpty {
                DispatchQueue.global().async {
                    _ = self.core.postJSON("/api/name", ["name": v])
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { self.refreshPeers() }
                }
            }
        }
    }

    @objc func handleAddPeer() {
        let alert = NSAlert()
        alert.messageText = "手动添加设备"
        alert.informativeText = "设备发现被网络策略屏蔽时，可输入对方地址直连"
        let input = NSTextField(frame: NSRect(x: 0, y: 0, width: 260, height: 24))
        input.placeholderString = "例如 192.168.1.10:8778"
        alert.accessoryView = input
        alert.addButton(withTitle: "连接")
        alert.addButton(withTitle: "取消")
        if alert.runModal() == .alertFirstButtonReturn {
            let v = input.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !v.isEmpty else { return }
            DispatchQueue.global().async {
                let r = self.core.postJSON("/api/addpeer", ["addr": v])
                DispatchQueue.main.async {
                    if let ok = r?["ok"] as? Bool, ok {
                        self.refreshPeers()
                    } else {
                        let err = NSAlert()
                        err.messageText = "连接失败"
                        err.informativeText = (r?["error"] as? String) ?? "无法连接到该地址"
                        err.runModal()
                    }
                }
            }
        }
    }
}

// MARK: - 待发送项

struct SendItem {
    let url: URL    // 绝对路径
    let rel: String // 发送时使用的相对路径（保留目录结构）
    let size: Int64
    var root: String? = nil  // 来自拖入的顶层目录名，队列里折叠成一行；单文件为 nil
}

// MARK: - 设备行

final class PeerRow: NSView {
    let peer: Peer
    var selected: Bool
    var onClick: (() -> Void)?

    init(peer: Peer, selected: Bool) {
        self.peer = peer
        self.selected = selected
        super.init(frame: .zero)
        wantsLayer = true
        layer?.cornerRadius = 10
        layer?.backgroundColor = (selected ? C.accent.withAlphaComponent(0.16) : NSColor.clear).cgColor
        if selected {
            layer?.borderWidth = 1
            layer?.borderColor = C.accent.withAlphaComponent(0.45).cgColor
        }

        let avatar = RoundView()
        avatar.fill = hashColor(peer.id)
        avatar.radius = 9
        avatar.border = nil
        avatar.translatesAutoresizingMaskIntoConstraints = false

        let initial = label(String(peer.name.prefix(1)).uppercased(), size: 14, weight: .semibold, color: .white)
        initial.alignment = .center
        initial.translatesAutoresizingMaskIntoConstraints = false
        avatar.addSubview(initial)

        let name = label(peer.name, size: 13, weight: .medium)
        name.translatesAutoresizingMaskIntoConstraints = false
        let meta = label("\(osLabel(peer.os)) · \(peer.ip)", size: 11.5, color: C.muted2)
        meta.translatesAutoresizingMaskIntoConstraints = false

        addSubview(avatar)
        addSubview(name)
        addSubview(meta)

        NSLayoutConstraint.activate([
            avatar.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 8),
            avatar.centerYAnchor.constraint(equalTo: centerYAnchor),
            avatar.widthAnchor.constraint(equalToConstant: 34),
            avatar.heightAnchor.constraint(equalToConstant: 34),
            initial.centerXAnchor.constraint(equalTo: avatar.centerXAnchor),
            initial.centerYAnchor.constraint(equalTo: avatar.centerYAnchor),

            name.leadingAnchor.constraint(equalTo: avatar.trailingAnchor, constant: 10),
            name.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
            name.topAnchor.constraint(equalTo: centerYAnchor, constant: -16),
            meta.leadingAnchor.constraint(equalTo: name.leadingAnchor),
            meta.trailingAnchor.constraint(equalTo: name.trailingAnchor),
            meta.topAnchor.constraint(equalTo: name.bottomAnchor, constant: 1),
        ])
    }

    required init?(coder: NSCoder) { fatalError() }

    /// 子视图是 NSTextField，会吞掉鼠标事件，这里统一由本行接管点击
    override func hitTest(_ point: NSPoint) -> NSView? {
        let p = convert(point, from: superview)
        return bounds.contains(p) ? self : nil
    }

    override func mouseDown(with event: NSEvent) {
        onClick?()
    }
    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        addTrackingArea(NSTrackingArea(rect: bounds, options: [.mouseEnteredAndExited, .activeInKeyWindow], owner: self, userInfo: nil))
    }
    override func mouseEntered(with event: NSEvent) {
        if !selected { layer?.backgroundColor = C.panel2.cgColor }
    }
    override func mouseExited(with event: NSEvent) {
        if !selected { layer?.backgroundColor = NSColor.clear.cgColor }
    }
}

// MARK: - 队列行

final class QueueRow: NSView {
    var onRemove: (() -> Void)?

    init(title: String, meta: String, isFolder: Bool) {
        super.init(frame: .zero)
        wantsLayer = true
        layer?.cornerRadius = 9
        layer?.backgroundColor = C.panel.cgColor
        layer?.borderWidth = 1
        layer?.borderColor = C.line.cgColor

        let icon = NSImageView()
        icon.image = NSImage(systemSymbolName: isFolder ? "folder.fill" : "doc.fill", accessibilityDescription: nil)
        icon.contentTintColor = isFolder ? C.accent : C.muted
        icon.translatesAutoresizingMaskIntoConstraints = false

        let name = label(title, size: 12.5)
        name.translatesAutoresizingMaskIntoConstraints = false

        let size = label(meta, size: 11.5, color: C.muted2)
        size.translatesAutoresizingMaskIntoConstraints = false

        let x = NSButton(title: "✕", target: self, action: #selector(remove))
        x.isBordered = false
        x.contentTintColor = C.muted2
        x.font = NSFont.systemFont(ofSize: 11)
        x.translatesAutoresizingMaskIntoConstraints = false

        [icon, name, size, x].forEach { addSubview($0) }
        NSLayoutConstraint.activate([
            icon.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 10),
            icon.centerYAnchor.constraint(equalTo: centerYAnchor),
            icon.widthAnchor.constraint(equalToConstant: 14),
            name.leadingAnchor.constraint(equalTo: icon.trailingAnchor, constant: 8),
            name.centerYAnchor.constraint(equalTo: centerYAnchor),
            name.trailingAnchor.constraint(lessThanOrEqualTo: size.leadingAnchor, constant: -8),
            size.trailingAnchor.constraint(equalTo: x.leadingAnchor, constant: -8),
            size.centerYAnchor.constraint(equalTo: centerYAnchor),
            x.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
            x.centerYAnchor.constraint(equalTo: centerYAnchor),
            x.widthAnchor.constraint(equalToConstant: 18),
        ])
    }

    required init?(coder: NSCoder) { fatalError() }
    @objc func remove() { onRemove?() }
}

// MARK: - 文件行

final class FileRow: NSView {
    var onOpen: (() -> Void)?

    init(rec: FileRec) {
        super.init(frame: .zero)
        wantsLayer = true
        layer?.cornerRadius = 8

        let icon = NSImageView()
        icon.image = NSImage(systemSymbolName: "doc.fill", accessibilityDescription: nil)
        icon.contentTintColor = C.muted
        icon.translatesAutoresizingMaskIntoConstraints = false

        let name = label(rec.name, size: 12.5)
        name.translatesAutoresizingMaskIntoConstraints = false

        let meta = label("\(humanSize(rec.size)) · 来自 \(rec.from) · \(timeAgo(rec.time))", size: 11.5, color: C.muted2)
        meta.translatesAutoresizingMaskIntoConstraints = false

        let btn = NSButton(title: "在文件夹中显示", target: self, action: #selector(reveal))
        btn.isBordered = false
        btn.font = NSFont.systemFont(ofSize: 11.5)
        btn.contentTintColor = C.muted
        btn.translatesAutoresizingMaskIntoConstraints = false

        [icon, name, meta, btn].forEach { addSubview($0) }
        NSLayoutConstraint.activate([
            icon.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 8),
            icon.centerYAnchor.constraint(equalTo: centerYAnchor),
            icon.widthAnchor.constraint(equalToConstant: 14),
            name.leadingAnchor.constraint(equalTo: icon.trailingAnchor, constant: 8),
            name.topAnchor.constraint(equalTo: centerYAnchor, constant: -15),
            name.trailingAnchor.constraint(lessThanOrEqualTo: btn.leadingAnchor, constant: -10),
            meta.leadingAnchor.constraint(equalTo: name.leadingAnchor),
            meta.topAnchor.constraint(equalTo: name.bottomAnchor, constant: 1),
            meta.trailingAnchor.constraint(lessThanOrEqualTo: btn.leadingAnchor, constant: -10),
            btn.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
            btn.centerYAnchor.constraint(equalTo: centerYAnchor),
        ])
    }

    required init?(coder: NSCoder) { fatalError() }
    @objc func reveal() { onOpen?() }
}

// MARK: - 拖拽区

final class DropZone: NSView {
    var onFiles: (([URL]) -> Void)?
    var subtitle: String = "或点击选择文件 · 支持多选与文件夹" {
        didSet { subtitleLabel.stringValue = subtitle }
    }

    private let title = label("拖拽文件到这里", size: 14.5, weight: .medium)
    private let subtitleLabel = label("或点击选择文件 · 支持多选与文件夹", size: 12.5, color: C.muted)
    private var highlighted = false

    override init(frame: NSRect) {
        super.init(frame: frame)
        wantsLayer = true
        layer?.cornerRadius = 14
        layer?.borderWidth = 1.5
        layer?.borderColor = C.line.cgColor
        layer?.backgroundColor = C.panel.cgColor

        let icon = NSImageView()
        icon.image = NSImage(systemSymbolName: "arrow.up.doc", accessibilityDescription: nil)
        icon.contentTintColor = C.accent
        icon.imageScaling = .scaleProportionallyDown
        icon.translatesAutoresizingMaskIntoConstraints = false

        title.translatesAutoresizingMaskIntoConstraints = false
        subtitleLabel.translatesAutoresizingMaskIntoConstraints = false

        [icon, title, subtitleLabel].forEach { addSubview($0) }
        NSLayoutConstraint.activate([
            icon.centerXAnchor.constraint(equalTo: centerXAnchor),
            icon.topAnchor.constraint(equalTo: topAnchor, constant: 40),
            icon.widthAnchor.constraint(equalToConstant: 30),
            icon.heightAnchor.constraint(equalToConstant: 30),
            title.centerXAnchor.constraint(equalTo: centerXAnchor),
            title.topAnchor.constraint(equalTo: icon.bottomAnchor, constant: 10),
            subtitleLabel.centerXAnchor.constraint(equalTo: centerXAnchor),
            subtitleLabel.topAnchor.constraint(equalTo: title.bottomAnchor, constant: 4),
        ])

        registerForDraggedTypes([.fileURL])
    }

    required init?(coder: NSCoder) { fatalError() }

    override func mouseDown(with event: NSEvent) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = true
        panel.canChooseDirectories = true
        panel.canChooseFiles = true
        if panel.runModal() == .OK {
            onFiles?(panel.urls)
        }
    }

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation {
        highlighted = true
        layer?.borderColor = C.accent.cgColor
        layer?.backgroundColor = C.accent.withAlphaComponent(0.08).cgColor
        return .copy
    }

    override func draggingExited(_ sender: NSDraggingInfo?) {
        highlighted = false
        layer?.borderColor = C.line.cgColor
        layer?.backgroundColor = C.panel.cgColor
    }

    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        draggingExited(sender)
        guard let items = sender.draggingPasteboard.readObjects(forClasses: [NSURL.self], options: nil) as? [URL] else {
            return false
        }
        onFiles?(items)
        return true
    }
}

// MARK: - 兜底解码

struct AnyDecodable: Decodable {
    let value: Any?
    var boolValue: Bool? { value as? Bool }
    var stringValue: String? { value as? String }
    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if let b = try? c.decode(Bool.self) { value = b }
        else if let i = try? c.decode(Int.self) { value = i }
        else if let s = try? c.decode(String.self) { value = s }
        else { value = nil }
    }
}

// MARK: - 单实例

/// 用文件锁保证同一台机器只运行一个界面进程，
/// 重复双击时把已有窗口带到前台。
func acquireSingleInstance() -> Bool {
    let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        .appendingPathComponent("QuickPigeon")
    try? FileManager.default.createDirectory(at: base, withIntermediateDirectories: true)
    let lockPath = base.appendingPathComponent("app.lock").path
    let fd = open(lockPath, O_CREAT | O_RDWR, 0o644)
    if fd < 0 { return true }  // 拿不到锁文件就放行，不阻挡使用
    if flock(fd, LOCK_EX | LOCK_NB) == 0 {
        return true  // 锁保留到进程结束
    }
    // 已有实例：尝试激活它
    if let bid = Bundle.main.bundleIdentifier {
        let others = NSRunningApplication.runningApplications(withBundleIdentifier: bid)
        for a in others { a.activate(options: [.activateAllWindows]) }
    }
    return false
}

// MARK: - 设置窗口

final class SettingsController: NSObject {
    let core: Core
    weak var host: MainController?
    var window: NSWindow!

    let nameField = NSTextField()
    let portField = NSTextField()
    let dirValue = NSTextField(labelWithString: "")
    let autoRecv = NSButton(checkboxWithTitle: "自动接收，不再每次确认", target: nil, action: nil)
    let timeoutField = NSTextField()
    let autoDisc = NSButton(checkboxWithTitle: "自动发现局域网设备（关闭后只能手动添加）", target: nil, action: nil)
    let multicastField = NSTextField()
    let proxyMode = NSPopUpButton(frame: .zero, pullsDown: false)
    let proxyField = NSTextField()
    let bypassLan = NSButton(checkboxWithTitle: "局域网内地址始终直连（推荐）", target: nil, action: nil)
    private let pathValue = NSTextField(labelWithString: "")
    var chosenDir = ""
    private let proxyModes = ["none", "system", "custom"]

    init(core: Core, host: MainController) {
        self.core = core
        self.host = host
        super.init()
        buildWindow()
    }

    private func buildWindow() {
        let w: CGFloat = 620
        let h: CGFloat = 666
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: w, height: h),
                          styleMask: [.titled, .closable], backing: .buffered, defer: false)
        window.title = "快鸽 · 设置"
        window.appearance = NSAppearance(named: .darkAqua)
        window.backgroundColor = C.bg
        window.isReleasedWhenClosed = false
        let root = FlippedView()
        root.wantsLayer = true
        root.layer?.backgroundColor = C.bg.cgColor
        window.contentView = root

        func text(_ str: String, _ size: CGFloat, _ color: NSColor) -> NSTextField {
            let t = NSTextField(labelWithString: str)
            t.font = NSFont.systemFont(ofSize: size)
            t.textColor = color
            return t
        }
        func put(_ v: NSView, _ x: CGFloat, _ y: CGFloat, _ ww: CGFloat, _ hh: CGFloat) {
            v.frame = NSRect(x: x, y: y, width: ww, height: hh)
            root.addSubview(v)
        }
        func styleField(_ f: NSTextField) {
            f.font = NSFont.systemFont(ofSize: 12.5)
            f.textColor = C.text
            f.backgroundColor = C.panel2
            f.drawsBackground = true
            f.isBordered = true
            f.bezelStyle = .roundedBezel
            f.focusRingType = .none
        }
        func section(_ title: String, _ y: CGFloat) {
            put(text(title, 11.5, C.muted2), 24, y, 400, 16)
            let line = NSView()
            line.wantsLayer = true
            line.layer?.backgroundColor = C.line.cgColor
            put(line, 24, y + 19, w - 48, 1)
        }
        func check(_ b: NSButton) {
            b.font = NSFont.systemFont(ofSize: 12)
            b.contentTintColor = C.muted
        }

        let head = text("设置", 17, C.text)
        head.font = NSFont.systemFont(ofSize: 17, weight: .semibold)
        put(head, 24, 18, 300, 24)

        pathValue.font = NSFont.systemFont(ofSize: 11.5)
        pathValue.textColor = C.muted2
        pathValue.lineBreakMode = .byTruncatingMiddle
        put(pathValue, 24, 50, w - 48, 16)

        section("基本", 82)
        put(text("机器名称", 12.5, C.muted), 24, 116, 96, 20)
        styleField(nameField)
        nameField.placeholderString = "其他设备看到的名字"
        put(nameField, 128, 114, 300, 24)

        put(text("监听端口", 12.5, C.muted), 24, 152, 96, 20)
        styleField(portField)
        put(portField, 128, 150, 90, 24)
        put(text("1024–65535，改动后下次启动生效", 11.5, C.muted2), 226, 153, 330, 18)

        section("接收", 190)
        put(text("接收目录", 12.5, C.muted), 24, 220, 96, 20)
        dirValue.font = NSFont.systemFont(ofSize: 12)
        dirValue.textColor = C.text
        dirValue.lineBreakMode = .byTruncatingMiddle
        put(dirValue, 128, 222, 330, 18)
        let pickBtn = NSButton(title: "选择…", target: self, action: #selector(pickDir))
        pickBtn.bezelStyle = .rounded
        pickBtn.controlSize = .small
        pickBtn.font = NSFont.systemFont(ofSize: 11.5)
        put(pickBtn, 466, 216, 76, 26)

        check(autoRecv)
        put(autoRecv, 128, 254, 400, 22)

        put(text("确认超时", 12.5, C.muted), 24, 290, 96, 20)
        styleField(timeoutField)
        put(timeoutField, 128, 288, 70, 24)
        put(text("秒，超时未回应视为拒绝", 11.5, C.muted2), 206, 291, 300, 18)

        section("发现", 328)
        check(autoDisc)
        put(autoDisc, 128, 356, 440, 22)
        put(text("组播地址", 12.5, C.muted), 24, 392, 96, 20)
        styleField(multicastField)
        put(multicastField, 128, 390, 190, 24)
        put(text("主机:端口，默认 239.255.77.77:8777", 11.5, C.muted2), 326, 393, 320, 18)

        section("网络代理", 430)
        put(text("代理模式", 12.5, C.muted), 24, 462, 96, 20)
        proxyMode.addItems(withTitles: ["不使用代理", "跟随系统", "自定义"])
        proxyMode.font = NSFont.systemFont(ofSize: 12)
        proxyMode.target = self
        proxyMode.action = #selector(proxyModeChanged)
        put(proxyMode, 128, 458, 150, 26)

        put(text("代理地址", 12.5, C.muted), 24, 496, 96, 20)
        styleField(proxyField)
        proxyField.placeholderString = "http://127.0.0.1:7890"
        put(proxyField, 128, 494, 320, 24)
        put(text("支持 http / https / socks5 / socks5h", 11.5, C.muted2), 128, 522, 320, 18)

        check(bypassLan)
        put(bypassLan, 128, 546, 420, 22)

        let note = text("设备发现走 UDP 组播，不受代理影响；代理只作用于发送方向。\n同网段、回环与 .local 主机名始终直连。", 11, C.muted2)
        note.maximumNumberOfLines = 2
        put(note, 128, 572, 460, 34)

        let saveBtn = NSButton(title: "保存", target: self, action: #selector(saveSettings))
        saveBtn.bezelStyle = .rounded
        saveBtn.keyEquivalent = "\r"
        put(saveBtn, w - 112, 616, 88, 30)

        let cancelBtn = NSButton(title: "取消", target: self, action: #selector(closeWindow))
        cancelBtn.bezelStyle = .rounded
        cancelBtn.keyEquivalent = "\u{1b}"
        put(cancelBtn, w - 208, 616, 88, 30)
    }

    func show() {
        load()
        window.center()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    @objc func closeWindow() { window.orderOut(nil) }

    func load() {
        guard let r = core.getJSON("/api/config") else { return }
        let cfg = r["config"] as? [String: Any] ?? [:]
        let eff = r["effective"] as? [String: Any] ?? [:]
        nameField.stringValue = (cfg["name"] as? String) ?? (eff["name"] as? String) ?? ""
        let port = (cfg["port"] as? NSNumber)?.intValue ?? 0
        portField.stringValue = port > 0 ? "\(port)" : ""
        chosenDir = cfg["save_dir"] as? String ?? ""
        dirValue.stringValue = chosenDir.isEmpty ? "（默认下载目录）" : chosenDir
        autoRecv.state = ((cfg["auto_accept"] as? NSNumber)?.boolValue ?? false) ? .on : .off
        timeoutField.stringValue = "\((cfg["ask_timeout"] as? NSNumber)?.intValue ?? 120)"
        autoDisc.state = ((cfg["auto_discover"] as? NSNumber)?.boolValue ?? true) ? .on : .off
        multicastField.stringValue = cfg["multicast_addr"] as? String ?? "239.255.77.77:8777"
        let p = cfg["proxy"] as? [String: Any] ?? [:]
        let mode = p["mode"] as? String ?? "none"
        proxyMode.selectItem(at: proxyModes.firstIndex(of: mode) ?? 0)
        proxyField.stringValue = p["url"] as? String ?? ""
        bypassLan.state = ((p["bypass_lan"] as? NSNumber)?.boolValue ?? true) ? .on : .off
        let src = r["config_source"] as? String ?? "default"
        let path = r["config_path"] as? String ?? ""
        pathValue.stringValue = src == "file" ? "配置文件：\(path)" : "配置文件：\(path)（尚未创建，保存后生成）"
        proxyModeChanged()
    }

    @objc func proxyModeChanged() {
        let i = max(0, proxyMode.indexOfSelectedItem)
        proxyField.isEnabled = proxyModes[min(i, proxyModes.count - 1)] == "custom"
    }

    @objc func pickDir() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.canCreateDirectories = true
        panel.allowsMultipleSelection = false
        panel.prompt = "选择"
        if !chosenDir.isEmpty { panel.directoryURL = URL(fileURLWithPath: chosenDir) }
        if panel.runModal() == .OK, let u = panel.url {
            chosenDir = u.path
            dirValue.stringValue = chosenDir
        }
    }

    @objc func saveSettings() {
        let oldPort = (core.getJSON("/api/config")?["port"] as? NSNumber)?.intValue ?? 0
        var port = Int(portField.stringValue.trimmingCharacters(in: .whitespaces)) ?? 0
        if port == 0 { port = oldPort > 0 ? oldPort : 8778 }
        if port < 1024 || port > 65535 {
            alert("端口需要在 1024–65535 之间")
            return
        }
        var timeout = Int(timeoutField.stringValue.trimmingCharacters(in: .whitespaces)) ?? 0
        if timeout <= 0 { timeout = 120 }
        if timeout > 3600 { timeout = 3600 }
        let modeIdx = min(max(0, proxyMode.indexOfSelectedItem), proxyModes.count - 1)
        let body: [String: Any] = [
            "config": [
                "name": nameField.stringValue.trimmingCharacters(in: .whitespaces),
                "port": port,
                "save_dir": chosenDir,
                "auto_accept": autoRecv.state == .on,
                "ask_timeout": timeout,
                "auto_discover": autoDisc.state == .on,
                "multicast_addr": multicastField.stringValue.trimmingCharacters(in: .whitespaces),
                "proxy": [
                    "mode": proxyModes[modeIdx],
                    "url": proxyField.stringValue.trimmingCharacters(in: .whitespaces),
                    "bypass_lan": bypassLan.state == .on
                ]
            ],
            "save": true
        ]
        guard let res = core.postJSON("/api/config", body) else {
            alert("保存失败：内核没有响应")
            return
        }
        if let err = res["error"] as? String {
            alert("保存失败：\(err)")
            return
        }
        host?.refreshConfig()
        window.orderOut(nil)
        if port != oldPort {
            alert("已保存。端口改为 \(port)，重启快鸽后生效。")
        }
    }

    private func alert(_ msg: String) {
        let a = NSAlert()
        a.messageText = "快鸽设置"
        a.informativeText = msg
        a.addButton(withTitle: "好")
        a.runModal()
    }
}

// MARK: - 入口

if !acquireSingleInstance() {
    print("快鸽已在运行")
    exit(0)
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
