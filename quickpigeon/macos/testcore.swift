// 内核通信层端到端测试：目录结构 + 分块上传 + 断点续传
// 用法: testcore <本端口> <对端端口>
import Foundation

@main
enum TestMain {
    static func main() {
        guard CommandLine.arguments.count >= 3 else {
            print("用法: testcore <本端口> <对端端口>")
            exit(1)
        }
        let myPort = Int(CommandLine.arguments[1])!
        let peerPort = Int(CommandLine.arguments[2])!
        let core = Core.attach(port: myPort)
        guard let me = core.get("/api/info", as: [String: AnyDecodableT].self),
              let myName = me["name"]?.stringValue, let myID = me["id"]?.stringValue else {
            print("✗ 无法读取本机信息")
            exit(1)
        }
        let peer = Peer(id: "x", name: "对端", ip: "127.0.0.1", port: peerPort, os: "darwin", manual: true)
        let remote = Core.attach(port: peerPort)

        // 造一棵目录树
        let root = FileManager.default.temporaryDirectory.appendingPathComponent("qp-测试目录-\(UUID().uuidString.prefix(4))")
        let deep = root.appendingPathComponent("相册/2024")
        try? FileManager.default.createDirectory(at: deep, withIntermediateDirectories: true)
        let bigURL = deep.appendingPathComponent("大图 中文.jpg")
        try? Data(repeating: 0x42, count: 9 << 20).write(to: bigURL)          // 9MB，跨多个分块
        try? "第一层说明".data(using: .utf8)!.write(to: root.appendingPathComponent("相册/封面.txt"))
        try? "根目录文档".data(using: .utf8)!.write(to: root.appendingPathComponent("说明.md"))

        let rels = ["相册/2024/大图 中文.jpg", "相册/封面.txt", "说明.md"]
        let sizes = rels.map { core.fileSize(root.appendingPathComponent($0)) }

        print("=== 1. 目录 + 分块上传 ===")
        guard let r = core.requestOffer(to: peer, files: Array(zip(rels, sizes)),
                                        selfName: myName, selfID: myID, selfOS: "darwin") else {
            print("✗ offer 失败"); exit(1)
        }
        guard (r["status"] as? String) == "accepted", let oid = r["offer_id"] as? String else {
            print("✗ offer 未接受: \(r)"); exit(1)
        }
        let resume = Core.resumeMap(from: r)
        print("协商结果: 续传点 \(resume)")
        var ok = true
        for (i, rel) in rels.enumerated() {
            let url = root.appendingPathComponent(rel)
            let start = min(resume[rel] ?? 0, sizes[i])
            var lastPct = -1
            let done = core.upload(to: peer, file: url, rel: rel, offset: start, offerID: oid, selfName: myName) { p in
                let pct = Int(p * 100)
                if pct / 50 != lastPct / 50 { lastPct = pct; print("  \(rel) 进度 \(pct)%") }
            }
            print(done ? "✓ 已发送 \(rel) (\(sizes[i]) 字节)" : "✗ 发送失败 \(rel)")
            if !done { ok = false }
        }

        sleep(1)
        print("=== 对端接收列表 ===")
        if let rf = remote.get("/api/files", as: FResp.self) {
            for f in rf.files { print("  \(f.name)  \(f.size) 字节  来自 \(f.from)") }
            let got = Set(rf.files.map { $0.name })
            let want = Set(["大图 中文.jpg", "封面.txt", "说明.md"])
            print(want.isSubset(of: got) ? "✓ 三个文件都收到了" : "✗ 缺少: \(want.subtracting(got))")
        } else {
            print("✗ 取不到接收列表"); ok = false
        }

        print("=== 内容校验 ===")
        var gotLen = -1
        let nameEnc = "大图 中文.jpg".addingPercentEncoding(withAllowedCharacters: .alphanumerics)!
        var dreq = URLRequest(url: URL(string: "http://127.0.0.1:\(peerPort)/api/download?name=\(nameEnc)")!)
        dreq.timeoutInterval = 60
        let sem = DispatchSemaphore(value: 0)
        URLSession.shared.dataTask(with: dreq) { d, _, _ in gotLen = d?.count ?? -1; sem.signal() }.resume()
        _ = sem.wait(timeout: .now() + 60)
        print(gotLen == Int(sizes[0]) ? "✓ 下载回来大小一致 (\(gotLen))" : "✗ 大小不一致: \(gotLen) vs \(sizes[0])")
        if gotLen != Int(sizes[0]) { ok = false }

        print("=== 2. 断点续传 ===")
        let whole = deep.appendingPathComponent("大图 中文.jpg")
        let halfTmp = FileManager.default.temporaryDirectory.appendingPathComponent("qp-half.bin")
        if let data = try? Data(contentsOf: whole) {
            try? data.prefix(data.count / 2).write(to: halfTmp)
        }
        guard let r2 = core.requestOffer(to: peer, files: [("相册/2024/大图 中文.jpg", sizes[0])],
                                         selfName: myName, selfID: myID, selfOS: "darwin"),
              let oid2 = r2["offer_id"] as? String else {
            print("✗ 第二次 offer 失败"); exit(1)
        }
        // 故意只发半个文件，模拟“传一半断了”
        _ = core.upload(to: peer, file: halfTmp, rel: "相册/2024/大图 中文.jpg", offset: 0,
                        offerID: oid2, selfName: myName) { _ in }
        guard let r3 = core.requestOffer(to: peer, files: [("相册/2024/大图 中文.jpg", sizes[0])],
                                         selfName: myName, selfID: myID, selfOS: "darwin"),
              let oid3 = r3["offer_id"] as? String else {
            print("✗ 第三次 offer 失败"); exit(1)
        }
        let off = Core.resumeMap(from: r3)["相册/2024/大图 中文.jpg"] ?? 0
        print("断点位置: \(off) / \(sizes[0])")
        if off > 0 && off < sizes[0] {
            let done = core.upload(to: peer, file: whole, rel: "相册/2024/大图 中文.jpg", offset: off,
                                   offerID: oid3, selfName: myName) { _ in }
            sleep(1)
            var len2 = -1
            let d2 = URLRequest(url: URL(string: "http://127.0.0.1:\(peerPort)/api/download?name=\(nameEnc)")!)
            var d2v = d2
            d2v.timeoutInterval = 60
            let s2 = DispatchSemaphore(value: 0)
            URLSession.shared.dataTask(with: d2v) { d, _, _ in len2 = d?.count ?? -1; s2.signal() }.resume()
            _ = s2.wait(timeout: .now() + 60)
            print(done && len2 == Int(sizes[0]) ? "✓ 续传成功，最终文件完整 (\(len2) 字节)"
                  : "✗ 续传后不完整: done=\(done) len=\(len2)")
            if !(done && len2 == Int(sizes[0])) { ok = false }
        } else {
            print("✗ 断点未生效（offset=\(off)）"); ok = false
        }

        try? FileManager.default.removeItem(at: root)
        try? FileManager.default.removeItem(at: halfTmp)
        print(ok ? "\n全部通过" : "\n存在失败项")
        exit(ok ? 0 : 1)
    }
}

struct FResp: Codable {
    let ok: Bool
    let files: [FileRec]
}

struct AnyDecodableT: Decodable {
    let raw: Any?
    var stringValue: String? { raw as? String }
    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if let s = try? c.decode(String.self) { raw = s }
        else if let i = try? c.decode(Int.self) { raw = i }
        else if let b = try? c.decode(Bool.self) { raw = b }
        else { raw = nil }
    }
}
