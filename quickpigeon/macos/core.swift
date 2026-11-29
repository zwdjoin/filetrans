// 快鸽 · 内核通信层
// 与同目录下的 qp-core（Go 实现）通过本地 HTTP 通信

import Foundation

// MARK: - 模型

struct Peer: Codable {
    let id: String
    let name: String
    let ip: String
    let port: Int
    let os: String
    let manual: Bool?
}

struct SelfInfo: Codable {
    let id: String
    let name: String
    let port: Int
    let os: String
    let ips: [String]
}

struct PeersResp: Codable {
    let ok: Bool
    let peers: [Peer]
    let selfInfo: SelfInfo

    enum CodingKeys: String, CodingKey {
        case ok, peers
        case selfInfo = "self"
    }
}

struct FileRec: Codable {
    let id: String
    let name: String
    let from: String
    let ip: String
    let size: Int64
    let time: Int64
}

struct FilesResp: Codable {
    let ok: Bool
    let files: [FileRec]
}

struct OfferFile: Codable {
    let name: String
    let size: Int64
}

struct Offer: Codable {
    let offer_id: String
    let from_name: String
    let from_os: String
    let from_ip: String
    let files: [OfferFile]
}

struct OffersResp: Codable {
    let ok: Bool
    let offers: [Offer]
}

// MARK: - 内核管理

final class Core {
    private(set) var port: Int = 0
    private var process: Process?

    /// 界面专用的实例文件，与命令行内核的 instance.json 分开，避免互相覆盖
    static func instanceFile() -> URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        return base.appendingPathComponent("QuickPigeon/app.json")
    }

    /// 复用在跑的内核，或启动一个新的
    func boot(displayName: String) -> Bool {
        if let p = Self.runningPort() {
            port = p
            NSLog("复用已运行的内核，端口 %d", p)
            return true
        }

        guard let exe = Bundle.main.path(forResource: "qp-core", ofType: nil) else {
            NSLog("找不到内核 qp-core")
            return false
        }

        // 清掉上次可能残留的记录，避免误连到已退出的内核
        try? FileManager.default.removeItem(at: Self.instanceFile())

        let p = Process()
        p.executableURL = URL(fileURLWithPath: exe)
        p.arguments = [
            "-port", "8778",
            "-no-open",
            "-parent-pid", "\(ProcessInfo.processInfo.processIdentifier)",
            "-name", displayName,
            "-instance", Self.instanceFile().path,
        ]
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice

        do {
            try p.run()
        } catch {
            NSLog("内核启动失败: %@", "\(error)")
            return false
        }
        process = p

        for _ in 0..<80 {
            usleep(100_000)
            if let running = Self.runningPort() {
                port = running
                return true
            }
            if !p.isRunning { break }
        }
        return false
    }

    static func runningPort() -> Int? {
        guard let data = try? Data(contentsOf: instanceFile()),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let port = obj["port"] as? Int, port > 0 else { return nil }
        guard let url = URL(string: "http://127.0.0.1:\(port)/api/info") else { return nil }
        var req = URLRequest(url: url)
        req.timeoutInterval = 0.8
        let sem = DispatchSemaphore(value: 0)
        var ok = false
        URLSession.shared.dataTask(with: req) { d, _, _ in
            if let d = d, let s = String(data: d, encoding: .utf8), s.contains("\"version\"") { ok = true }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + 1.2)
        return ok ? port : nil
    }

    func shutdown() {
        guard port > 0 else { return }
        var req = URLRequest(url: URL(string: "http://127.0.0.1:\(port)/api/quit")!)
        req.httpMethod = "POST"
        req.timeoutInterval = 2
        let sem = DispatchSemaphore(value: 0)
        URLSession.shared.dataTask(with: req) { _, _, _ in sem.signal() }.resume()
        _ = sem.wait(timeout: .now() + 2)
    }

    // MARK: HTTP

    func get<T: Decodable>(_ path: String, as type: T.Type) -> T? {
        guard port > 0, let url = URL(string: "http://127.0.0.1:\(port)\(path)") else { return nil }
        var req = URLRequest(url: url)
        req.timeoutInterval = 5
        let sem = DispatchSemaphore(value: 0)
        var out: T?
        URLSession.shared.dataTask(with: req) { d, _, _ in
            if let d = d { out = try? JSONDecoder().decode(T.self, from: d) }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + 6)
        return out
    }

    /// GET 任意接口并返回原始 JSON 对象（配置页用）
    func getJSON(_ path: String) -> [String: Any]? {
        guard port > 0, let url = URL(string: "http://127.0.0.1:\(port)\(path)") else { return nil }
        var req = URLRequest(url: url)
        req.timeoutInterval = 5
        let sem = DispatchSemaphore(value: 0)
        var out: [String: Any]?
        URLSession.shared.dataTask(with: req) { d, _, _ in
            if let d = d { out = try? JSONSerialization.jsonObject(with: d) as? [String: Any] }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + 6)
        return out
    }

    @discardableResult
    func postJSON(_ path: String, _ body: [String: Any], timeout: TimeInterval = 10) -> [String: Any]? {
        guard port > 0, let url = URL(string: "http://127.0.0.1:\(port)\(path)") else { return nil }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = timeout
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        let sem = DispatchSemaphore(value: 0)
        var out: [String: Any]?
        URLSession.shared.dataTask(with: req) { d, _, _ in
            if let d = d { out = try? JSONSerialization.jsonObject(with: d) as? [String: Any] }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + timeout + 2)
        return out
    }

    /// 向对端申请传输许可（对端会弹确认框，最长等待 120 秒）
    /// items: (相对路径, 大小)
    func requestOffer(to peer: Peer, files: [(String, Int64)], selfName: String, selfID: String, selfOS: String) -> [String: Any]? {
        guard let url = URL(string: "http://\(peer.ip):\(peer.port)/api/offer") else { return nil }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = 150
        let body: [String: Any] = [
            "from": ["id": selfID, "name": selfName, "os": selfOS],
            "files": files.map { (rel, size) -> [String: Any] in
                let base = (rel as NSString).lastPathComponent
                return ["name": base, "path": rel, "size": size]
            },
        ]
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        let sem = DispatchSemaphore(value: 0)
        var out: [String: Any]?
        URLSession.shared.dataTask(with: req) { d, _, _ in
            if let d = d { out = try? JSONSerialization.jsonObject(with: d) as? [String: Any] }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + 155)
        return out
    }

    /// 对方是否为支持目录结构与断点续传的新版内核
    static func supportsResume(_ offer: [String: Any]?) -> Bool {
        offer?["files"] != nil
    }

    /// 从协商结果里取出每个文件的续传起点（相对路径 -> 已收字节）
    static func resumeMap(from offer: [String: Any]?) -> [String: Int64] {
        var m: [String: Int64] = [:]
        guard let files = offer?["files"] as? [[String: Any]] else { return m }
        for f in files {
            guard let p = f["path"] as? String else { continue }
            let off = (f["offset"] as? NSNumber)?.int64Value ?? 0
            m[p] = off
        }
        return m
    }

    /// 上传单个文件（分块流式，可从 offset 续传），回调进度（0~1）。返回是否成功。
    /// 采用分块直接上传，不生成任何临时中转文件，也不把整个文件读进内存。
    func upload(to peer: Peer, file: URL, rel: String, offset: Int64, offerID: String, selfName: String,
                legacy: Bool = false, progress: @escaping (Double) -> Void) -> Bool {
        if legacy {
            return uploadLegacy(to: peer, file: file, rel: rel, offerID: offerID, selfName: selfName, progress: progress)
        }
        guard let url = URL(string: "http://\(peer.ip):\(peer.port)/api/upload?offer=\(offerID)") else { return false }
        guard let fh = try? FileHandle(forReadingFrom: file) else { return false }
        defer { try? fh.close() }

        let total = fileSize(file)
        if offset > 0 { fh.seek(toFileOffset: UInt64(offset)) }
        let span = max(1, total - offset)
        let relEnc = rel.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? ""
        let nameEnc = selfName.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? ""

        let chunkSize = 4 << 20 // 4MB 一块，兼顾速度与断点粒度
        var pos = offset
        while pos < total {
            let want = Int(min(Int64(chunkSize), total - pos))
            let data = fh.readData(ofLength: want)
            if data.isEmpty { break }
            let isFinal = (pos + Int64(data.count) >= total)

            var req = URLRequest(url: url)
            req.httpMethod = "POST"
            req.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
            req.setValue(relEnc, forHTTPHeaderField: "X-QP-Rel")
            req.setValue(String(pos), forHTTPHeaderField: "X-QP-Offset")
            req.setValue("1", forHTTPHeaderField: "X-QP-Chunked")
            if isFinal { req.setValue("1", forHTTPHeaderField: "X-QP-Final") }
            req.setValue(nameEnc, forHTTPHeaderField: "X-QP-Name")
            req.httpBody = data
            req.timeoutInterval = 120

            let sem = DispatchSemaphore(value: 0)
            var ok = false
            URLSession.shared.dataTask(with: req) { d, resp, _ in
                if let http = resp as? HTTPURLResponse, http.statusCode == 200, let d = d,
                   let obj = try? JSONSerialization.jsonObject(with: d) as? [String: Any],
                   (obj["ok"] as? Bool) == true {
                    ok = true
                }
                sem.signal()
            }.resume()
            _ = sem.wait(timeout: .now() + 130)
            if !ok { return false }

            pos += Int64(data.count)
            progress(Double(pos - offset) / Double(span))
        }
        return pos >= total
    }

    /// 兼容旧版内核（不认识原始流与分块）：改用 multipart 一次性上传。
    /// 旧版没有目录结构支持，只按文件名落盘。
    private func uploadLegacy(to peer: Peer, file: URL, rel: String, offerID: String, selfName: String,
                              progress: @escaping (Double) -> Void) -> Bool {
        guard let url = URL(string: "http://\(peer.ip):\(peer.port)/api/upload?offer=\(offerID)") else { return false }
        let boundary = "----qp\(UUID().uuidString)"
        let name = (rel as NSString).lastPathComponent

        let tmp = FileManager.default.temporaryDirectory.appendingPathComponent("qp-legacy-\(UUID().uuidString)")
        FileManager.default.createFile(atPath: tmp.path, contents: nil)
        guard let out = try? FileHandle(forWritingTo: tmp) else { return false }
        defer { try? FileManager.default.removeItem(at: tmp) }

        func write(_ str: String) { out.write(str.data(using: .utf8)!) }
        write("--\(boundary)\r\n")
        write("Content-Disposition: form-data; name=\"file\"; filename=\"\(name)\"\r\n")
        write("Content-Type: application/octet-stream\r\n\r\n")
        guard let fh = try? FileHandle(forReadingFrom: file) else { return false }
        while true {
            let chunk = fh.readData(ofLength: 1 << 20)
            if chunk.isEmpty { break }
            out.write(chunk)
        }
        try? fh.close()
        write("\r\n--\(boundary)--\r\n")
        try? out.close()

        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        req.setValue(selfName.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? "", forHTTPHeaderField: "X-QP-Name")
        req.timeoutInterval = 3600

        let sem = DispatchSemaphore(value: 0)
        var ok = false
        let total = max(1, fileSize(file))
        let task = URLSession.shared.uploadTask(with: req, fromFile: tmp) { _, resp, _ in
            if let http = resp as? HTTPURLResponse, http.statusCode == 200 { ok = true }
            sem.signal()
        }
        let obs = task.progress.observe(\.fractionCompleted) { p, _ in
            progress(min(1.0, p.fractionCompleted * Double(total) / Double(total)))
        }
        task.resume()
        _ = sem.wait(timeout: .now() + 3600)
        obs.invalidate()
        return ok
    }

    func fileSize(_ u: URL) -> Int64 {
        let v = try? u.resourceValues(forKeys: [.fileSizeKey])
        return Int64(v?.fileSize ?? 0)
    }
}


extension Core {
    /// 测试用：直接连到已知端口
    static func attach(port: Int) -> Core {
        let c = Core()
        c.port = port
        return c
    }
}
