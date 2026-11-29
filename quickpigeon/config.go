package main

// 配置文件：quickpigeon.json
//
// 读取顺序（优先级从高到低）：
//   1. 命令行参数（-name / -port / -dir / -auto-accept）
//   2. -config 指定的文件（内核内部用，界面一般不传）
//   3. 程序所在目录的 quickpigeon.json（绿色便携）
//   4. 用户配置目录的 quickpigeon.json（程序目录不可写时，如 .app 包内、Program Files）
//   5. 内置默认值
//
// 文件不存在不视为错误：全部用默认值，且不会自动生成；
// 只有用户主动保存（界面上点保存、或 POST /api/config?save=1）才会写文件。

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	configFileName = "quickpigeon.json"
	// 接收确认的默认超时
	defaultAskTimeout = 120
	// 默认组播地址
	defaultMulticast = "239.255.77.77:8777"
)

// ProxyConfig 出站 HTTP 请求（仅发送方向）使用的代理。
// 设备发现走 UDP 组播，无法代理；局域网地址始终直连。
type ProxyConfig struct {
	Mode      string `json:"mode"` // none | system | custom
	URL       string `json:"url"`  // mode=custom 时有效，支持 http:// https:// socks5://
	BypassLAN *bool  `json:"bypass_lan,omitempty"`
}

// SavedPeer 手动添加过的设备，重启后仍然保留。
type SavedPeer struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
	OS   string `json:"os"`
}

// Config 对应 quickpigeon.json。
type Config struct {
	Name          string      `json:"name,omitempty"`
	Port          int         `json:"port,omitempty"`
	SaveDir       string      `json:"save_dir,omitempty"`
	AutoAccept    bool        `json:"auto_accept"`
	AskTimeout    int         `json:"ask_timeout,omitempty"`
	AutoDiscover  *bool       `json:"auto_discover,omitempty"`
	MulticastAddr string      `json:"multicast_addr,omitempty"`
	Proxy         ProxyConfig `json:"proxy"`
	SavedPeers    []SavedPeer `json:"saved_peers,omitempty"`

	// 以下由程序维护，界面上不直接编辑
	Version int `json:"config_version,omitempty"`
}

var (
	configMu       sync.RWMutex
	currentConfig  *Config
	currentCfgPath string // 实际加载（或将要写入）的文件路径
	currentCfgSrc  string // 来源说明：file / default / flag
	configOverride string // -config 指定
)

// DefaultConfig 返回内置默认值。
func DefaultConfig() *Config {
	// 注意：两个 bool 必须各自独立取址。共用同一个指针时，
	// encoding/json 解码会直接写指针指向的值，改 auto_discover 会连带改掉 bypass_lan。
	discover, bypass := true, true
	return &Config{
		Port:          defaultPort(),
		AutoAccept:    false,
		AskTimeout:    defaultAskTimeout,
		AutoDiscover:  &discover,
		MulticastAddr: defaultMulticast,
		Proxy:         ProxyConfig{Mode: "none", BypassLAN: &bypass},
		Version:       1,
	}
}

func defaultPort() int { return 8778 }

// logf 统一日志出口（Windows 上由 initLog 重定向到文件）。
func logf(format string, args ...any) { log.Printf(format, args...) }

// appDir 返回可执行文件所在目录。
func appDir() string {
	exe, err := os.Executable()
	if err != nil {
		if wd, err2 := os.Getwd(); err2 == nil {
			return wd
		}
		return "."
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe)
}

// userConfigDir 返回用户级配置目录。
func userConfigDir() string {
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "QuickPigeon")
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Library", "Application Support", "QuickPigeon")
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "QuickPigeon")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "QuickPigeon")
}

// dirWritable 判断目录能否新建文件。
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".qp-w-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// resolveConfigPath 决定配置文件位置：优先程序目录（且可写），否则用户目录。
func resolveConfigPath() string {
	if configOverride != "" {
		if abs, err := filepath.Abs(configOverride); err == nil {
			return abs
		}
		return configOverride
	}
	appCfg := filepath.Join(appDir(), configFileName)
	if st, err := os.Stat(appCfg); err == nil && !st.IsDir() {
		return appCfg // 已经存在，直接用它（即使目录只读，读总没问题）
	}
	if dirWritable(appDir()) {
		return appCfg
	}
	return filepath.Join(userConfigDir(), configFileName)
}

// LoadConfig 读取配置并做规范化。文件不存在时返回默认值。
func LoadConfig() *Config {
	c := DefaultConfig()
	path := resolveConfigPath()

	data, err := os.ReadFile(path)
	if err != nil {
		configMu.Lock()
		currentConfig, currentCfgPath, currentCfgSrc = c, path, "default"
		configMu.Unlock()
		c.normalize()
		return c
	}
	if err := json.Unmarshal(data, c); err != nil {
		logf("配置文件解析失败（%v），改用默认值: %s", err, path)
		configMu.Lock()
		currentConfig, currentCfgPath, currentCfgSrc = c, path, "default"
		configMu.Unlock()
		c.normalize()
		return c
	}
	c.normalize()
	configMu.Lock()
	currentConfig, currentCfgPath, currentCfgSrc = c, path, "file"
	configMu.Unlock()
	return c
}

// normalize 补齐缺省值、纠正非法值。
func (c *Config) normalize() {
	discover, bypass := true, true
	if c.Port <= 0 || c.Port > 65535 {
		c.Port = defaultPort()
	}
	if c.AskTimeout <= 0 {
		c.AskTimeout = defaultAskTimeout
	}
	if c.AskTimeout > 3600 {
		c.AskTimeout = 3600
	}
	if c.AutoDiscover == nil {
		c.AutoDiscover = &discover
	}
	if strings.TrimSpace(c.MulticastAddr) == "" {
		c.MulticastAddr = defaultMulticast
	}
	switch c.Proxy.Mode {
	case "none", "system", "custom":
	default:
		c.Proxy.Mode = "none"
	}
	if c.Proxy.BypassLAN == nil {
		c.Proxy.BypassLAN = &bypass
	}
	if c.Proxy.Mode == "custom" && strings.TrimSpace(c.Proxy.URL) == "" {
		c.Proxy.Mode = "none"
	}
	c.Name = strings.TrimSpace(c.Name)
}

// CfgPath 返回实际使用的配置文件路径（界面展示用）。
func CfgPath() string {
	configMu.RLock()
	defer configMu.RUnlock()
	if currentCfgPath != "" {
		return currentCfgPath
	}
	return resolveConfigPath()
}

// CfgSource 返回配置来源：file / default。
func CfgSource() string {
	configMu.RLock()
	defer configMu.RUnlock()
	if currentCfgSrc == "" {
		return "default"
	}
	return currentCfgSrc
}

// GetConfig 返回当前配置的副本。
func GetConfig() Config {
	configMu.RLock()
	defer configMu.RUnlock()
	if currentConfig == nil {
		return *DefaultConfig()
	}
	c := *currentConfig
	if currentConfig.Proxy.BypassLAN != nil {
		v := *currentConfig.Proxy.BypassLAN
		c.Proxy.BypassLAN = &v
	}
	if currentConfig.AutoDiscover != nil {
		v := *currentConfig.AutoDiscover
		c.AutoDiscover = &v
	}
	c.SavedPeers = append([]SavedPeer(nil), currentConfig.SavedPeers...)
	return c
}

// SetConfig 替换内存中的配置（不写盘）。
func SetConfig(c *Config) {
	c.normalize()
	configMu.Lock()
	currentConfig = c
	configMu.Unlock()
}

// SaveConfig 把当前配置写回文件（原子写：先写临时文件再改名）。
func SaveConfig() error {
	configMu.RLock()
	c := currentConfig
	path := currentCfgPath
	configMu.RUnlock()
	if c == nil {
		return fmt.Errorf("没有可保存的配置")
	}
	if path == "" {
		path = resolveConfigPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("无法创建配置目录: %v", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("无法写入配置: %v", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("无法保存配置: %v", err)
	}
	configMu.Lock()
	currentCfgPath, currentCfgSrc = path, "file"
	configMu.Unlock()
	return nil
}

// AddSavedPeer 记住手动添加的设备（去重，最多保留 50 个）。
func AddSavedPeer(p SavedPeer) {
	if p.IP == "" {
		return
	}
	configMu.Lock()
	defer configMu.Unlock()
	if currentConfig == nil {
		return
	}
	for i := range currentConfig.SavedPeers {
		if currentConfig.SavedPeers[i].IP == p.IP {
			if p.Name != "" {
				currentConfig.SavedPeers[i].Name = p.Name
			}
			if p.OS != "" {
				currentConfig.SavedPeers[i].OS = p.OS
			}
			return
		}
	}
	currentConfig.SavedPeers = append(currentConfig.SavedPeers, p)
	if n := len(currentConfig.SavedPeers); n > 50 {
		currentConfig.SavedPeers = currentConfig.SavedPeers[n-50:]
	}
}

// ---------- 代理 ----------

// isLANHost 判断是否属于「必须直连」的地址：回环、私网、链路本地、单段主机名。
func isLANHost(host string) bool {
	h := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if h == "" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}
	// 无点的主机名（NetBIOS / mDNS 短名）
	if !strings.Contains(h, ".") {
		return true
	}
	lh := strings.ToLower(h)
	return strings.HasSuffix(lh, ".local") || strings.HasSuffix(lh, ".lan") || strings.HasSuffix(lh, ".home")
}

// lanFirst 包装一个代理函数：命中局域网地址直接返回 nil（直连）。
func lanFirst(bypass bool, inner func(*url.URL) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		if bypass && req != nil && req.URL != nil && isLANHost(req.URL.Hostname()) {
			return nil, nil
		}
		if inner == nil {
			return nil, nil
		}
		return inner(req.URL)
	}
}

// systemProxy 读取系统代理：先看环境变量，再看平台设置。
func systemProxy() func(*url.URL) (*url.URL, error) {
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if u, err := parseProxyURL(v); err == nil {
				return func(*url.URL) (*url.URL, error) { return u, nil }
			}
		}
	}
	if u := platformSystemProxy(); u != nil {
		return func(*url.URL) (*url.URL, error) { return u, nil }
	}
	return nil
}

// parseProxyURL 允许省略协议（默认 http）。
func parseProxyURL(s string) (*url.URL, error) {
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, err
	}
	if u.Host == "" {
		return nil, fmt.Errorf("代理地址缺少主机")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("不支持的代理协议: %s", u.Scheme)
	}
	return u, nil
}

// platformSystemProxy 读操作系统的代理设置（只用系统自带命令，不引依赖）。
func platformSystemProxy() *url.URL {
	switch runtime.GOOS {
	case "windows":
		out, err := exec.Command("reg", "query",
			`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`, "/v", "ProxyServer").Output()
		if err == nil {
			if u := parseWindowsProxy(string(out)); u != nil {
				return u
			}
		}
	case "darwin":
		out, err := exec.Command("scutil", "--proxy").Output()
		if err == nil {
			if u := parseScutilProxy(string(out)); u != nil {
				return u
			}
		}
	}
	return nil
}

// parseWindowsProxy 从 reg query 输出里取 ProxyServer。
// 形如 "    ProxyServer    REG_SZ    http=127.0.0.1:7890;https=127.0.0.1:7890"
func parseWindowsProxy(out string) *url.URL {
	idx := strings.Index(out, "REG_SZ")
	if idx < 0 {
		return nil
	}
	val := strings.TrimSpace(out[idx+len("REG_SZ"):])
	if val == "" {
		return nil
	}
	// 优先 https=，其次 http=，最后整串（单一地址）
	for _, key := range []string{"https=", "http="} {
		if i := strings.Index(val, key); i >= 0 {
			rest := val[i+len(key):]
			if j := strings.Index(rest, ";"); j >= 0 {
				rest = rest[:j]
			}
			if u, err := parseProxyURL(strings.TrimSpace(rest)); err == nil {
				return u
			}
		}
	}
	if !strings.Contains(val, "=") {
		if u, err := parseProxyURL(val); err == nil {
			return u
		}
	}
	return nil
}

// parseScutilProxy 从 scutil --proxy 输出里取 HTTPSProxy / HTTPProxy。
func parseScutilProxy(out string) *url.URL {
	field := func(name string) string {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, name+" :") {
				return strings.TrimSpace(strings.TrimPrefix(line, name+" :"))
			}
		}
		return ""
	}
	if field("HTTPSEnable") == "1" || field("HTTPEnable") == "1" {
		host := field("HTTPSProxy")
		port := field("HTTPSPort")
		if host == "" {
			host, port = field("HTTPProxy"), field("HTTPPort")
		}
		if host != "" {
			addr := host
			if port != "" && port != "0" {
				addr = net.JoinHostPort(host, port)
			}
			if u, err := parseProxyURL(addr); err == nil {
				return u
			}
		}
	}
	if field("SOCKSEnable") == "1" {
		if host := field("SOCKSProxy"); host != "" {
			port := field("SOCKSPort")
			addr := host
			if port != "" && port != "0" {
				addr = net.JoinHostPort(host, port)
			}
			if u, err := parseProxyURL("socks5://" + addr); err == nil {
				return u
			}
		}
	}
	return nil
}

// proxyFunc 根据配置生成 Transport.Proxy。
func proxyFunc(pc ProxyConfig) func(*http.Request) (*url.URL, error) {
	bypass := pc.BypassLAN == nil || *pc.BypassLAN
	switch pc.Mode {
	case "system":
		return lanFirst(bypass, systemProxy())
	case "custom":
		u, err := parseProxyURL(strings.TrimSpace(pc.URL))
		if err != nil {
			logf("代理地址无效（%v），改为直连: %s", err, pc.URL)
			return nil
		}
		return lanFirst(bypass, func(*url.URL) (*url.URL, error) { return u, nil })
	default:
		return nil // 直连
	}
}

// newHTTPClient 创建出站 HTTP 客户端，统一应用代理配置。
// timeout <= 0 表示不设总超时（大文件上传用）。
func newHTTPClient(timeout time.Duration) *http.Client {
	cfg := GetConfig()
	tr := &http.Transport{
		Proxy:                 proxyFunc(cfg.Proxy),
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{Transport: tr, Timeout: timeout}
}

// describeProxy 给界面/日志用的一句话说明。
func describeProxy(pc ProxyConfig) string {
	switch pc.Mode {
	case "system":
		return "跟随系统代理"
	case "custom":
		return pc.URL
	default:
		return "直连"
	}
}
