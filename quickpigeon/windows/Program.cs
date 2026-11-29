// 快鸽 QuickPigeon · Windows 原生界面（.NET Framework 4.8 / WinForms）
// 内核为内嵌的 qp-core.exe（Go 实现），负责内网设备发现与文件传输
// 编译见 build-win.ps1

using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Linq;
using System.Net.Http;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;

namespace QuickPigeon
{
    // ==================== 主题与绘制工具 ====================

    static class T
    {
        public static readonly Color Bg = Color.FromArgb(11, 13, 18);
        public static readonly Color Panel = Color.FromArgb(18, 21, 28);
        public static readonly Color Panel2 = Color.FromArgb(22, 25, 34);
        public static readonly Color Line = Color.FromArgb(36, 42, 55);
        public static readonly Color Text = Color.FromArgb(232, 236, 244);
        public static readonly Color Muted = Color.FromArgb(139, 147, 167);
        public static readonly Color Muted2 = Color.FromArgb(95, 104, 121);
        public static readonly Color Accent = Color.FromArgb(79, 140, 255);
        public static readonly Color Ok = Color.FromArgb(52, 211, 153);
        public static readonly Color Danger = Color.FromArgb(248, 113, 113);

        /// DPI 缩放系数，自绘内容按此统一放大
        public static float S = 1f;

        // 逻辑像素 -> 物理像素
        public static int P(float v)
        {
            return (int)Math.Round(v * (S <= 0 ? 1f : S));
        }

        public static Font F(float size, bool bold)
        {
            return new Font("Microsoft YaHei UI", size * 4f / 3f * S,
                bold ? FontStyle.Bold : FontStyle.Regular, GraphicsUnit.Pixel);
        }

        public static Font Icon(float size)
        {
            return new Font("Segoe MDL2 Assets", size * 4f / 3f * S, FontStyle.Regular, GraphicsUnit.Pixel);
        }

        /// 文字必须在真实像素空间绘制：先复位缩放变换，
        /// 否则 GDI+ 会把已按 S 放大的字号再做一次位图放大，字形发虚、基线抖动
        public static void Txt(Graphics g, string text, Font f, Brush b, RectangleF r, StringFormat sf)
        {
            GraphicsState st = g.Save();
            g.ResetTransform();
            // 必须落到整数像素：ClearType 在浮点位置会产生彩色重影
            int x = (int)Math.Round(r.X * S), y = (int)Math.Round(r.Y * S);
            int w = (int)Math.Round(r.Width * S), h = (int)Math.Round(r.Height * S);
            g.DrawString(text, f, b, new RectangleF(x, y, w, h), sf);
            g.Restore(st);
        }
        public static GraphicsPath Rounded(RectangleF r, float radius)
        {
            var p = new GraphicsPath();
            float d = Math.Max(1f, radius * 2f);
            if (r.Width <= 0.5f || r.Height <= 0.5f) return p;
            if (d > r.Width) d = r.Width;
            if (d > r.Height) d = r.Height;
            p.AddArc(r.X, r.Y, d, d, 180, 90);
            p.AddArc(r.Right - d, r.Y, d, d, 270, 90);
            p.AddArc(r.Right - d, r.Bottom - d, d, d, 0, 90);
            p.AddArc(r.X, r.Bottom - d, d, d, 90, 90);
            p.CloseFigure();
            return p;
        }

        public static void FillRound(Graphics g, RectangleF r, float radius, Color c)
        {
            using (var p = Rounded(r, radius))
            using (var b = new SolidBrush(c)) g.FillPath(b, p);
        }

        public static void StrokeRound(Graphics g, RectangleF r, float radius, Color c, float w)
        {
            var rr = new RectangleF(r.X, r.Y, r.Width - 0.5f, r.Height - 0.5f);
            using (var p = Rounded(rr, radius))
            using (var pen = new Pen(c, w)) g.DrawPath(pen, p);
        }

        public static Color Avatar(string seed)
        {
            int h = 0;
            if (!string.IsNullOrEmpty(seed)) foreach (char ch in seed) h = h * 31 + ch;
            return HsvToRgb(Math.Abs(h % 360), 0.58f, 0.74f);
        }

        static Color HsvToRgb(float h, float s, float v)
        {
            int i = (int)(h / 60) % 6;
            float f = h / 60f - (int)(h / 60);
            float p = v * (1 - s), q = v * (1 - f * s), t = v * (1 - (1 - f) * s);
            float r, g, b;
            switch (i)
            {
                case 0: r = v; g = t; b = p; break;
                case 1: r = q; g = v; b = p; break;
                case 2: r = p; g = v; b = t; break;
                case 3: r = p; g = q; b = v; break;
                case 4: r = t; g = p; b = v; break;
                default: r = v; g = p; b = q; break;
            }
            return Color.FromArgb((int)(r * 255), (int)(g * 255), (int)(b * 255));
        }

        public static string HumanSize(long n)
        {
            if (n < 1024) return n + " B";
            string[] u = { "KB", "MB", "GB", "TB" };
            double v = n; int i = -1;
            do { v /= 1024; i++; } while (v >= 1024 && i < u.Length - 1);
            return v < 10 ? v.ToString("0.00") + " " + u[i] : v.ToString("0.0") + " " + u[i];
        }

        public static string TimeAgo(long ts)
        {
            long now = DateTimeOffset.UtcNow.ToUnixTimeSeconds();
            long d = now - ts;
            if (d < 0) d = 0;
            if (d < 60) return "刚刚";
            if (d < 3600) return (d / 60) + " 分钟前";
            if (d < 86400) return (d / 3600) + " 小时前";
            return DateTimeOffset.FromUnixTimeSeconds(ts).LocalDateTime.ToString("M/d HH:mm");
        }

        public static string OsLabel(string os)
        {
            if (os == "windows") return "Windows";
            if (os == "darwin") return "macOS";
            if (os == "linux") return "Linux";
            return string.IsNullOrEmpty(os) ? "未知" : os;
        }
    }

    // ==================== 数据结构 ====================

    class Peer
    {
        public string id, name, ip, os;
        public int port;
        public bool manual;
    }

    class FileRec
    {
        public string id, name, from, ip;
        public long size, time;
    }

    class OfferFile
    {
        public string name;
        public long size;
    }

    class Offer
    {
        public string offer_id, from_name, from_os, from_ip;
        public List<OfferFile> files = new List<OfferFile>();
    }

    // ==================== 内核通信 ====================

    class Core
    {
        public int Port;
        public static readonly System.Text.StringBuilder Dbg = new System.Text.StringBuilder();
        Process proc;
        readonly JavaScriptSerializer js = new JavaScriptSerializer();
        static readonly HttpClient Http = CreateHttp();

        static HttpClient CreateHttp()
        {
            var h = new HttpClient();
            h.Timeout = TimeSpan.FromSeconds(30);
            return h;
        }

        public static string AppDir
        {
            get
            {
                string d = Path.Combine(
                    Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "QuickPigeon");
                Directory.CreateDirectory(d);
                return d;
            }
        }

        public static string InstanceFile
        {
            get { return Path.Combine(AppDir, "app.json"); }
        }

        /// 释放内嵌内核并启动，成功后 Port 为内核实际监听端口
        public bool Boot(string displayName)
        {
            try
            {
                string exe = Path.Combine(AppDir, "qp-core.exe");
                var asm = Assembly.GetExecutingAssembly();
                using (var s = asm.GetManifestResourceStream("qp-core.exe"))
                {
                    if (s == null) throw new Exception("缺少内嵌内核资源");
                    bool need = true;
                    if (File.Exists(exe) && new FileInfo(exe).Length == s.Length) need = false;
                    if (need)
                    {
                        try
                        {
                            if (File.Exists(exe)) File.Delete(exe);
                            using (var f = File.Create(exe)) s.CopyTo(f);
                        }
                        catch (Exception ex2)
                        {
                            throw new Exception("释放内核失败：" + ex2.Message);
                        }
                    }
                }
                try { File.Delete(InstanceFile); } catch { }

                var psi = new ProcessStartInfo(exe);
                psi.Arguments = string.Format(
                    "-port 8778 -no-open -parent-pid {0} -instance \"{1}\" -name \"{2}\"",
                    Process.GetCurrentProcess().Id, InstanceFile,
                    (displayName ?? "").Replace("\"", ""));
                psi.UseShellExecute = false;
                psi.CreateNoWindow = true;
                psi.WindowStyle = ProcessWindowStyle.Hidden;
                proc = Process.Start(psi);

                for (int i = 0; i < 100; i++)
                {
                    Thread.Sleep(100);
                    int p = ReadInstancePort();
                    if (p > 0) { Port = p; return true; }
                    if (proc != null && proc.HasExited) break;
                }
                throw new Exception("内核未能启动（端口被占用或缺少权限）");
            }
            catch (Exception ex)
            {
                MessageBox.Show(ex.Message, "快鸽启动失败", MessageBoxButtons.OK, MessageBoxIcon.Error);
            }
            return false;
        }

        int ReadInstancePort()
        {
            try
            {
                if (!File.Exists(InstanceFile)) return 0;
                string txt = File.ReadAllText(InstanceFile);
                var d = js.Deserialize<Dictionary<string, object>>(txt);
                if (d != null && d.ContainsKey("port")) return Convert.ToInt32(d["port"]);
            }
            catch { }
            return 0;
        }

        public void Shutdown()
        {
            try { Post("/api/quit", new Dictionary<string, object>(), 2); } catch { }
        }

        string Base { get { return "http://127.0.0.1:" + Port; } }

        public Dictionary<string, object> Get(string path)
        {
            if (Port <= 0) return null;
            try
            {
                string body = Http.GetStringAsync(Base + path).Result;
                return js.Deserialize<Dictionary<string, object>>(body);
            }
            catch { return null; }
        }

        public Dictionary<string, object> Post(string path, Dictionary<string, object> data, int timeoutSec)
        {
            return PostTo(Base, path, data, timeoutSec);
        }

        public static Dictionary<string, object> PostTo(string baseUrl, string path,
            Dictionary<string, object> data, int timeoutSec)
        {
            try
            {
                var js2 = new JavaScriptSerializer();
                string json = js2.Serialize(data ?? new Dictionary<string, object>());
                using (var req = new HttpRequestMessage(HttpMethod.Post, baseUrl + path))
                {
                    req.Content = new StringContent(json, Encoding.UTF8, "application/json");
                    using (var cts = new CancellationTokenSource(TimeSpan.FromSeconds(timeoutSec)))
                    using (var resp = Http.SendAsync(req, cts.Token).Result)
                    {
                        string body = resp.Content.ReadAsStringAsync().Result;
                        return js2.Deserialize<Dictionary<string, object>>(body);
                    }
                }
            }
            catch { return null; }
        }

        /// 向对端申请传输许可（对端会弹确认，最长等 120 秒）
        public Dictionary<string, object> RequestOffer(Peer peer, List<KeyValuePair<string, long>> files,
            string selfName, string selfID, string selfOS)
        {
            // files 的 Key 是相对路径（含子目录），name 取其文件名
            var fl = new List<Dictionary<string, object>>();
            foreach (var f in files)
            {
                var d = new Dictionary<string, object>();
                d["name"] = System.IO.Path.GetFileName(f.Key.Replace('/', '\\'));
                d["path"] = f.Key; d["size"] = f.Value;
                fl.Add(d);
            }
            var from = new Dictionary<string, object>();
            from["id"] = selfID; from["name"] = selfName; from["os"] = selfOS;

            var body = new Dictionary<string, object>();
            body["from"] = from; body["files"] = fl;

            return PostTo("http://" + peer.ip + ":" + peer.port, "/api/offer", body, 140);
        }

        /// 对端是否为支持目录结构与断点续传的新版内核（老版本 offer 响应里没有 files 数组）
        public static bool SupportsResume(Dictionary<string, object> offer)
        {
            return offer != null && offer.ContainsKey("files");
        }

        /// 从协商结果里取出每个文件的续传起点（相对路径 -> 已收字节）
        public static Dictionary<string, long> ResumeMap(Dictionary<string, object> offer)
        {
            var map = new Dictionary<string, long>();
            if (offer == null || !offer.ContainsKey("files")) return map;
            var list = offer["files"] as System.Collections.IEnumerable;
            if (list == null) return map;
            foreach (var o in list)
            {
                var f = o as Dictionary<string, object>;
                if (f == null) continue;
                string p = f.ContainsKey("path") ? Convert.ToString(f["path"]) : null;
                if (string.IsNullOrEmpty(p)) continue;
                long off = 0;
                if (f.ContainsKey("offset")) long.TryParse(Convert.ToString(f["offset"]), out off);
                map[p] = off;
            }
            return map;
        }

        /// 分块上传单个文件（4MB 一块，可从 offset 续传）
        public bool UploadChunked(Peer peer, string filePath, string rel, long offset,
            string offerID, string selfName, Action<double> progress)
        {
            string baseUrl = "http://" + peer.ip + ":" + peer.port + "/api/upload?offer=" + Uri.EscapeDataString(offerID);
            string relEnc = Uri.EscapeDataString(rel.Replace('\\', '/'));
            string nameEnc = Uri.EscapeDataString(selfName ?? "");
            const int chunk = 4 * 1024 * 1024;
            long total = 0;
            try { total = new FileInfo(filePath).Length; } catch { return false; }
            long span = Math.Max(1, total - offset);

            try
            {
                using (var fs = new FileStream(filePath, FileMode.Open, FileAccess.Read, FileShare.Read))
                {
                    fs.Seek(offset, SeekOrigin.Begin);
                    byte[] buf = new byte[chunk];
                    long pos = offset;
                    while (pos < total)
                    {
                        int want = (int)Math.Min(chunk, total - pos);
                        int read = 0;
                        while (read < want)
                        {
                            int n = fs.Read(buf, read, want - read);
                            if (n <= 0) break;
                            read += n;
                        }
                        if (read <= 0) break;
                        bool final = (pos + read >= total);

                        var body = new ByteArrayContent(buf, 0, read);
                        body.Headers.ContentType =
                            new System.Net.Http.Headers.MediaTypeHeaderValue("application/octet-stream");

                        using (var req = new HttpRequestMessage(HttpMethod.Post, baseUrl))
                        {
                            req.Content = body;
                            req.Headers.Add("X-QP-Rel", relEnc);
                            req.Headers.Add("X-QP-Offset", pos.ToString());
                            req.Headers.Add("X-QP-Chunked", "1");
                            if (final) req.Headers.Add("X-QP-Final", "1");
                            req.Headers.Add("X-QP-Name", nameEnc);
                            using (var cts = new CancellationTokenSource(TimeSpan.FromMinutes(5)))
                            using (var resp = Http.SendAsync(req, cts.Token).Result)
                            {
                                if (!resp.IsSuccessStatusCode) return false;
                            }
                        }

                        pos += read;
                        if (progress != null) progress((pos - offset) / (double)span);
                    }
                    return pos >= total;
                }
            }
            catch { return false; }
        }

        /// multipart 流式上传单个文件（老版本内核兼容路径）
        public bool Upload(Peer peer, string filePath, string offerID, string selfName, Action<double> progress)
        {
            string boundary = "----qp" + Guid.NewGuid().ToString("N");
            try
            {
                var content = new MultipartFormDataContent(boundary);
                var fs = new ProgressStream(filePath, progress);
                var part = new StreamContent(fs);
                part.Headers.ContentType =
                    new System.Net.Http.Headers.MediaTypeHeaderValue("application/octet-stream");
                content.Add(part, "file", Path.GetFileName(filePath));

                using (var req = new HttpRequestMessage(HttpMethod.Post,
                    "http://" + peer.ip + ":" + peer.port + "/api/upload?offer=" + Uri.EscapeDataString(offerID)))
                {
                    req.Content = content;
                    req.Headers.Add("X-QP-Name", Uri.EscapeDataString(selfName ?? ""));
                    using (var cts = new CancellationTokenSource(TimeSpan.FromHours(2)))
                    using (var resp = Http.SendAsync(req, HttpCompletionOption.ResponseContentRead, cts.Token).Result)
                    {
                        return resp.IsSuccessStatusCode;
                    }
                }
            }
            catch { return false; }
        }
    }

    /// 读文件时回调进度的流
    class ProgressStream : Stream
    {
        readonly FileStream fs;
        readonly Action<double> cb;
        readonly long total;
        long pos;

        public ProgressStream(string path, Action<double> cb)
        {
            fs = File.OpenRead(path);
            total = fs.Length;
            this.cb = cb;
        }

        public override bool CanRead { get { return true; } }
        public override bool CanSeek { get { return false; } }
        public override bool CanWrite { get { return false; } }
        public override long Length { get { return total; } }
        public override long Position { get { return pos; } set { } }
        public override void Flush() { }
        public override long Seek(long o, SeekOrigin s) { return pos; }
        public override void SetLength(long v) { }
        public override void Write(byte[] b, int o, int c) { }

        public override int Read(byte[] buffer, int offset, int count)
        {
            int n = fs.Read(buffer, offset, count);
            if (n > 0)
            {
                pos += n;
                if (cb != null && total > 0) cb((double)pos / total);
            }
            return n;
        }

        protected override void Dispose(bool disposing)
        {
            if (disposing) fs.Dispose();
            base.Dispose(disposing);
        }
    }

    // ==================== 自绘控件 ====================

    class PeerItem : Control
    {
        public Peer Data;
        public bool Selected;
        public event EventHandler Picked;
        bool hover;

        public PeerItem(Peer p)
        {
            Data = p;
            SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer
                | ControlStyles.UserPaint | ControlStyles.ResizeRedraw, true);
            Height = 52;
            Cursor = Cursors.Hand;
        }

        protected override void OnMouseEnter(EventArgs e) { hover = true; Invalidate(); base.OnMouseEnter(e); }
        protected override void OnMouseLeave(EventArgs e) { hover = false; Invalidate(); base.OnMouseLeave(e); }
        protected override void OnMouseDown(MouseEventArgs e)
        {
            base.OnMouseDown(e);
            if (Picked != null) Picked(this, EventArgs.Empty);
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            var g = e.Graphics;
            float s = T.S;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.TextRenderingHint = System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
            g.ScaleTransform(s, s);
            float W = Width / s, H = Height / s;

            var r = new RectangleF(0, 0, W - 1, H - 1);
            if (Selected) T.FillRound(g, r, 10, Color.FromArgb(42, 79, 140, 255));
            else if (hover) T.FillRound(g, r, 10, T.Panel2);
            if (Selected) T.StrokeRound(g, r, 10, Color.FromArgb(120, 79, 140, 255), 1f);

            var av = new RectangleF(8, (H - 34) / 2f, 34, 34);
            using (var b = new SolidBrush(T.Avatar(Data.id ?? Data.name))) g.FillEllipse(b, av);
            string ini = string.IsNullOrEmpty(Data.name) ? "?" : Data.name.Substring(0, 1).ToUpper();
            using (var f = T.F(10.5f, true))
            using (var b = new SolidBrush(Color.White))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center, LineAlignment = StringAlignment.Center })
                T.Txt(g, ini, f, b, av, sf);

            using (var f = T.F(9.6f, false))
            using (var b = new SolidBrush(T.Text))
            using (var sf = new StringFormat { Trimming = StringTrimming.EllipsisCharacter })
                T.Txt(g, Data.name, f, b, new RectangleF(52, 8, W - 60, 18), sf);
            using (var f = T.F(8.6f, false))
            using (var b = new SolidBrush(T.Muted2))
            using (var sf = new StringFormat { Trimming = StringTrimming.EllipsisCharacter })
                T.Txt(g, T.OsLabel(Data.os) + " · " + Data.ip, f, b, new RectangleF(52, 27, W - 60, 16), sf);
        }
    }

    /// 待发送的一项：绝对路径 + 发送用的相对路径（保留目录层级）+ 大小
    class SendItem
    {
        public string Abs;
        public string Rel;
        public long Size;
        /// 拖入的是目录时记录顶层目录名，队列按它折叠成一行；单个文件为 null
        public string Root;

        public SendItem(string abs, string rel, long size)
        {
            Abs = abs; Rel = rel; Size = size;
        }
    }

    class QueueItem : Control
    {
        public SendItem Item;
        public List<SendItem> Group;          // 折叠的目录组；单文件时为 null
        public event EventHandler Removed;
        RectangleF btn;
        string title, meta;
        bool isFolder;

        public QueueItem(SendItem item, string title, string meta, bool isFolder, List<SendItem> group)
        {
            Item = item;
            this.title = title;
            this.meta = meta;
            this.isFolder = isFolder;
            Group = group;
            Text = title + " | " + meta;          // 便于自检读取
            SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer
                | ControlStyles.UserPaint | ControlStyles.ResizeRedraw, true);
            Height = 40;
        }

        protected override void OnMouseMove(MouseEventArgs e)
        {
            base.OnMouseMove(e);
            var p = new PointF(e.X / T.S, e.Y / T.S);
            Cursor = btn.Contains(p) ? Cursors.Hand : Cursors.Default;
        }

        protected override void OnMouseDown(MouseEventArgs e)
        {
            base.OnMouseDown(e);
            var p = new PointF(e.X / T.S, e.Y / T.S);
            if (btn.Contains(p) && Removed != null) Removed(this, EventArgs.Empty);
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            var g = e.Graphics;
            float s = T.S;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.TextRenderingHint = System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
            g.ScaleTransform(s, s);
            float W = Width / s, H = Height / s;

            T.FillRound(g, new RectangleF(0, 0, W - 1, H - 1), 9, T.Panel);
            T.StrokeRound(g, new RectangleF(0, 0, W - 1, H - 1), 9, T.Line, 1f);
            using (var f = T.Icon(9.5f))
            using (var b = new SolidBrush(isFolder ? T.Accent : T.Muted))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center, LineAlignment = StringAlignment.Center })
                T.Txt(g, isFolder ? "\uE8B7" : "\uE7C3", f, b, new RectangleF(8, (H - 16) / 2f, 16, 16), sf);

            btn = new RectangleF(W - 26, (H - 18) / 2f, 18, 18);
            using (var f = T.Icon(7f))
            using (var b = new SolidBrush(T.Muted2))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center, LineAlignment = StringAlignment.Center })
                T.Txt(g, "\uE711", f, b, btn, sf);

            using (var f = T.F(9.2f, false))
            using (var b = new SolidBrush(T.Text))
            using (var sf = new StringFormat { Trimming = StringTrimming.EllipsisCharacter, FormatFlags = StringFormatFlags.NoWrap })
                T.Txt(g, title, f, b, new RectangleF(30, (H - 18) / 2f, W - 30 - 120, 18), sf);

            using (var f = T.F(8.6f, false))
            using (var b = new SolidBrush(T.Muted2))
            using (var sf = new StringFormat { Alignment = StringAlignment.Far, FormatFlags = StringFormatFlags.NoWrap })
                T.Txt(g, meta, f, b, new RectangleF(W - 152, (H - 16) / 2f, 118, 16), sf);
        }
    }

    class FileItem : Control
    {
        public FileRec Rec;
        public event EventHandler Opened;
        bool hover;

        public FileItem(FileRec f)
        {
            Rec = f;
            SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer
                | ControlStyles.UserPaint | ControlStyles.ResizeRedraw, true);
            Height = 46;
            Cursor = Cursors.Hand;
        }

        protected override void OnMouseEnter(EventArgs e) { hover = true; Invalidate(); base.OnMouseEnter(e); }
        protected override void OnMouseLeave(EventArgs e) { hover = false; Invalidate(); base.OnMouseLeave(e); }
        protected override void OnMouseDown(MouseEventArgs e)
        {
            base.OnMouseDown(e);
            if (Opened != null) Opened(this, EventArgs.Empty);
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            var g = e.Graphics;
            float s = T.S;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.TextRenderingHint = System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
            g.ScaleTransform(s, s);
            float W = Width / s, H = Height / s;

            if (hover) T.FillRound(g, new RectangleF(0, 0, W - 1, H - 1), 8, T.Panel2);

            using (var f = T.Icon(9.5f))
            using (var b = new SolidBrush(T.Muted))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center, LineAlignment = StringAlignment.Center })
                T.Txt(g, "\uE7C3", f, b, new RectangleF(8, (H - 16) / 2f, 16, 16), sf);

            using (var f = T.F(9.2f, false))
            using (var b = new SolidBrush(T.Text))
            using (var sf = new StringFormat { Trimming = StringTrimming.EllipsisCharacter })
                T.Txt(g, Rec.name, f, b, new RectangleF(30, 6, W - 38, 18), sf);

            string meta = T.HumanSize(Rec.size) + " · 来自 " + Rec.from + " · " + T.TimeAgo(Rec.time);
            using (var f = T.F(8.6f, false))
            using (var b = new SolidBrush(T.Muted2))
            using (var sf = new StringFormat { Trimming = StringTrimming.EllipsisCharacter })
                T.Txt(g, meta, f, b, new RectangleF(30, 24, W - 38, 16), sf);
        }
    }

    class DropZone : Control
    {
        public string Subtitle = "或点击选择文件 · 支持多选与文件夹";
        public event EventHandler<DragEventArgs> FilesIn;
        public event EventHandler Clicked;
        bool hot;

        public DropZone()
        {
            SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer
                | ControlStyles.UserPaint | ControlStyles.ResizeRedraw, true);
            AllowDrop = true;
            Cursor = Cursors.Hand;
        }

        protected override void OnDragEnter(DragEventArgs e)
        {
            if (e.Data.GetDataPresent(DataFormats.FileDrop))
            {
                e.Effect = DragDropEffects.Copy;
                hot = true; Invalidate();
            }
        }

        protected override void OnDragLeave(EventArgs e) { hot = false; Invalidate(); base.OnDragLeave(e); }

        protected override void OnDragDrop(DragEventArgs e)
        {
            hot = false; Invalidate();
            if (FilesIn != null) FilesIn(this, e);
            base.OnDragDrop(e);
        }

        protected override void OnMouseDown(MouseEventArgs e)
        {
            base.OnMouseDown(e);
            if (Clicked != null) Clicked(this, EventArgs.Empty);
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            var g = e.Graphics;
            float s = T.S;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.TextRenderingHint = System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
            g.ScaleTransform(s, s);
            float W = Width / s, H = Height / s;

            var r = new RectangleF(0, 0, W - 1, H - 1);
            T.FillRound(g, r, 14, hot ? Color.FromArgb(24, 79, 140, 255) : T.Panel);
            if (!hot)
            {
                T.StrokeRound(g, r, 14, T.Line, 1.5f);
            }
            else
            {
                using (var pen = new Pen(T.Accent, 1.5f))
                {
                    pen.DashStyle = DashStyle.Dash;
                    using (var p = T.Rounded(new RectangleF(0, 0, W - 1, H - 1), 14)) g.DrawPath(pen, p);
                }
            }

            float cy = H / 2f;
            using (var f = T.Icon(19f))
            using (var b = new SolidBrush(T.Accent))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center })
                T.Txt(g, "\uE898", f, b, new RectangleF(0, cy - 54, W, 34), sf);

            using (var f = T.F(10.6f, true))
            using (var b = new SolidBrush(T.Text))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center })
                T.Txt(g, "拖拽文件到这里", f, b, new RectangleF(0, cy - 14, W, 20), sf);

            using (var f = T.F(8.9f, false))
            using (var b = new SolidBrush(T.Muted))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center })
                T.Txt(g, Subtitle, f, b, new RectangleF(0, cy + 8, W, 18), sf);
        }
    }

    class Card : Panel
    {
        public float Radius = 12;
        public Color FillColor = Color.Empty;
        public Color BorderColor = Color.Empty;

        public Card()
        {
            SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer
                | ControlStyles.UserPaint | ControlStyles.ResizeRedraw, true);
            BackColor = T.Bg;
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            var g = e.Graphics;
            float s = T.S;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            using (var b = new SolidBrush(BackColor)) g.FillRectangle(b, ClientRectangle);
            g.ScaleTransform(s, s);
            float W = Width / s, H = Height / s;
            var c = FillColor.IsEmpty ? T.Panel : FillColor;
            T.FillRound(g, new RectangleF(0, 0, W - 1, H - 1), Radius, c);
            if (!BorderColor.IsEmpty)
                T.StrokeRound(g, new RectangleF(0, 0, W - 1, H - 1), Radius, BorderColor, 1f);
        }
    }

    /// 纯自绘按钮：继承 Control 而不是 Button，避免原生 Button 在 DPI 下叠加默认绘制（会出现白块与文字重影）
    class FlatBtn : Control
    {
        bool hover, pressed;

        public FlatBtn()
        {
            SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer
                | ControlStyles.UserPaint | ControlStyles.ResizeRedraw | ControlStyles.SupportsTransparentBackColor | ControlStyles.Selectable, true);
            BackColor = T.Accent;
            ForeColor = Color.White;
            Font = T.F(9.2f, false);
            Cursor = Cursors.Hand;
            TabStop = false;
        }

        protected override void OnMouseEnter(EventArgs e) { hover = true; Invalidate(); base.OnMouseEnter(e); }
        protected override void OnMouseLeave(EventArgs e) { hover = false; pressed = false; Invalidate(); base.OnMouseLeave(e); }
        protected override void OnMouseDown(MouseEventArgs e) { if (e.Button == MouseButtons.Left) { pressed = true; Invalidate(); } base.OnMouseDown(e); }
        protected override void OnMouseUp(MouseEventArgs e)
        {
            base.OnMouseUp(e);
            if (e.Button == MouseButtons.Left && pressed)
            {
                pressed = false;
                Invalidate();
                if (ClientRectangle.Contains(e.Location)) OnClick(EventArgs.Empty);
            }
        }

        protected override void OnPaint(PaintEventArgs pevent)
        {
            var g = pevent.Graphics;
            float s = T.S;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.TextRenderingHint = System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
            g.ScaleTransform(s, s);
            float W = Width / s, H = Height / s;

            Color bg = Enabled ? BackColor : Color.FromArgb(38, 46, 60);
            if (Enabled && hover) bg = pressed ? ControlPaint.Dark(bg, 0.08f) : ControlPaint.Light(bg, 0.18f);

            if (bg.A > 0) T.FillRound(g, new RectangleF(0, 0, W - 1, H - 1), 8, bg);

            using (var b = new SolidBrush(Enabled ? ForeColor : T.Muted2))
            using (var sf = new StringFormat { Alignment = StringAlignment.Center, LineAlignment = StringAlignment.Center, Trimming = StringTrimming.EllipsisCharacter, FormatFlags = StringFormatFlags.NoWrap })
                T.Txt(g, Text, Font, b, new RectangleF(0, 0, W, H), sf);
        }
    }
    // ==================== 主窗体 ====================

    // 接收确认窗体：显示来源与文件清单，可先改保存位置再决定收不收
    class OfferForm : Form
    {
        public bool Accepted;
        public string Dir;
        readonly Label lblDir;

        public OfferForm(Offer o, string defaultDir)
        {
            Dir = defaultDir ?? "";
            AutoScaleMode = AutoScaleMode.None;
            FormBorderStyle = FormBorderStyle.FixedDialog;
            StartPosition = FormStartPosition.CenterParent;
            MaximizeBox = false;
            MinimizeBox = false;
            ShowInTaskbar = false;
            BackColor = T.Panel;
            ForeColor = T.Text;
            Font = T.F(9.2f, false);
            ClientSize = new Size(T.P(460), T.P(396));
            Text = o.from_name + " 想发送文件";

            long total = 0;
            foreach (var f in o.files) total += f.size;

            var info = new Label
            {
                Text = T.OsLabel(o.from_os) + " · " + o.from_ip + "\r\n" + o.files.Count + " 个文件，共 " + T.HumanSize(total),
                ForeColor = T.Muted,
                BackColor = Color.Transparent,
                Bounds = new Rectangle(T.P(24), T.P(18), T.P(412), T.P(44))
            };
            Controls.Add(info);

            var sb = new StringBuilder();
            int n = 0;
            foreach (var f in o.files)
            {
                if (n++ >= 8) { sb.AppendLine("…等 " + o.files.Count + " 个文件"); break; }
                sb.AppendLine(f.name + "    ·    " + T.HumanSize(f.size));
            }
            var list = new Label
            {
                Text = sb.ToString(),
                ForeColor = T.Text,
                BackColor = Color.Transparent,
                Bounds = new Rectangle(T.P(26), T.P(72), T.P(410), T.P(186))
            };
            Controls.Add(list);

            var box = new Panel
            {
                BackColor = T.Panel2,
                Bounds = new Rectangle(T.P(20), T.P(268), T.P(420), T.P(58))
            };
            Controls.Add(box);
            var cap = new Label
            {
                Text = "保存到",
                ForeColor = T.Muted2,
                BackColor = Color.Transparent,
                Font = T.F(7.4f, false),
                Bounds = new Rectangle(T.P(12), T.P(6), T.P(60), T.P(16))
            };
            box.Controls.Add(cap);
            lblDir = new Label
            {
                Text = Dir,
                ForeColor = T.Text,
                BackColor = Color.Transparent,
                AutoEllipsis = true,
                Bounds = new Rectangle(T.P(12), T.P(26), T.P(300), T.P(20))
            };
            box.Controls.Add(lblDir);
            var pick = new FlatBtn
            {
                Text = "更改…",
                BackColor = T.Panel,
                ForeColor = T.Accent,
                Bounds = new Rectangle(T.P(328), T.P(16), T.P(80), T.P(26))
            };
            pick.Click += delegate { PickDir(); };
            box.Controls.Add(pick);

            var reject = new FlatBtn
            {
                Text = "拒绝",
                BackColor = T.Panel2,
                ForeColor = T.Muted,
                Bounds = new Rectangle(T.P(240), T.P(342), T.P(84), T.P(36))
            };
            reject.Click += delegate { Accepted = false; DialogResult = DialogResult.Cancel; Close(); };
            Controls.Add(reject);

            var accept = new FlatBtn
            {
                Text = "接收",
                BackColor = T.Accent,
                ForeColor = Color.White,
                Bounds = new Rectangle(T.P(336), T.P(342), T.P(84), T.P(36))
            };
            accept.Click += delegate { Accepted = true; DialogResult = DialogResult.OK; Close(); };
            Controls.Add(accept);
        }

        void PickDir()
        {
            using (var dlg = new FolderBrowserDialog())
            {
                dlg.Description = "选择接收的文件保存到哪个文件夹";
                dlg.ShowNewFolderButton = true;
                if (!string.IsNullOrEmpty(Dir) && Directory.Exists(Dir)) dlg.SelectedPath = Dir;
                if (dlg.ShowDialog(this) == DialogResult.OK && !string.IsNullOrEmpty(dlg.SelectedPath))
                {
                    Dir = dlg.SelectedPath;
                    lblDir.Text = Dir;
                }
            }
        }
    }
    // ==================== 设置窗口 ====================

    class SettingsForm : Form
    {
        readonly Core core;
        TextBox txtName, txtPort, txtTimeout, txtMulticast, txtProxy;
        Label labDir, labPath;
        CheckBox chkAutoRecv, chkAutoDisc, chkBypass;
        ComboBox cbProxy;
        string dir = "";

        public SettingsForm(Core core)
        {
            this.core = core;
            AutoScaleMode = AutoScaleMode.None;
            FormBorderStyle = FormBorderStyle.FixedDialog;
            StartPosition = FormStartPosition.CenterParent;
            MaximizeBox = false;
            MinimizeBox = false;
            ShowInTaskbar = false;
            BackColor = T.Bg;
            ForeColor = T.Text;
            Font = T.F(9.2f, false);
            ClientSize = new Size(T.P(500), T.P(624));
            Text = "快鸽 · 设置";
            Build();
            Load += delegate { Reload(); };
        }

        /// 绝对定位的小工具：逻辑坐标统一走 T.P 缩放
        Label L(string s2, int x, int y, int w, float size, Color c)
        {
            var l = new Label
            {
                Text = s2,
                ForeColor = c,
                BackColor = Color.Transparent,
                Font = T.F(size, false),
                Bounds = new Rectangle(T.P(x), T.P(y), T.P(w), T.P(20)),
                AutoSize = false
            };
            Controls.Add(l);
            return l;
        }

        TextBox TB(int x, int y, int w, int h)
        {
            var t = new TextBox
            {
                Bounds = new Rectangle(T.P(x), T.P(y), T.P(w), T.P(h)),
                BackColor = T.Panel2,
                ForeColor = T.Text,
                BorderStyle = BorderStyle.FixedSingle,
                Font = T.F(9.2f, false)
            };
            Controls.Add(t);
            return t;
        }

        CheckBox CK(string text, int x, int y, int w)
        {
            var c = new CheckBox
            {
                Text = text,
                ForeColor = T.Muted,
                BackColor = Color.Transparent,
                Font = T.F(8.9f, false),
                Bounds = new Rectangle(T.P(x), T.P(y), T.P(w), T.P(22)),
                AutoSize = false
            };
            Controls.Add(c);
            return c;
        }

        Button Btn(string text, int x, int y, int w, int h, EventHandler h2, bool primary)
        {
            var b = new Button
            {
                Text = text,
                Bounds = new Rectangle(T.P(x), T.P(y), T.P(w), T.P(h)),
                FlatStyle = FlatStyle.Flat,
                BackColor = primary ? T.Accent : T.Panel2,
                ForeColor = primary ? Color.White : T.Text,
                Font = T.F(9.2f, false)
            };
            b.FlatAppearance.BorderSize = 0;
            b.Click += h2;
            Controls.Add(b);
            return b;
        }

        void Section(string title, int y)
        {
            L(title, 24, y, 200, 8.6f, T.Muted2);
            var line = new Panel { BackColor = T.Line, Bounds = new Rectangle(T.P(24), T.P(y + 20), T.P(452), T.P(1)) };
            Controls.Add(line);
        }

        void Build()
        {
            // 行距统一：分组标题 → 分隔线 → 首个控件 之间各留 8px，避免控件压线
            var head = L("设置", 24, 14, 200, 12.6f, T.Text);
            head.Font = T.F(12.6f, true);

            labPath = L("配置文件：—", 24, 42, 452, 8.4f, T.Muted2);

            Section("基本", 72);
            L("机器名称", 24, 103, 92, 9.2f, T.Muted);
            txtName = TB(120, 100, 340, 24);

            L("监听端口", 24, 137, 92, 9.2f, T.Muted);
            txtPort = TB(120, 134, 90, 24);
            L("1024－65535，改动后下次启动生效", 218, 137, 300, 8.4f, T.Muted2);

            Section("接收", 172);
            L("接收目录", 24, 203, 92, 9.2f, T.Muted);
            labDir = L("（默认下载目录）", 120, 203, 240, 9.0f, T.Text);
            Btn("选择…", 372, 197, 80, 26, PickDir, false);

            chkAutoRecv = CK("自动接收，不再每次确认", 120, 233, 340);
            L("确认超时", 24, 267, 92, 9.2f, T.Muted);
            txtTimeout = TB(120, 264, 70, 24);
            L("秒，超时未回应视为拒绝", 198, 267, 280, 8.4f, T.Muted2);

            Section("发现", 302);
            chkAutoDisc = CK("自动发现局域网设备（关闭后只能手动添加）", 120, 330, 340);
            L("组播地址", 24, 366, 92, 9.2f, T.Muted);
            txtMulticast = TB(120, 363, 170, 24);
            L("主机:端口，默认 239.255.77.77:8777", 298, 366, 260, 8.4f, T.Muted2);

            Section("网络代理", 400);
            L("代理模式", 24, 435, 92, 9.2f, T.Muted);
            cbProxy = new ComboBox
            {
                Bounds = new Rectangle(T.P(120), T.P(430), T.P(150), T.P(28)),
                DropDownStyle = ComboBoxStyle.DropDownList,
                FlatStyle = FlatStyle.Flat,
                BackColor = T.Panel2,
                ForeColor = T.Text,
                Font = T.F(9.2f, false)
            };
            cbProxy.Items.AddRange(new object[] { "不使用代理", "跟随系统", "自定义" });
            cbProxy.SelectedIndex = 0;
            cbProxy.SelectedIndexChanged += delegate { ProxyEnabled(); };
            Controls.Add(cbProxy);

            L("代理地址", 24, 474, 92, 9.2f, T.Muted);
            txtProxy = TB(120, 471, 300, 24);
            L("支持 http / https / socks5 / socks5h", 120, 499, 300, 8.4f, T.Muted2);
            chkBypass = CK("局域网内地址始终直连（推荐）", 120, 523, 340);

            L("设备发现走 UDP 组播，不受代理影响；代理只作用于发送方向。", 120, 551, 400, 8.2f, T.Muted2);
            L("同网段、回环与 .local 主机名始终直连。", 120, 568, 400, 8.2f, T.Muted2);

            Btn("取消", 296, 580, 80, 28, delegate { Close(); }, false);
            Btn("保存", 388, 580, 80, 28, Save, true);
        }

        void ProxyEnabled()
        {
            txtProxy.ReadOnly = cbProxy.SelectedIndex != 2;
            txtProxy.ForeColor = cbProxy.SelectedIndex == 2 ? T.Text : T.Muted2;
        }

        static Dictionary<string, object> Obj(Dictionary<string, object> d, string k)
        {
            if (d == null || !d.ContainsKey(k)) return null;
            return d[k] as Dictionary<string, object>;
        }

        static string S(Dictionary<string, object> d, string k, string def)
        {
            if (d == null || !d.ContainsKey(k) || d[k] == null) return def;
            return d[k].ToString();
        }

        static bool B(Dictionary<string, object> d, string k, bool def)
        {
            if (d == null || !d.ContainsKey(k) || d[k] == null) return def;
            try { return Convert.ToBoolean(d[k]); } catch { return def; }
        }

        static int I(Dictionary<string, object> d, string k, int def)
        {
            if (d == null || !d.ContainsKey(k) || d[k] == null) return def;
            try { return Convert.ToInt32(d[k]); } catch { return def; }
        }

        void Reload()
        {
            var r = core.Get("/api/config");
            if (r == null) return;
            var cfg = Obj(r, "config") ?? new Dictionary<string, object>();
            var eff = Obj(r, "effective") ?? new Dictionary<string, object>();

            string nm = S(cfg, "name", "");
            txtName.Text = nm != "" ? nm : S(eff, "name", "");
            txtPort.Text = I(cfg, "port", 8778).ToString();
            dir = S(cfg, "save_dir", "");
            labDir.Text = dir == "" ? "（默认下载目录）" : dir;
            chkAutoRecv.Checked = B(cfg, "auto_accept", false);
            txtTimeout.Text = I(cfg, "ask_timeout", 120).ToString();
            chkAutoDisc.Checked = B(cfg, "auto_discover", true);
            txtMulticast.Text = S(cfg, "multicast_addr", "239.255.77.77:8777");

            var px = Obj(cfg, "proxy");
            string mode = S(px, "mode", "none");
            cbProxy.SelectedIndex = mode == "system" ? 1 : (mode == "custom" ? 2 : 0);
            txtProxy.Text = S(px, "url", "");
            chkBypass.Checked = B(px, "bypass_lan", true);

            string src = S(r, "config_source", "default");
            labPath.Text = "配置文件：" + S(r, "config_path", "") + (src == "file" ? "" : "（尚未创建，保存后生成）");
            ProxyEnabled();
        }

        void PickDir(object s2, EventArgs e)
        {
            using (var d = new FolderBrowserDialog())
            {
                d.Description = "选择接收到的文件保存到哪个目录";
                if (dir != "" && Directory.Exists(dir)) d.SelectedPath = dir;
                if (d.ShowDialog(this) == DialogResult.OK)
                {
                    dir = d.SelectedPath;
                    labDir.Text = dir;
                }
            }
        }

        void Save(object s2, EventArgs e)
        {
            int port, timeout;
            if (!int.TryParse(txtPort.Text.Trim(), out port) || port < 1024 || port > 65535)
            {
                MessageBox.Show(this, "端口需要在 1024–65535 之间", "快鸽设置");
                return;
            }
            if (!int.TryParse(txtTimeout.Text.Trim(), out timeout) || timeout <= 0) timeout = 120;
            if (timeout > 3600) timeout = 3600;

            string[] modes = { "none", "system", "custom" };
            var cfg = new Dictionary<string, object>();
            cfg["name"] = txtName.Text.Trim();
            cfg["port"] = port;
            cfg["save_dir"] = dir;
            cfg["auto_accept"] = chkAutoRecv.Checked;
            cfg["ask_timeout"] = timeout;
            cfg["auto_discover"] = chkAutoDisc.Checked;
            cfg["multicast_addr"] = txtMulticast.Text.Trim();
            var px = new Dictionary<string, object>();
            px["mode"] = modes[Math.Max(0, Math.Min(2, cbProxy.SelectedIndex))];
            px["url"] = txtProxy.Text.Trim();
            px["bypass_lan"] = chkBypass.Checked;
            cfg["proxy"] = px;

            var body = new Dictionary<string, object>();
            body["config"] = cfg;
            body["save"] = true;

            var res = Task.Run(delegate { return core.Post("/api/config", body, 10); }).Result;
            if (res == null)
            {
                MessageBox.Show(this, "保存失败：内核没有响应", "快鸽设置");
                return;
            }
            string err = S(res, "error", "");
            if (err != "")
            {
                MessageBox.Show(this, "保存失败：" + err, "快鸽设置");
                return;
            }
            DialogResult = DialogResult.OK;
            Close();
        }
    }

    class MainForm : Form
    {
        readonly Core core = new Core();

        string selfID = "", selfName = "", selfOS = "windows";
        List<string> selfIPs = new List<string>();

        List<Peer> peers = new List<Peer>();
        Peer selected;
        List<SendItem> queue = new List<SendItem>();
        bool sending;
        string lastOfferID;
        // 同一时刻只处理一个接收请求：0 空闲，1 正在弹窗/处理中。
        // 否则连续两次轮询各弹一个窗口，用户会看到叠在一起的确认框。
        int offerBusy;

        Label labSelfName, labSelfAddr, labOnline, labTarget, labProgress;
        FlowLayoutPanel peerList, queueList, fileList;
        DropZone drop;
        FlatBtn btnSend, btnQuit, btnSettings;
        Panel barTrack, barFill;
        CheckBox chkAuto;
        Label labEmpty;
        Card side, recv;
        Panel header;
        Card logo;
        Label title, sub, sideTitle, recvTitle;
        FlatBtn addBtn, openBtn;

        const int Pad = 22, HeaderH = 64, SideW = 280;

        public MainForm()
        {
            Text = "快鸽 · 局域网快传";
            BackColor = T.Bg;
            ForeColor = T.Text;
            Font = T.F(9.2f, false);
            DoubleBuffered = true;
            AutoScaleMode = AutoScaleMode.None;
            StartPosition = FormStartPosition.CenterScreen;
            KeyPreview = true;

            var wa = Screen.PrimaryScreen.WorkingArea;
            float s = T.S <= 0 ? 1f : T.S;
            int cw = Math.Min(1200, (int)(wa.Width / s * 0.9f));
            int chh = Math.Min(820, (int)(wa.Height / s * 0.87f));
            MinimumSize = new Size((int)(940 * s), (int)(640 * s));
            ClientSize = new Size((int)(Math.Max(940, cw) * s), (int)(Math.Max(640, chh) * s));

            BuildUi();

            Load += delegate
            {
                string nm = Environment.MachineName;
                if (!core.Boot(nm)) { Close(); return; }
                StartTimers();
            };
            FormClosing += delegate { core.Shutdown(); };
        }

        void BuildUi()
        {
            // ---------- 顶栏 ----------
            header = new Panel { BackColor = T.Bg };

            logo = new Card { Radius = 9, FillColor = T.Accent, BorderColor = Color.Empty };
            var logoIcon = new Label
            {
                Text = "\uE8A8",
                Font = T.Icon(13f),
                ForeColor = Color.White,
                BackColor = Color.Transparent,
                TextAlign = ContentAlignment.MiddleCenter,
                Dock = DockStyle.Fill
            };
            logo.Controls.Add(logoIcon);

            title = MkLabel("快鸽", 13.5f, true, T.Text);
            sub = MkLabel("局域网文件快传", 8.9f, false, T.Muted2);

            btnSettings = new FlatBtn
            {
                Text = "",
                BackColor = Color.Transparent,
                ForeColor = T.Muted2,
                Font = T.Icon(12f),
                TabStop = false
            };
            btnSettings.Click += delegate { OpenSettings(); };
            var sp = new Label
            {
                Text = "\uE713",
                Font = T.Icon(11f),
                ForeColor = T.Muted2,
                BackColor = Color.Transparent,
                TextAlign = ContentAlignment.MiddleCenter,
                Dock = DockStyle.Fill
            };
            btnSettings.Controls.Add(sp);

            btnQuit = new FlatBtn
            {
                Text = "",
                BackColor = Color.Transparent,
                ForeColor = T.Muted2,
                Font = T.Icon(12f),
                TabStop = false
            };
            btnQuit.Click += delegate { Close(); };
            var qp = new Label
            {
                Text = "\uE7E8",
                Font = T.Icon(11f),
                ForeColor = T.Muted2,
                BackColor = Color.Transparent,
                TextAlign = ContentAlignment.MiddleCenter,
                Dock = DockStyle.Fill
            };
            btnQuit.Controls.Add(qp);

            labOnline = MkLabel("0 台在线", 8.9f, false, T.Ok);
            labOnline.TextAlign = ContentAlignment.MiddleRight;
            labSelfAddr = MkLabel("—", 8.9f, false, T.Muted);
            labSelfAddr.TextAlign = ContentAlignment.MiddleRight;
            labSelfName = MkLabel("—", 9.6f, false, T.Text);
            labSelfName.TextAlign = ContentAlignment.MiddleRight;

            header.Controls.Add(logo);
            header.Controls.Add(title);
            header.Controls.Add(sub);
            header.Controls.Add(labSelfName);
            header.Controls.Add(labSelfAddr);
            header.Controls.Add(labOnline);
            header.Controls.Add(btnQuit);

            // ---------- 左侧 ----------
            side = new Card { Radius = 12 };
            sideTitle = MkLabel("附近设备", 8.9f, false, T.Muted2);

            peerList = new FlowLayoutPanel
            {
                FlowDirection = FlowDirection.TopDown,
                WrapContents = false,
                AutoScroll = true,
                BackColor = T.Panel,
                Padding = new Padding(6, 4, 6, 4)
            };

            addBtn = new FlatBtn
            {
                Text = "＋ 手动添加设备",
                BackColor = Color.Transparent,
                ForeColor = T.Muted,
                Font = T.F(9.2f, false)
            };
            addBtn.Click += delegate { AddPeerDialog(); };

            side.Controls.Add(sideTitle);
            side.Controls.Add(peerList);
            side.Controls.Add(addBtn);

            // ---------- 右侧 ----------
            drop = new DropZone();
            drop.FilesIn += delegate (object s2, DragEventArgs e)
            {
                Enqueue((string[])e.Data.GetData(DataFormats.FileDrop));
            };
            drop.Clicked += delegate { PickFiles(); };

            queueList = new FlowLayoutPanel
            {
                FlowDirection = FlowDirection.TopDown,
                WrapContents = false,
                AutoScroll = true,
                BackColor = T.Bg
            };

            labTarget = MkLabel("先选择左侧设备，再拖入文件", 9.2f, false, T.Muted);

            btnSend = new FlatBtn { Text = "发送", Enabled = false };
            btnSend.Click += delegate { DoSend(); };

            barTrack = new Panel { BackColor = Color.FromArgb(30, 36, 48), Visible = false };
            barFill = new Panel { BackColor = T.Accent };
            barTrack.Controls.Add(barFill);

            labProgress = MkLabel("", 8.9f, false, T.Muted);

            recv = new Card { Radius = 12 };
            recvTitle = MkLabel("接收的文件", 9.6f, false, T.Text);

            chkAuto = new CheckBox
            {
                Text = "自动接收",
                ForeColor = T.Muted,
                BackColor = Color.Transparent,
                Font = T.F(8.9f, false),
                AutoSize = true
            };
            chkAuto.CheckedChanged += delegate
            {
                bool v = chkAuto.Checked;
                Task.Run(delegate
                {
                    var dd = new Dictionary<string, object>();
                    dd["auto_accept"] = v;
                    core.Post("/api/config", dd, 5);
                });
            };

            openBtn = new FlatBtn
            {
                Text = "打开目录",
                BackColor = Color.Transparent,
                ForeColor = T.Muted,
                Font = T.F(8.9f, false)
            };
            openBtn.Click += delegate
            {
                Task.Run(delegate { core.Post("/api/reveal", new Dictionary<string, object>(), 5); });
            };

            fileList = new FlowLayoutPanel
            {
                FlowDirection = FlowDirection.TopDown,
                WrapContents = false,
                AutoScroll = true,
                BackColor = T.Panel
            };

            labEmpty = MkLabel("还没有收到文件", 8.9f, false, T.Muted2);
            labEmpty.TextAlign = ContentAlignment.MiddleCenter;

            recv.Controls.Add(labEmpty);
            recv.Controls.Add(recvTitle);
            recv.Controls.Add(chkAuto);
            recv.Controls.Add(openBtn);
            recv.Controls.Add(fileList);

            Controls.Add(header);
            Controls.Add(side);
            Controls.Add(drop);
            Controls.Add(queueList);
            Controls.Add(labTarget);
            Controls.Add(btnSend);
            Controls.Add(barTrack);
            Controls.Add(labProgress);
            Controls.Add(recv);

            Resize += delegate { LayoutAll(); };
            LayoutAll();
        }

        // 所有坐标以 96 DPI 的逻辑像素书写，经 T.P() 换算成当前 DPI 的物理像素
        void LayoutAll()
        {
            int W = ClientSize.Width, H = ClientSize.Height;
            int pad = T.P(Pad), hh = T.P(HeaderH), sw = T.P(SideW);

            header.SetBounds(0, 0, W, hh);

            logo.SetBounds(pad, T.P(15), T.P(34), T.P(34));
            title.SetBounds(pad + T.P(44), T.P(10), T.P(220), T.P(28));
            sub.SetBounds(pad + T.P(45), T.P(39), T.P(220), T.P(22));

            LayoutHeader(header);

            side.SetBounds(pad, hh + T.P(8), sw, H - hh - T.P(30));
            sideTitle.SetBounds(T.P(14), T.P(12), T.P(140), T.P(22));
            peerList.SetBounds(T.P(6), T.P(38), side.Width - T.P(12), side.Height - T.P(38) - T.P(50));
            addBtn.SetBounds(T.P(8), side.Height - T.P(46), side.Width - T.P(16), T.P(36));

            int mx = pad + sw + T.P(16);
            int mw = W - mx - pad;
            if (mw < T.P(200)) mw = T.P(200);
            int yTop = hh + T.P(8);

            drop.SetBounds(mx, yTop, mw, T.P(158));
            queueList.SetBounds(mx, yTop + T.P(166), mw, T.P(96));
            labTarget.SetBounds(mx + T.P(2), yTop + T.P(270), mw - T.P(112), T.P(26));
            btnSend.SetBounds(mx + mw - T.P(92), yTop + T.P(268), T.P(92), T.P(30));
            barTrack.SetBounds(mx, yTop + T.P(304), mw, T.P(6));
            barFill.SetBounds(0, 0, barFill.Width, T.P(6));
            labProgress.SetBounds(mx, yTop + T.P(314), mw, T.P(22));

            int recvTop = yTop + T.P(344);
            recv.SetBounds(mx, recvTop, mw, H - recvTop - pad);
            recvTitle.SetBounds(T.P(16), T.P(12), T.P(150), T.P(24));
            chkAuto.Location = new Point(recv.Width - T.P(252), T.P(14));
            openBtn.SetBounds(recv.Width - T.P(114), T.P(12), T.P(100), T.P(28));
            fileList.SetBounds(T.P(6), T.P(44), recv.Width - T.P(12), recv.Height - T.P(52));
            labEmpty.SetBounds(T.P(6), T.P(64), recv.Width - T.P(12), T.P(30));

            if (Environment.GetEnvironmentVariable("QP_LAYOUT_DUMP") == "1")
            {
                var sb = new System.Text.StringBuilder();
                sb.AppendLine("DPI S=" + T.S + " ClientSize=" + ClientSize.Width + "x" + ClientSize.Height);
                sb.AppendLine("side=" + side.Bounds + " recv=" + recv.Bounds + " recv.Width=" + recv.Width);
                sb.AppendLine("btnSend=" + btnSend.Bounds + " openBtn=" + openBtn.Bounds + " chkAuto=" + chkAuto.Bounds);
                sb.AppendLine("addBtn=" + addBtn.Bounds + " queueList=" + queueList.Bounds);
                Action<Control,int> walk = null;
                walk = delegate(Control c, int d) {
                    string pad2 = new string(' ', d * 2);
                    string tx = "";
                    var lb = c as Label; if (lb != null) tx = " \"" + lb.Text + "\"";
                    var ck = c as CheckBox; if (ck != null) tx = " \"" + ck.Text + "\"";
                    var bt = c as Button; if (bt != null) tx = " [" + bt.Text + "]";
                    sb.AppendLine(pad2 + c.GetType().Name + " " + c.Bounds + " vis=" + c.Visible + " bg=" + c.BackColor.ToArgb().ToString("X8") + tx);
                    foreach (Control cc in c.Controls) walk(cc, d + 1);
                };
                walk(recv, 0);
                System.IO.File.WriteAllText(System.IO.Path.Combine(System.IO.Path.GetTempPath(), "qp-layout-win.txt"), sb.ToString());
            }        }

        void LayoutHeader(Panel header)
        {
            float sc = T.S <= 0 ? 1f : T.S;
            int w = ClientSize.Width;
            int x = w - (int)(Pad * sc) - (int)(34 * sc);
            btnQuit.SetBounds(x, (int)(15 * sc), (int)(34 * sc), (int)(34 * sc));
            x -= (int)(40 * sc);
            btnSettings.SetBounds(x, (int)(15 * sc), (int)(34 * sc), (int)(34 * sc));
            x -= (int)(8 * sc);
            labOnline.SetBounds(x - (int)(96 * sc), (int)(22 * sc), (int)(96 * sc), (int)(24 * sc));
            x -= (int)(104 * sc);
            labSelfAddr.SetBounds(x - (int)(180 * sc), (int)(22 * sc), (int)(180 * sc), (int)(24 * sc));
            x -= (int)(188 * sc);
            labSelfName.SetBounds(x - (int)(220 * sc), (int)(22 * sc), (int)(220 * sc), (int)(24 * sc));
        }


        // 把整棵控件树的逻辑坐标与字号统一乘以 DPI 比例
        static void ScaleTree(Control root, float s)
        {
            if (s == 1f) return;
            foreach (Control c in root.Controls)
            {
                Rectangle b = c.Bounds;
                c.Bounds = new Rectangle((int)Math.Round(b.X * s), (int)Math.Round(b.Y * s),
                                         Math.Max(1, (int)Math.Round(b.Width * s)),
                                         Math.Max(1, (int)Math.Round(b.Height * s)));
                Font f2 = c.Font;
                if (f2 != null) c.Font = new Font(f2.FontFamily, f2.Size * s, f2.Style, f2.Unit);
                ScaleTree(c, s);
            }
        }
        static Label MkLabel(string text, float size, bool bold, Color c)
        {
            var l = new Label
            {
                Text = text,
                Font = T.F(size, bold),
                ForeColor = c,
                BackColor = Color.Transparent,
                AutoEllipsis = true,
                UseCompatibleTextRendering = true
            };
            return l;
        }

        // ---------- 轮询 ----------

        void StartTimers()
        {
            var t1 = new System.Windows.Forms.Timer { Interval = 1500 };
            t1.Tick += delegate { RefreshPeers(); };
            t1.Start();

            var t2 = new System.Windows.Forms.Timer { Interval = 2000 };
            t2.Tick += delegate { RefreshFiles(); };
            t2.Start();

            var t3 = new System.Windows.Forms.Timer { Interval = 1200 };
            t3.Tick += delegate { CheckOffers(); };
            t3.Start();

            RefreshPeers();
            RefreshFiles();
            RefreshConfig();
        }

        void RefreshPeers()
        {
            Task.Run(delegate
            {
                var d = core.Get("/api/peers");
                if (d == null) return;
                var peersArr = new List<Peer>();
                if (d.ContainsKey("peers"))
                {
                    foreach (var m in AsDictList(d["peers"]))
                    {
                        var p = new Peer
                        {
                            id = Str(m, "id"),
                            name = Str(m, "name"),
                            ip = Str(m, "ip"),
                            os = Str(m, "os"),
                            port = (int)Num(m, "port"),
                            manual = m.ContainsKey("manual") && m["manual"] is bool && (bool)m["manual"]
                        };
                        peersArr.Add(p);
                    }
                }
                var self = d.ContainsKey("self") ? d["self"] as Dictionary<string, object> : null;
                var ips = new List<string>();
                string sid = "", sname = "", sos = "";
                int sport = 0;
                if (self != null)
                {
                    sid = Str(self, "id");
                    sname = Str(self, "name");
                    sos = Str(self, "os");
                    sport = (int)Num(self, "port");
                    if (self.ContainsKey("ips")) ips = AsStringList(self["ips"]);
                }

                BeginInvoke((Action)delegate
                {
                    peers = peersArr;
                    if (self != null)
                    {
                        selfID = sid; selfName = sname; selfOS = sos;
                        selfIPs = ips;
                        labSelfName.Text = sname;

                        string lan = PickLanIp(ips);
                        labSelfAddr.Text = (lan ?? "127.0.0.1") + ":" + sport;
                    }
                    labOnline.Text = peers.Count + " 台在线";

                    if (selected != null && !peers.Any(delegate (Peer x) { return x.id == selected.id; }))
                        selected = null;
                    if (selected == null && peers.Count > 0 && peerList.Controls.Count == 0)
                        selected = peers[0];

                    RenderPeers();
                    UpdateSendState();
                });
            });
        }

        /// 兼容 JavaScriptSerializer 可能返回 object[] 或 ArrayList 的情况
        static List<Dictionary<string, object>> AsDictList(object o)
        {
            var res = new List<Dictionary<string, object>>();
            var ie = o as System.Collections.IEnumerable;
            if (ie == null) return res;
            foreach (var x in ie)
            {
                var m = x as Dictionary<string, object>;
                if (m != null) res.Add(m);
            }
            return res;
        }

        static List<string> AsStringList(object o)
        {
            var res = new List<string>();
            var ie = o as System.Collections.IEnumerable;
            if (ie == null) return res;
            foreach (var x in ie)
            {
                if (x != null) res.Add(x.ToString());
            }
            return res;
        }

        /// 从候选地址中挑一个最像"真实局域网"的：优先与默认网关同网段，其次非虚拟网卡
        static string PickLanIp(List<string> ips)
        {
            var valid = new List<string>();
            foreach (var ip in ips)
            {
                if (string.IsNullOrEmpty(ip)) continue;
                if (ip.StartsWith("127.") || ip.StartsWith("169.254.")) continue;
                if (ip.Contains(":")) continue;
                valid.Add(ip);
            }
            if (valid.Count == 0) return ips.Count > 0 ? ips[0] : null;

            try
            {
                foreach (var ni in System.Net.NetworkInformation.NetworkInterface.GetAllNetworkInterfaces())
                {
                    if (ni.OperationalStatus != System.Net.NetworkInformation.OperationalStatus.Up) continue;
                    var props = ni.GetIPProperties();
                    bool hasGw = false;
                    foreach (var gw in props.GatewayAddresses)
                    {
                        if (gw.Address != null && !gw.Address.ToString().StartsWith("0.")) { hasGw = true; break; }
                    }
                    if (!hasGw) continue;
                    foreach (var ua in props.UnicastAddresses)
                    {
                        var a = ua.Address.ToString();
                        if (valid.Contains(a)) return a;
                    }
                }
            }
            catch { }
            return valid[0];
        }

        static string Str(Dictionary<string, object> d, string k)
        {
            if (d == null || !d.ContainsKey(k) || d[k] == null) return "";
            return d[k].ToString();
        }

        static double Num(Dictionary<string, object> d, string k)
        {
            if (d == null || !d.ContainsKey(k) || d[k] == null) return 0;
            try { return Convert.ToDouble(d[k]); } catch { return 0; }
        }

        void RenderPeers()
        {
            peerList.SuspendLayout();
            peerList.Controls.Clear();
            if (peers.Count == 0)
            {
                var empty = MkLabel("正在搜索局域网设备…\r\n请确保其他设备上也打开了快鸽", 8.9f, false, T.Muted2);
                empty.Size = new Size(224, 64);
                empty.TextAlign = ContentAlignment.MiddleCenter;
                empty.Margin = new Padding(4, 12, 4, 4);
                peerList.Controls.Add(empty);
            }
            else
            {
                foreach (var p in peers)
                {
                    var item = new PeerItem(p);
                    item.Width = Math.Max(140, peerList.ClientSize.Width - 22);
                    item.Margin = new Padding(2, 1, 2, 1);
                    item.Selected = selected != null && selected.id == p.id;
                    var pp = p;
                    item.Picked += delegate
                    {
                        selected = (selected != null && selected.id == pp.id) ? null : pp;
                        RenderPeers();
                        UpdateSendState();
                    };
                    peerList.Controls.Add(item);
                }
            }
            peerList.ResumeLayout();
        }

        void RefreshFiles()
        {
            Task.Run(delegate
            {
                var d = core.Get("/api/files");
                if (d == null) return;
                var list = new List<FileRec>();
                if (d.ContainsKey("files"))
                {
                    foreach (var m in AsDictList(d["files"]))
                    {
                        list.Add(new FileRec
                        {
                            id = Str(m, "id"),
                            name = Str(m, "name"),
                            from = Str(m, "from"),
                            ip = Str(m, "ip"),
                            size = (long)Num(m, "size"),
                            time = (long)Num(m, "time")
                        });
                    }
                }
                BeginInvoke((Action)delegate { RenderFiles(list); });
            });
        }

        void RenderFiles(List<FileRec> list)
        {
            fileList.SuspendLayout();
            fileList.Controls.Clear();
            if (list.Count == 0)
            {
                labEmpty.Visible = true;
                labEmpty.BringToFront();
            }
            else
            {
                labEmpty.Visible = false;
                foreach (var f in list)
                {
                    var item = new FileItem(f);
                    item.Width = Math.Max(120, fileList.ClientSize.Width - 26);
                    item.Margin = new Padding(2, 1, 2, 1);
                    var ff = f;
                    item.Opened += delegate
                    {
                        var dd = new Dictionary<string, object>();
                        dd["name"] = ff.name;
                        Task.Run(delegate { core.Post("/api/reveal", dd, 5); });
                    };
                    fileList.Controls.Add(item);
                }
            }
            fileList.ResumeLayout();
        }

        void OpenSettings()
        {
            using (var f = new SettingsForm(core))
            {
                f.ShowDialog(this);
            }
            RefreshConfig();
            RefreshFiles();
        }

        void RefreshConfig()
        {
            Task.Run(delegate
            {
                var d = core.Get("/api/config");
                if (d == null) return;
                bool auto = d.ContainsKey("auto_accept") && d["auto_accept"] is bool && (bool)d["auto_accept"];
                BeginInvoke((Action)delegate { chkAuto.Checked = auto; });
            });
        }

        void CheckOffers()
        {
            if (sending) return;
            Task.Run(delegate
            {
                var d = core.Get("/api/offers");
                if (d == null) return;
                if (!d.ContainsKey("offers")) return;
                var ol = AsDictList(d["offers"]);
                if (ol.Count == 0) return;
                var m = ol[0];
                string oid = Str(m, "offer_id");
                if (string.IsNullOrEmpty(oid) || oid == lastOfferID) return;
                if (System.Threading.Interlocked.CompareExchange(ref offerBusy, 1, 0) != 0) return;
                lastOfferID = oid;

                var off = new Offer
                {
                    offer_id = oid,
                    from_name = Str(m, "from_name"),
                    from_os = Str(m, "from_os"),
                    from_ip = Str(m, "from_ip")
                };
                if (m.ContainsKey("files"))
                {
                    foreach (var fm in AsDictList(m["files"]))
                        off.files.Add(new OfferFile { name = Str(fm, "name"), size = (long)Num(fm, "size") });
                }
                BeginInvoke((Action)delegate { ShowOffer(off); });
            });
        }

        void ShowOffer(Offer o)
        {
            try { ShowOfferCore(o); }
            finally { System.Threading.Interlocked.Exchange(ref offerBusy, 0); }
        }

        void ShowOfferCore(Offer o)
        {
            // 默认保存位置取内核当前配置，用户可在确认前改成别的目录
            string defDir = "";
            try
            {
                var cfg = core.Get("/api/config");
                if (cfg != null && cfg.ContainsKey("dir")) defDir = Str(cfg, "dir");
            }
            catch { }

            string oid = o.offer_id;
            bool accept;
            string dir;
            using (var f = new OfferForm(o, defDir))
            {
                f.ShowDialog(this);
                accept = f.Accepted;
                dir = f.Dir;
            }

            Task.Run(delegate
            {
                var d = new Dictionary<string, object>();
                d["offer_id"] = oid;
                d["action"] = accept ? "accept" : "reject";
                if (accept && !string.IsNullOrEmpty(dir)) d["dir"] = dir;
                core.Post("/api/decision", d, 10);
                Thread.Sleep(800);
                lastOfferID = null;
            });
        }

        // ---------- 队列 ----------

        void PickFiles()
        {
            using (var dlg = new OpenFileDialog { Multiselect = true, Title = "选择要发送的文件" })
            {
                if (dlg.ShowDialog(this) == DialogResult.OK) Enqueue(dlg.FileNames);
            }
        }

        void Enqueue(string[] paths)
        {
            if (paths == null) return;
            foreach (var p in paths)
            {
                if (Directory.Exists(p))
                {
                    // 目录递归展开，相对路径以「目录名/子路径」的形式保留层级
                    string dirName = System.IO.Path.GetFileName(p.TrimEnd('\\', '/'));
                    if (string.IsNullOrEmpty(dirName)) dirName = new DirectoryInfo(p).Name;
                    try
                    {
                        foreach (var f in Directory.GetFiles(p, "*", SearchOption.AllDirectories))
                        {
                            string sub = f.Substring(p.TrimEnd('\\', '/').Length).TrimStart('\\', '/');
                            string rel = (dirName + "/" + sub).Replace('\\', '/');
                            long sz = 0;
                            try { sz = new FileInfo(f).Length; } catch { }
                            queue.Add(new SendItem(f, rel, sz) { Root = dirName });
                        }
                    }
                    catch { }
                }
                else if (File.Exists(p))
                {
                    long sz = 0;
                    try { sz = new FileInfo(p).Length; } catch { }
                    queue.Add(new SendItem(p, System.IO.Path.GetFileName(p), sz));
                }
            }
            RenderQueue();
        }

        void RenderQueue()
        {
            queueList.SuspendLayout();
            queueList.Controls.Clear();
            if (queue.Count == 0)
            {
                drop.Subtitle = "或点击选择文件 · 支持多选与文件夹";
                drop.Invalidate();
            }
            else
            {
                long total = 0;
                foreach (var it0 in queue) total += it0.Size;
                drop.Subtitle = "已选 " + queue.Count + " 个文件，共 " + T.HumanSize(total);
                drop.Invalidate();

                // 按顶层目录折叠：拖进来的一个文件夹在队列里只占一行
                var order = new List<string>();
                var groups = new Dictionary<string, List<SendItem>>();
                foreach (var q in queue)
                {
                    string key = q.Root != null ? "D:" + q.Root : "F:" + q.Abs;
                    if (!groups.ContainsKey(key)) { groups[key] = new List<SendItem>(); order.Add(key); }
                    groups[key].Add(q);
                }
                foreach (var key in order)
                {
                    var items = groups[key];
                    long gsz = 0; foreach (var x in items) gsz += x.Size;
                    bool folder = items[0].Root != null;
                    string t1 = folder ? items[0].Root : items[0].Rel;
                    string m1 = folder ? (items.Count + " 个文件 · " + T.HumanSize(gsz)) : T.HumanSize(gsz);
                    var it = new QueueItem(items[0], t1, m1, folder, folder ? items : null);
                    it.Width = Math.Max(120, queueList.ClientSize.Width - 26);
                    it.Margin = new Padding(2);
                    var grp = items;
                    it.Removed += delegate
                    {
                        foreach (var x in grp) queue.Remove(x);
                        RenderQueue();
                        UpdateSendState();
                    };
                    queueList.Controls.Add(it);
                }
            }
            queueList.ResumeLayout();
            UpdateSendState();
        }

        void UpdateSendState()
        {
            btnSend.Enabled = selected != null && queue.Count > 0 && !sending;
            if (selected != null)
            {
                labTarget.Text = "发送给 " + selected.name + " · " + selected.ip;
                labTarget.ForeColor = T.Text;
            }
            else
            {
                labTarget.Text = queue.Count == 0 ? "先选择左侧设备，再拖入文件" : "请选择接收设备";
                labTarget.ForeColor = T.Muted;
            }
        }

        void SetProgress(double p)
        {
            int w = Math.Max(0, (int)(barTrack.Width * Math.Min(1, Math.Max(0, p))));
            barFill.Width = w;
        }

        void DoSend()
        {
            if (sending || selected == null || queue.Count == 0) return;
            sending = true;
            var peer = selected;
            var files = new List<SendItem>(queue);
            long total = 1;
            foreach (var f in files) total += f.Size;

            barTrack.Visible = true;
            SetProgress(0);
            labProgress.ForeColor = T.Muted;
            labProgress.Text = "正在请求对方接收…";
            UpdateSendState();

            string myName = selfName, myID = selfID, myOS = selfOS;

            Task.Run(delegate
            {
                var kv = new List<KeyValuePair<string, long>>();
                foreach (var f in files)
                    kv.Add(new KeyValuePair<string, long>(f.Rel, f.Size));

                var offer = core.RequestOffer(peer, kv, myName, myID, myOS);
                if (offer == null || !offer.ContainsKey("status"))
                {
                    FinishSend("无法连接对方设备");
                    return;
                }
                string status = Str(offer, "status");
                if (status != "accepted")
                {
                    if (status == "rejected") FinishSend("对方拒绝接收");
                    else if (status == "expired") FinishSend("等待确认超时");
                    else FinishSend("对方未接受");
                    return;
                }
                string oid = Str(offer, "offer_id");

                // 对方是否为新版内核；老版本走 multipart，不支持目录与续传
                bool modern = Core.SupportsResume(offer);
                var resume = Core.ResumeMap(offer);
                Core.Dbg.Clear();
                Core.Dbg.AppendLine("modern=" + modern + " resume 条目=" + resume.Count);
                foreach (var kv2 in resume) Core.Dbg.AppendLine("  resume " + kv2.Key + " -> " + kv2.Value);

                long done = 0;
                int skipped = 0;
                foreach (var f in files)
                {
                    long fsz = f.Size;
                    string fn = System.IO.Path.GetFileName(f.Rel);
                    long start = 0;
                    if (modern && resume.ContainsKey(f.Rel)) start = resume[f.Rel];
                    if (start < 0) start = 0;
                    if (start > fsz) start = 0;
                    if (modern && fsz > 0 && start >= fsz)
                    {
                        done += fsz; skipped++;
                        continue;
                    }
                    long baseDone = done;
                    long st = start;
                    Action<double> cb = delegate (double p)
                    {
                        double overall = (baseDone + p * (fsz - st)) / (double)total;
                        BeginInvoke((Action)delegate
                        {
                            SetProgress(overall);
                            string tip = st > 0 ? "续传 " : "正在发送 ";
                            labProgress.Text = tip + fn + " · " + (int)(overall * 100) + "%";
                        });
                    };
                    bool ok = modern
                        ? core.UploadChunked(peer, f.Abs, f.Rel, start, oid, myName, cb)
                        : core.Upload(peer, f.Abs, oid, myName, cb);
                    if (!ok)
                    {
                        FinishSend("传输中断：" + fn + "（重新发送可续传）");
                        return;
                    }
                    done += fsz;
                }

                BeginInvoke((Action)delegate
                {
                    SetProgress(1);
                    labProgress.Text = "发送完成 · " + (files.Count - skipped) + " 个文件"
                        + (skipped > 0 ? "（" + skipped + " 个之前已收到）" : "");
                    labProgress.ForeColor = T.Ok;
                    queue.Clear();
                    RenderQueue();
                    sending = false;
                    UpdateSendState();
                    var t = new System.Windows.Forms.Timer { Interval = 2600 };
                    t.Tick += delegate
                    {
                        t.Stop(); t.Dispose();
                        barTrack.Visible = false;
                        labProgress.Text = "";
                    };
                    t.Start();
                });
            });
        }

        // ==================== 自检（QP_UI_CHECK）====================
        // =2：只验证队列里的相对路径；=3：向指定内核发送目录并等待结果
        public void StartSelfCheck(string mode, string target, string path, string outFile)
        {
            var start = new System.Windows.Forms.Timer { Interval = 400 };
            int waited = 0;
            start.Tick += delegate
            {
                if (core.Port <= 0 && waited < 60) { waited++; return; }   // 最多等 24 秒内核就绪
                start.Stop(); start.Dispose();
                var log = new System.Text.StringBuilder();
                log.AppendLine("内核端口 " + core.Port);
                try
                {
                    Enqueue(new string[] { path });
                    log.AppendLine("队列条目 " + queue.Count + " 条:");
                    foreach (var it in queue) log.AppendLine("  " + it.Rel + " | " + it.Size);

                    if (mode == "4")
                    {
                        Application.DoEvents();
                        log.AppendLine("队列控件 " + queueList.Controls.Count + " 行:");
                        foreach (Control c in queueList.Controls) log.AppendLine("  [" + c.Text + "] " + c.Bounds);
                        System.IO.File.WriteAllText(outFile, log.ToString());
                        var hold = new System.Windows.Forms.Timer { Interval = 18000 };
                        hold.Tick += delegate { hold.Stop(); hold.Dispose(); Close(); };
                        hold.Start();
                        return;
                    }

                    if (mode == "5")
                    {
                        // 打开设置窗口并停住，供截图与控件树核对
                        var sf = new SettingsForm(core);
                        sf.Show(this);
                        Application.DoEvents();
                        var sb2 = new System.Text.StringBuilder();
                        Action<Control, int> walk2 = null;
                        walk2 = delegate(Control c, int d)
                        {
                            string pad2 = new string(' ', d * 2);
                            string tx = "";
                            var lb = c as Label; if (lb != null) tx = " \"" + lb.Text + "\"";
                            var tb = c as TextBox; if (tb != null) tx = " [" + tb.Text + "]";
                            var cb = c as CheckBox; if (cb != null) tx = " <" + cb.Text + ">=" + cb.Checked;
                            var co = c as ComboBox; if (co != null) tx = " {" + co.SelectedIndex + "}";
                            var bt = c as Button; if (bt != null) tx = " (" + bt.Text + ")";
                            sb2.AppendLine(pad2 + c.GetType().Name + " " + c.Bounds + tx);
                            foreach (Control cc in c.Controls) walk2(cc, d + 1);
                        };
                        walk2(sf, 0);
                        System.IO.File.WriteAllText(outFile, log.ToString() + "\r\n--- 设置窗口 ---\r\n" + sb2.ToString());
                        var hold2 = new System.Windows.Forms.Timer { Interval = 20000 };
                        hold2.Tick += delegate { hold2.Stop(); hold2.Dispose(); Close(); };
                        hold2.Start();
                        return;
                    }

                    if (mode != "2")
                    {
                        var parts = target.Split(':');
                        selected = new Peer
                        {
                            id = "selfcheck",
                            name = "自检接收端",
                            ip = parts[0],
                            port = int.Parse(parts[1]),
                            os = "windows"
                        };
                        UpdateSendState();
                        log.AppendLine("目标 " + target + "，开始发送");
                        DoSend();

                        var watch = new System.Windows.Forms.Timer { Interval = 300 };
                        int ticks = 0;
                        string lastTip = "";
                        watch.Tick += delegate
                        {
                            ticks++;
                            if (labProgress.Text != lastTip)
                            {
                                lastTip = labProgress.Text;
                                if (lastTip != "") log.AppendLine("  " + lastTip);
                            }
                            if (sending && ticks < 800) return;   // 最多等 200 秒
                            watch.Stop(); watch.Dispose();
                            log.AppendLine(sending ? "超时未完成" : "结果: " + labProgress.Text);
                            log.AppendLine("---- 调试 ----");
                            log.Append(Core.Dbg.ToString());
                            io_Write(outFile, log.ToString());
                            Close();
                        };
                        watch.Start();
                        return;
                    }
                }
                catch (Exception ex) { log.AppendLine("异常: " + ex.Message); }
                io_Write(outFile, log.ToString());
                Close();
            };
            start.Start();
        }

        static void io_Write(string path, string text)
        {
            try { System.IO.File.WriteAllText(path, text, System.Text.Encoding.UTF8); } catch { }
        }

        void FinishSend(string msg)
        {
            BeginInvoke((Action)delegate
            {
                sending = false;
                labProgress.Text = msg;
                labProgress.ForeColor = T.Danger;
                UpdateSendState();
                var t = new System.Windows.Forms.Timer { Interval = 4000 };
                t.Tick += delegate
                {
                    t.Stop(); t.Dispose();
                    barTrack.Visible = false;
                    labProgress.Text = "";
                };
                t.Start();
            });
        }

        void AddPeerDialog()
        {
            using (var f = new Form())
            {
                f.Text = "手动添加设备";
                f.FormBorderStyle = FormBorderStyle.FixedDialog;
                f.StartPosition = FormStartPosition.CenterParent;
                f.MinimizeBox = false;
                f.MaximizeBox = false;
                f.ClientSize = new Size(380, 150);
                f.BackColor = T.Panel;
                f.ForeColor = T.Text;
                f.Font = T.F(9.2f, false);
                f.ShowInTaskbar = false;

                var lab = MkLabel("输入对方地址（设备发现被网络策略屏蔽时使用）", 8.9f, false, T.Muted);
                lab.SetBounds(18, 14, 344, 20);
                var tb = new TextBox();
                tb.SetBounds(18, 42, 344, 26);
                tb.Text = "192.168.1.10:8778";
                var ok2 = new FlatBtn { Text = "连接" };
                ok2.SetBounds(262, 90, 100, 32);
                string addr = null;
                ok2.Click += delegate
                {
                    addr = tb.Text.Trim();
                    f.Close();
                };

                f.Controls.Add(lab);
                f.Controls.Add(tb);
                f.Controls.Add(ok2);
                f.ShowDialog(this);

                if (!string.IsNullOrEmpty(addr))
                {
                    var a = addr;
                    Task.Run(delegate
                    {
                        var d = new Dictionary<string, object>();
                        d["addr"] = a;
                        var r = core.Post("/api/addpeer", d, 15);
                        bool okk = r != null && r.ContainsKey("ok") && r["ok"] is bool && (bool)r["ok"];
                        BeginInvoke((Action)delegate
                        {
                            if (okk) RefreshPeers();
                            else MessageBox.Show(this, "无法连接到该地址，请确认对方已打开快鸽", "连接失败",
                                MessageBoxButtons.OK, MessageBoxIcon.Warning);
                        });
                    });
                }
            }
        }
    }

    static class Program
    {
        [DllImport("shcore.dll", SetLastError = true)]
        static extern int SetProcessDpiAwareness(int value);

        [DllImport("user32.dll")]
        static extern bool SetProcessDPIAware();

        [STAThread]
        static void Main()
        {
            try { SetProcessDpiAwareness(2); }
            catch { try { SetProcessDPIAware(); } catch { } }

            try
            {
                using (var g = Graphics.FromHwnd(IntPtr.Zero))
                {
                    T.S = g.DpiX / 96f;
                }
            }
            catch { T.S = 1f; }
            if (T.S <= 0) T.S = 1f;

            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);

            string check = Environment.GetEnvironmentVariable("QP_UI_CHECK");
            if (!string.IsNullOrEmpty(check))
            {
                string target = Environment.GetEnvironmentVariable("QP_CHECK_TARGET") ?? "";
                string src = Environment.GetEnvironmentVariable("QP_CHECK_SRC") ?? "";
                string outFile = Environment.GetEnvironmentVariable("QP_CHECK_OUT") ?? System.IO.Path.Combine(System.IO.Path.GetTempPath(), "qp-selfcheck.txt");
                var f = new MainForm();
                f.Shown += delegate { f.StartSelfCheck(check, target, src, outFile); };
                Application.Run(f);
                return;
            }

            Application.Run(new MainForm());
        }
    }
}



