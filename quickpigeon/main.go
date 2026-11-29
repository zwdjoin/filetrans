package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const Version = "1.3.0"

//go:embed web
var webFS embed.FS

// App 是全局运行状态。
type App struct {
	mu         sync.RWMutex
	selfID     string
	name       string
	port       int
	saveDir    string
	autoAccept bool

	peers *PeerStore
	disc  *Discovery

	offersMu sync.Mutex
	offers   map[string]*Offer

	filesMu sync.RWMutex
	files   []*FileRec

	quit     chan struct{}
	quitOnce sync.Once
}

type FileRec struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	From string `json:"from"`
	IP   string `json:"ip"`
	Time int64  `json:"time"`
	Path string `json:"-"`
}

// watchParent 在外壳进程退出后自动结束内核，避免留下孤儿进程
func watchParent(pid int, app *App) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		if !processAlive(pid) {
			log.Println("外壳已退出，内核同步关闭")
			app.quitOnce.Do(func() { close(app.quit) })
			return
		}
	}
}

func randID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}

func defaultSaveDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, "Downloads", "QuickPigeon")
}

// wantsGUI 判断是否进入图形界面：显式 -gui，或在有图形环境时直接双击/无参运行。
// 有子命令（ls/send/files/dir/serve）时始终走命令行。
func wantsGUI(args []string) bool {
	if os.Getenv("QP_NO_GUI") != "" {
		return false
	}
	for _, a := range args {
		if a == "-gui" || a == "--gui" {
			return true
		}
	}
	if len(args) > 0 {
		return false
	}
	if !guiAvailable() {
		return false
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func main() {
	// 命令行子命令（Linux 服务器等无界面场景）
	if isCLICommand(os.Args[1:]) {
		runCLI(os.Args[1], os.Args[2:])
		return
	}

	if wantsGUI(os.Args[1:]) {
		if err := startGUI(); err != nil {
			fmt.Fprintf(os.Stderr, "图形界面启动失败: %v\n", err)
			os.Exit(1)
		}
		return
	}

	name := flag.String("name", "", "本机显示名称（默认使用主机名）")
	port := flag.Int("port", 8778, "HTTP 服务端口（被占用时自动向后寻找）")
	dir := flag.String("dir", "", "接收文件的保存目录")
	noOpen := flag.Bool("no-open", false, "启动后不自动打开浏览器界面")
	parentPID := flag.Int("parent-pid", 0, "父进程 PID，父进程退出后自动结束")
	accept := flag.Bool("auto-accept", false, "收到文件时自动接收，不弹确认")
	showVer := flag.Bool("version", false, "显示版本号")
	instancePath := flag.String("instance", "", "单实例信息文件路径（默认使用系统配置目录）")
	flag.Parse()

	if *showVer {
		fmt.Printf("QuickPigeon %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
		return
	}

	log.SetFlags(log.Ltime)
	initLog()
	if *instancePath != "" {
		if abs, err := filepath.Abs(*instancePath); err == nil {
			instanceOverride = abs
		}
	}

	app := &App{
		selfID:     randID(8),
		saveDir:    *dir,
		autoAccept: *accept,
		peers:      NewPeerStore(),
		offers:     make(map[string]*Offer),
		quit:       make(chan struct{}),
	}
	if app.saveDir == "" {
		app.saveDir = defaultSaveDir()
	}
	// 规范化 + 创建保存目录
	if abs, err := filepath.Abs(app.saveDir); err == nil {
		app.saveDir = abs
	}
	if err := os.MkdirAll(app.saveDir, 0o755); err != nil {
		log.Printf("警告: 创建保存目录失败 (%v)，改用当前目录", err)
		app.saveDir, _ = os.Getwd()
	}

	app.name = *name
	if app.name == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			app.name = h
		} else {
			app.name = "QuickPigeon-" + app.selfID[:4]
		}
	}
	// 主机名过长时截断，界面上更好看
	if len([]rune(app.name)) > 24 {
		app.name = string([]rune(app.name)[:24])
	}

	ln, realPort, err := listenPort(*port)
	if err != nil {
		alertBox("快鸽启动失败", fmt.Sprintf("无法监听端口: %v", err))
		log.Fatalf("无法监听端口: %v", err)
	}
	app.port = realPort

	mux := http.NewServeMux()
	app.routes(mux)

	srv := &http.Server{
		Handler:           withCORS(mux),
		ReadHeaderTimeout: 20 * time.Second,
	}

	// 设备发现
	app.disc = NewDiscovery(app)
	app.disc.Start()

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP 服务退出: %v", err)
		}
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", realPort)
	ips := localIPv4s()
	log.Printf("QuickPigeon %s 已启动", Version)
	log.Printf("本机名称: %s", app.name)
	log.Printf("访问地址: %s", url)
	for _, ip := range ips {
		log.Printf("  局域网: http://%s:%d/", ip, realPort)
	}
	log.Printf("文件保存: %s", app.saveDir)

	writeInstanceFile(realPort)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)

	if *parentPID > 0 {
		go watchParent(*parentPID, app)
	}

	if !*noOpen {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}

	select {
	case <-sig:
	case <-app.quit:
	}

	log.Println("正在退出…")
	removeInstanceFile()
	app.disc.SendBye()
	app.disc.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

// listenPort 从 start 开始尝试监听，最多尝试 50 个端口。
func listenPort(start int) (net.Listener, int, error) {
	var lastErr error
	for p := start; p < start+50; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
		if err == nil {
			real := p
			if p == 0 { // 端口 0 表示由系统分配，取实际端口
				if ta, ok := ln.Addr().(*net.TCPAddr); ok {
					real = ta.Port
				}
			}
			return ln, real, nil
		}
		lastErr = err
	}
	return nil, 0, lastErr
}

func (a *App) routes(mux *http.ServeMux) {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("/api/info", a.handleInfo)
	mux.HandleFunc("/api/peers", a.handlePeers)
	mux.HandleFunc("/api/name", a.handleName)
	mux.HandleFunc("/api/config", a.handleConfig)
	mux.HandleFunc("/api/offer", a.handleOffer)
	mux.HandleFunc("/api/offers", a.handleOffers)
	mux.HandleFunc("/api/decision", a.handleDecision)
	mux.HandleFunc("/api/upload", a.handleUpload)
	mux.HandleFunc("/api/files", a.handleFiles)
	mux.HandleFunc("/api/download", a.handleDownload)
	mux.HandleFunc("/api/reveal", a.handleReveal)
	mux.HandleFunc("/api/addpeer", a.handleAddPeer)
	mux.HandleFunc("/api/quit", a.handleQuit)
}

// ---------------- 中间件 ----------------

func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-QP-Name, X-QP-ID, X-QP-OS")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// 除"对端节点调用"的两个接口外，来源必须是本机页面，防止其他网站跨站改配置
		if r.Method == http.MethodPost && r.URL.Path != "/api/offer" && r.URL.Path != "/api/upload" {
			if o := r.Header.Get("Origin"); o != "" && o != "null" {
				if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
			}
		}
		h.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	return dec.Decode(v)
}

// ---------------- 基础 API ----------------

func (a *App) handleInfo(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	writeJSON(w, map[string]any{
		"ok":      true,
		"id":      a.selfID,
		"name":    a.name,
		"os":      runtime.GOOS,
		"port":    a.port,
		"version": Version,
		"dir":     a.saveDir,
	})
}

func (a *App) handlePeers(w http.ResponseWriter, r *http.Request) {
	list := a.peers.List()
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name != list[j].Name {
			return list[i].Name < list[j].Name
		}
		return list[i].IP < list[j].IP
	})
	a.mu.RLock()
	self := map[string]any{
		"id":   a.selfID,
		"name": a.name,
		"port": a.port,
		"os":   runtime.GOOS,
		"ips":  localIPv4s(),
	}
	a.mu.RUnlock()
	writeJSON(w, map[string]any{"ok": true, "self": self, "peers": list})
}

func (a *App) handleName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "bad request")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeErr(w, 400, "名称不能为空")
		return
	}
	if len([]rune(name)) > 24 {
		name = string([]rune(name)[:24])
	}
	a.mu.Lock()
	a.name = name
	a.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "name": name})
}

type configResp struct {
	AutoAccept bool   `json:"auto_accept"`
	Dir        string `json:"dir"`
	Port       int    `json:"port"`
	Version    string `json:"version"`
}

// handleQuit 由界面上的退出按钮调用，关闭整个程序
func (a *App) handleQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	writeJSON(w, map[string]any{"ok": true})
	a.quitOnce.Do(func() {
		go func() {
			time.Sleep(250 * time.Millisecond)
			select {
			case <-a.quit:
			default:
				close(a.quit)
			}
		}()
	})
}

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			AutoAccept *bool   `json:"auto_accept"`
			Dir        *string `json:"dir"`
		}
		if err := readJSON(r, &req); err != nil {
			writeErr(w, 400, "bad request")
			return
		}
		dir := ""
		if req.Dir != nil && strings.TrimSpace(*req.Dir) != "" {
			d, err := cleanSaveDir(*req.Dir)
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			dir = d
		}
		a.mu.Lock()
		if req.AutoAccept != nil {
			a.autoAccept = *req.AutoAccept
		}
		if dir != "" {
			a.saveDir = dir
		}
		a.mu.Unlock()
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	writeJSON(w, configResp{a.autoAccept, a.saveDir, a.port, Version})
}

// handleAddPeer 手动按 IP:端口 添加设备（组播不可用时使用）。
func (a *App) handleAddPeer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	var req struct {
		Addr string `json:"addr"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "bad request")
		return
	}
	addr := strings.TrimSpace(req.Addr)
	addr = strings.TrimPrefix(addr, "http://")
	addr = strings.TrimSuffix(addr, "/")
	if !strings.Contains(addr, ":") {
		addr += ":8778"
	}
	info, err := fetchInfo(addr)
	if err != nil {
		writeErr(w, 400, fmt.Sprintf("连接失败: %v", err))
		return
	}
	id, _ := info["id"].(string)
	if id == "" || id == a.selfID {
		writeErr(w, 400, "目标无效")
		return
	}
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	a.peers.UpsertManual(&Peer{
		ID:     id,
		Name:   str(info["name"]),
		IP:     host,
		Port:   port,
		OS:     str(info["os"]),
		Manual: true,
	})
	writeJSON(w, map[string]any{"ok": true, "peer": info})
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func fetchInfo(addr string) (map[string]any, error) {
	return fetchInfoWithTimeout(addr, 3*time.Second)
}

func fetchInfoQuick(addr string) (map[string]any, error) {
	return fetchInfoWithTimeout(addr, 700*time.Millisecond)
}

func fetchInfoWithTimeout(addr string, timeout time.Duration) (map[string]any, error) {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get("http://" + addr + "/api/info")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, err
	}
	if m["ok"] != true {
		return nil, fmt.Errorf("对端响应异常")
	}
	return m, nil
}

// ---------------- 网络工具 ----------------

func localIPv4s() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, ip4.String())
		}
	}
	// 私网地址优先展示
	sort.SliceStable(out, func(i, j int) bool {
		return isPrivate(out[i]) && !isPrivate(out[j])
	})
	return out
}

func isPrivate(s string) bool {
	ip := net.ParseIP(s)
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 10 ||
			(ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) ||
			(ip4[0] == 192 && ip4[1] == 168)
	}
	return false
}

// initLog Windows 上以无控制台方式运行，日志写到用户配置目录
func initLog() {
	if runtime.GOOS != "windows" {
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return
	}
	dir = filepath.Join(dir, "QuickPigeon")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "quickpigeon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
}

// ---------------- 单实例 ----------------

type instanceInfo struct {
	Port int `json:"port"`
	PID  int `json:"pid"`
}

// instanceOverride 由 -instance 指定，供 GUI 外壳使用独立信息文件，
// 避免与命令行实例互相覆盖。
var instanceOverride string

func instanceFilePath() string {
	if instanceOverride != "" {
		_ = os.MkdirAll(filepath.Dir(instanceOverride), 0o755)
		return instanceOverride
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "QuickPigeon")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "instance.json")
}

func findRunningInstance() (int, bool) {
	b, err := os.ReadFile(instanceFilePath())
	if err != nil {
		return 0, false
	}
	var ii instanceInfo
	if json.Unmarshal(b, &ii) != nil || ii.Port <= 0 {
		return 0, false
	}
	info, err := fetchInfoQuick(fmt.Sprintf("127.0.0.1:%d", ii.Port))
	if err != nil {
		return 0, false
	}
	if _, ok := info["version"]; !ok {
		return 0, false
	}
	return ii.Port, true
}

func writeInstanceFile(port int) {
	b, _ := json.Marshal(instanceInfo{Port: port, PID: os.Getpid()})
	_ = os.WriteFile(instanceFilePath(), b, 0o644)
}

func removeInstanceFile() {
	_ = os.Remove(instanceFilePath())
}

// ---------------- 以独立窗口打开 ----------------

// chromiums 返回当前系统上可用的 Chromium 系浏览器路径（支持 --app 无边框窗口）
func chromiums() []string {
	var out []string
	switch runtime.GOOS {
	case "darwin":
		out = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Vivaldi.app/Contents/MacOS/Vivaldi",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	case "windows":
		var dirs []string
		for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			if v := os.Getenv(e); v != "" {
				dirs = append(dirs, v)
			}
		}
		for _, d := range dirs {
			out = append(out,
				filepath.Join(d, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(d, `Google\Chrome\Application\chrome.exe`))
		}
	default:
		for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
			if p, err := exec.LookPath(n); err == nil {
				out = append(out, p)
			}
		}
	}
	var valid []string
	for _, p := range out {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			valid = append(valid, p)
		}
	}
	return valid
}

// openAppWindow 优先用浏览器的应用模式开一个无地址栏、无标签页的独立窗口
func openAppWindow(url string) {
	for _, bin := range chromiums() {
		cmd := exec.Command(bin, "--app="+url, "--window-size=1180,820", "--no-first-run")
		if err := cmd.Start(); err == nil {
			return
		}
	}
	openBrowser(url)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("无法自动打开浏览器，请手动访问 %s", url)
	}
}
