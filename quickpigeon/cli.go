package main

// 命令行模式：给没有图形界面的系统（主要是 Linux 服务器）使用。
//   qp-core ls                    列出局域网内在线设备
//   qp-core send <目标> <路径...>  发送文件或整个目录
//   qp-core files                 列出已接收的文件
//   qp-core dir                   显示接收目录
//   qp-core serve [参数]          以服务方式常驻（不打开浏览器）

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"runtime"
	"strings"
	"time"
)

// cliCommands 是会被识别为子命令的第一个参数。
var cliCommands = map[string]bool{
	"ls": true, "list": true, "send": true, "push": true,
	"files": true, "dir": true, "serve": true, "help": true,
}

func isCLICommand(args []string) bool {
	return len(args) > 0 && cliCommands[args[0]]
}

func runCLI(cmd string, args []string) {
	// 命令行同样读配置文件：qp send 走代理、用配置里的端口/名称
	LoadConfig()
	if cmd != "serve" {
		// 命令式用法下不输出内核调试日志，保持结果干净
		log.SetOutput(io.Discard)
	}
	switch cmd {
	case "help":
		printCLIHelp()
	case "ls", "list":
		cliList()
	case "send", "push":
		cliSend(args)
	case "files":
		cliFiles()
	case "dir":
		// 交给主服务逻辑处理前不做任何事
		fmt.Println(defaultSaveDir())
	case "serve":
		// serve 等价于不带子命令的常驻模式：把参数交回主流程
		os.Args = append([]string{os.Args[0]}, args...)
		main()
	}
}

func printCLIHelp() {
	fmt.Print(`快鸽 QuickPigeon ` + Version + ` 命令行

用法:
  qp-core ls                     列出局域网内在线设备
  qp-core send <目标> <路径...>   发送文件或目录（目标可写设备名或 IP:端口）
  qp-core files                  列出已接收的文件
  qp-core dir                    显示接收文件的保存目录
  qp-core serve [选项]           常驻运行（默认端口 8778）

send 的常用选项:
  -d, --dir <目录>    接收方保存位置（由本机指定，默认使用对方默认目录）
  --port <端口>       本机发送时使用的端口，默认 8778

示例:
  qp-core ls
  qp-core send 客厅电脑 ~/电影/纪录片.mp4
  qp-core send 192.168.1.20:8778 ./photos ./docs
`)
}

// newCLIApp 构造一个最小的运行体，用于发现或发送。
func newCLIApp(name string, port int) (*App, func(), error) {
	app := &App{
		selfID:  randID(8),
		saveDir: defaultSaveDir(),
		peers:   NewPeerStore(),
		offers:  make(map[string]*Offer),
		quit:    make(chan struct{}),
	}
	app.name = name
	if app.name == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			app.name = h
		} else {
			app.name = "QuickPigeon-" + app.selfID[:4]
		}
	}
	if len([]rune(app.name)) > 24 {
		app.name = string([]rune(app.name)[:24])
	}
	ln, realPort, err := listenPort(port)
	if err != nil {
		return nil, nil, err
	}
	app.port = realPort

	mux := http.NewServeMux()
	app.routes(mux)
	srv := &http.Server{Handler: withCORS(mux), ReadHeaderTimeout: 20 * time.Second}

	app.disc = NewDiscovery(app)
	app.disc.Start()
	go func() { _ = srv.Serve(ln) }()

	stop := func() {
		app.disc.SendBye()
		app.disc.Stop()
		_ = srv.Close()
	}
	return app, stop, nil
}

// cliList 起一个临时服务，等一轮发现后打印在线设备。
func cliList() {
	app, stop, err := newCLIApp("", 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败: %v\n", err)
		os.Exit(1)
	}
	defer stop()

	fmt.Print("正在搜索局域网设备")
	for i := 0; i < 3; i++ {
		time.Sleep(900 * time.Millisecond)
		fmt.Print(".")
	}
	fmt.Println()

	peers := app.peers.List()
	if len(peers) == 0 {
		fmt.Println("没有发现在线设备。请确认对方已运行快鸽，并且在同一个局域网。")
		fmt.Println("也可以直接用 IP 发送：qp-core send 192.168.1.20:8778 <路径>")
		return
	}
	fmt.Printf("发现 %d 台设备:\n\n", len(peers))
	fmt.Printf("  %-24s %-22s %s\n", "名称", "地址", "系统")
	fmt.Println("  " + strings.Repeat("-", 62))
	for _, p := range peers {
		name := p.Name
		if len([]rune(name)) > 22 {
			name = string([]rune(name)[:22])
		}
		osName := p.OS
		if p.Manual {
			osName += " (手动添加)"
		}
		fmt.Printf("  %-24s %-22s %s\n", name, fmt.Sprintf("%s:%d", p.IP, p.Port), osName)
	}
	fmt.Println()
}

// sendFile 是待发送的一条文件记录。
type sendFile struct {
	Abs  string
	Rel  string
	Size int64
}

// collectPaths 展开文件与目录，生成带相对路径的发送清单。
func collectPaths(paths []string) ([]sendFile, error) {
	var out []sendFile
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(abs)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			out = append(out, sendFile{Abs: abs, Rel: filepath.Base(abs), Size: st.Size()})
			continue
		}
		parent := filepath.Dir(abs)
		err = filepath.Walk(abs, func(fp string, fi os.FileInfo, err error) error {
			if err != nil {
				return nil // 跳过无法读取的项
			}
			if fi.IsDir() || !fi.Mode().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(parent, fp)
			if err != nil {
				rel = filepath.Join(filepath.Base(abs), fi.Name())
			}
			out = append(out, sendFile{
				Abs:  fp,
				Rel:  filepath.ToSlash(rel),
				Size: fi.Size(),
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有找到可发送的文件")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, nil
}

// resolveCLITarget 把 "设备名" 或 "ip:port" 解析成 http 基地址。
func resolveCLITarget(app *App, target string) (string, string, error) {
	if strings.Contains(target, ":") {
		host, portStr, err := net.SplitHostPort(target)
		if err != nil {
			return "", "", fmt.Errorf("地址格式不对，应为 IP:端口，例如 192.168.1.20:8778")
		}
		if _, err := strconv.Atoi(portStr); err != nil {
			return "", "", fmt.Errorf("端口不合法: %s", portStr)
		}
		return fmt.Sprintf("http://%s:%s", host, portStr), target, nil
	}
	// 纯 IP 不带端口：用默认端口
	if net.ParseIP(target) != nil {
		return fmt.Sprintf("http://%s:%d", target, 8778), fmt.Sprintf("%s:%d", target, 8778), nil
	}
	// 按名称匹配在线设备（忽略大小写）；给发现留出等待时间
	lower := strings.ToLower(target)
	deadline := time.Now().Add(6 * time.Second)
	for {
		for _, p := range app.peers.List() {
			if strings.ToLower(p.Name) == lower {
				return fmt.Sprintf("http://%s:%d", p.IP, p.Port), fmt.Sprintf("%s:%d", p.IP, p.Port), nil
			}
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	var names []string
	for _, p := range app.peers.List() {
		names = append(names, p.Name)
	}
	if len(names) > 0 {
		return "", "", fmt.Errorf("没有找到名为 %q 的设备，当前在线: %s", target, strings.Join(names, "、"))
	}
	return "", "", fmt.Errorf("没有找到设备 %q，可以用 qp-core ls 先看看有哪些设备", target)
}

func cliSend(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: qp-core send <设备名|IP:端口> <文件或目录...>")
		os.Exit(2)
	}
	target := args[0]
	paths := args[1:]

	files, err := collectPaths(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取待发送内容失败: %v\n", err)
		os.Exit(1)
	}
	var total int64
	for _, f := range files {
		total += f.Size
	}

	// 目标是名字时需要先发现设备
	app, stop, err := newCLIApp("", 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败: %v\n", err)
		os.Exit(1)
	}
	defer stop()

	base, addr, err := resolveCLITarget(app, target)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	fmt.Printf("目标 %s，共 %d 个文件 / %s\n", addr, len(files), humanSize(total))

	// 协商
	type offerFile struct {
		Name string `json:"name"`
		Path string `json:"path"`
		Size int64  `json:"size"`
		Off  int64  `json:"offset,omitempty"`
	}
	type offerReq struct {
		From  map[string]any `json:"from"`
		Files []offerFile    `json:"files"`
	}
	req := offerReq{
		From: map[string]any{
			"id": app.selfID, "name": app.name, "os": runtimeOSName(), "port": app.port,
		},
	}
	for _, f := range files {
		req.Files = append(req.Files, offerFile{Name: filepath.Base(f.Abs), Path: f.Rel, Size: f.Size})
	}
	body, _ := json.Marshal(req)
	resp, err := httpPostJSON(base+"/api/offer", body, 130*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "对方没有响应: %v\n", err)
		os.Exit(1)
	}
	var off struct {
		OK      bool   `json:"ok"`
		OfferID string `json:"offer_id"`
		Error   string `json:"error"`
		Files   []struct {
			Path   string `json:"path"`
			Offset int64  `json:"offset"`
		} `json:"files"`
	}
	if err := json.Unmarshal(resp, &off); err != nil {
		fmt.Fprintf(os.Stderr, "解析响应失败: %v\n", err)
		os.Exit(1)
	}
	if !off.OK {
		msg := off.Error
		if msg == "" {
			msg = "对方拒绝了这次发送"
		}
		fmt.Fprintf(os.Stderr, "发送失败: %s\n", msg)
		os.Exit(1)
	}
	resume := map[string]int64{}
	for _, f := range off.Files {
		p, _ := url.QueryUnescape(f.Path)
		if p == "" {
			p = f.Path
		}
		resume[p] = f.Offset
	}

	var done int64
	skipped := 0
	startAll := time.Now()
	for _, f := range files {
		start := resume[f.Rel]
		if start > f.Size {
			start = 0
		}
		if start >= f.Size && f.Size > 0 {
			done += f.Size
			skipped++
			fmt.Printf("  跳过 %s（对方已有完整文件）\n", f.Rel)
			continue
		}
		if err := cliUpload(base, off.OfferID, f, start, done, total, len(files)); err != nil {
			fmt.Fprintf(os.Stderr, "\n传输中断: %s: %v\n重新运行同样的命令即可从断点继续。\n", f.Rel, err)
			os.Exit(1)
		}
		done += f.Size
	}
	fmt.Printf("\n完成：%d 个文件，%s，用时 %.1f 秒\n", len(files)-skipped, humanSize(total), time.Since(startAll).Seconds())
}

func cliUpload(base, offerID string, f sendFile, start, doneBefore, total int64, idx int) error {
	fh, err := os.Open(f.Abs)
	if err != nil {
		return err
	}
	defer fh.Close()
	if start > 0 {
		if _, err := fh.Seek(start, io.SeekStart); err != nil {
			return err
		}
	}

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		hdr := make(map[string][]string)
		hdr["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name="file"; filename="%s"`, sanitizeName(filepath.Base(f.Abs)))}
		hdr["Content-Type"] = []string{"application/octet-stream"}
		part, err := mw.CreatePart(hdr)
		if err != nil {
			pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(part, fh); err != nil {
			pw.CloseWithError(err)
			return
		}
		pw.CloseWithError(mw.Close())
	}()

	q := url.Values{}
	q.Set("offer", offerID)
	req, err := http.NewRequest("POST", base+"/api/upload?"+q.Encode(), pr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-QP-Rel", url.QueryEscape(f.Rel))
	req.Header.Set("X-QP-Offset", strconv.FormatInt(start, 10))
	req.ContentLength = -1

	client := newHTTPClient(0)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	var rr struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(rb, &rr)
	if !rr.OK {
		if rr.Error != "" {
			return fmt.Errorf("%s", rr.Error)
		}
		return fmt.Errorf("对方返回错误 (HTTP %d)", resp.StatusCode)
	}
	prefix := "已发送"
	if start > 0 {
		prefix = "已续传"
	}
	fmt.Printf("  %s %s (%s)\n", prefix, f.Rel, humanSize(f.Size-start))
	return nil
}

func cliFiles() {
	dir := defaultSaveDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Printf("接收目录 %s 还不存在（还没有收到过文件）\n", dir)
		return
	}
	type row struct {
		rel  string
		size int64
		mod  time.Time
	}
	var rows []row
	var total int64
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), partialSuffix) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		_ = filepath.Walk(full, func(p string, fi os.FileInfo, err error) error {
			if err != nil || fi.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			rows = append(rows, row{rel: filepath.ToSlash(rel), size: fi.Size(), mod: fi.ModTime()})
			total += fi.Size()
			return nil
		})
	}
	if len(rows) == 0 {
		fmt.Printf("接收目录 %s 是空的\n", dir)
		return
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].mod.After(rows[j].mod) })
	fmt.Printf("接收目录: %s\n\n", dir)
	for _, r := range rows {
		fmt.Printf("  %-46s %10s  %s\n", r.rel, humanSize(r.size), r.mod.Format("2006-01-02 15:04"))
	}
	fmt.Printf("\n共 %d 个文件，%s\n", len(rows), humanSize(total))
}

func httpPostJSON(url string, body []byte, timeout time.Duration) ([]byte, error) {
	client := newHTTPClient(timeout)
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func runtimeOSName() string {
	return runtime.GOOS
}

// humanSize 把字节数格式化成易读字符串。
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	i := -1
	for v >= unit && i < len(units)-1 {
		v /= unit
		i++
	}
	return fmt.Sprintf("%.2f %s", v, units[i])
}
