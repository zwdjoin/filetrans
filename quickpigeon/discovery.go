package main

import (
	"encoding/json"
	"log"
	"net"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// 组播地址可由配置文件覆盖（换网段、AP 隔离时用），启动后只读。
var (
	discoGroup = "239.255.77.77"
	discoPort  = 8777
)

// setMulticast 设置组播地址，形如 "239.255.77.77:8777"。
// 格式不对时保持默认，不阻断启动。
func setMulticast(addr string) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		log.Printf("组播地址格式无效（%s），保持默认 %s:%d", addr, discoGroup, discoPort)
		return
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil {
		log.Printf("组播地址不是 IPv4（%s），保持默认 %s:%d", host, discoGroup, discoPort)
		return
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p <= 0 || p > 65535 {
		log.Printf("组播端口无效（%s），保持默认 %s:%d", portStr, discoGroup, discoPort)
		return
	}
	discoGroup, discoPort = host, p
}

const (
	discoMagic = "QP1"

	peerTTL   = 22 * time.Second
	heartbeat = 2 * time.Second
)

// Peer 是一台可发现的局域网设备。
type Peer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	OS       string `json:"os"`
	Manual   bool   `json:"manual"`
	lastSeen int64  // unix nano
}

func (p *Peer) alive() bool {
	return p.Manual || time.Since(time.Unix(0, p.lastSeen)) < peerTTL
}

// PeerStore 保存在线设备表。
type PeerStore struct {
	mu    sync.RWMutex
	items map[string]*Peer
}

func NewPeerStore() *PeerStore {
	return &PeerStore{items: make(map[string]*Peer)}
}

func (s *PeerStore) Upsert(p *Peer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.items[p.ID]; ok {
		// 保留手动标记
		p.Manual = p.Manual || old.Manual
	}
	s.items[p.ID] = p
}

func (s *PeerStore) UpsertManual(p *Peer) {
	p.lastSeen = time.Now().UnixNano()
	s.Upsert(p)
}

func (s *PeerStore) Remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, id)
}

func (s *PeerStore) List() []Peer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Peer, 0, len(s.items))
	for _, p := range s.items {
		if p.alive() {
			out = append(out, *p)
		}
	}
	return out
}

func (s *PeerStore) Get(id string) (Peer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.items[id]
	if !ok || !p.alive() {
		return Peer{}, false
	}
	return *p, true
}

// 定期清理过期设备
func (s *PeerStore) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.items {
		if !p.Manual && time.Since(time.Unix(0, p.lastSeen)) > peerTTL*3 {
			delete(s.items, id)
		}
	}
}

// ---------------- 发现协议 ----------------

type discoMsg struct {
	Magic string `json:"m"`
	Type  string `json:"t"` // hello | bye | probe
	ID    string `json:"id"`
	Name  string `json:"name"`
	OS    string `json:"os"`
	Port  int    `json:"port"`
}

type Discovery struct {
	app  *App
	conn *net.UDPConn // 监听组播
	out  []*net.UDPConn
	stop chan struct{}
	once sync.Once
}

func NewDiscovery(app *App) *Discovery {
	return &Discovery{app: app, stop: make(chan struct{})}
}

func (d *Discovery) Start() {
	gaddr := &net.UDPAddr{IP: net.ParseIP(discoGroup), Port: discoPort}
	conn, err := net.ListenMulticastUDP("udp4", nil, gaddr)
	if err != nil {
		log.Printf("组播监听失败（将只能接收手动添加的设备）: %v", err)
	} else {
		_ = conn.SetReadBuffer(1 << 20)
		d.conn = conn
		log.Printf("设备发现已启用（组播 %s:%d）", discoGroup, discoPort)
		go d.readLoop()
	}

	d.openSenders()
	go d.beatLoop()
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-d.stop:
				return
			case <-t.C:
				d.app.peers.Sweep()
			}
		}
	}()

	// 启动时立即探询一次，尽快拿到既有设备
	d.send(discoMsg{Type: "probe"})
}

func (d *Discovery) openSenders() {
	// 组播发送通道
	gaddr := &net.UDPAddr{IP: net.ParseIP(discoGroup), Port: discoPort}
	if c, err := net.DialUDP("udp4", nil, gaddr); err == nil {
		d.out = append(d.out, c)
	}
	// 广播兜底：每个网卡的子网广播地址
	for _, b := range broadcastAddrs() {
		if c, err := net.DialUDP("udp4", nil, b); err == nil {
			d.out = append(d.out, c)
		}
	}
}

func broadcastAddrs() []*net.UDPAddr {
	var out []*net.UDPAddr
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 || ifi.Flags&net.FlagBroadcast == 0 {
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
			mask := ipnet.Mask
			if len(mask) == 16 {
				mask = mask[12:]
			}
			b := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				b[i] = ip4[i] | ^mask[i]
			}
			// 跳过 /32 之类无效广播
			if b.Equal(ip4) {
				continue
			}
			out = append(out, &net.UDPAddr{IP: b, Port: discoPort})
		}
	}
	return out
}

func (d *Discovery) beatLoop() {
	t := time.NewTicker(heartbeat)
	defer t.Stop()
	d.send(discoMsg{Type: "hello"})
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
			d.send(discoMsg{Type: "hello"})
		}
	}
}

func (d *Discovery) buildMsg(typ string) discoMsg {
	d.app.mu.RLock()
	defer d.app.mu.RUnlock()
	return discoMsg{
		Magic: discoMagic,
		Type:  typ,
		ID:    d.app.selfID,
		Name:  d.app.name,
		OS:    runtime.GOOS,
		Port:  d.app.port,
	}
}

func (d *Discovery) send(m discoMsg) {
	m.Magic = discoMagic
	if m.ID == "" {
		m = d.buildMsg(m.Type)
	}
	buf, err := json.Marshal(m)
	if err != nil {
		return
	}
	for _, c := range d.out {
		_, _ = c.Write(buf)
	}
}

func (d *Discovery) sendTo(m discoMsg, addr *net.UDPAddr) {
	m.Magic = discoMagic
	buf, err := json.Marshal(m)
	if err != nil {
		return
	}
	if c, err := net.DialUDP("udp4", nil, addr); err == nil {
		_, _ = c.Write(buf)
		_ = c.Close()
	}
}

func (d *Discovery) SendBye() {
	d.send(discoMsg{Type: "bye"})
}

func (d *Discovery) Stop() {
	d.once.Do(func() { close(d.stop) })
	if d.conn != nil {
		_ = d.conn.Close()
	}
	for _, c := range d.out {
		_ = c.Close()
	}
}

func (d *Discovery) readLoop() {
	buf := make([]byte, 8*1024)
	for {
		n, src, err := d.conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-d.stop:
				return
			default:
				continue
			}
		}
		var m discoMsg
		if err := json.Unmarshal(buf[:n], &m); err != nil {
			continue
		}
		if m.Magic != discoMagic || m.ID == "" || m.ID == d.app.selfID {
			continue
		}
		switch m.Type {
		case "hello":
			d.app.peers.Upsert(&Peer{
				ID:       m.ID,
				Name:     m.Name,
				IP:       src.IP.String(),
				Port:     m.Port,
				OS:       m.OS,
				lastSeen: time.Now().UnixNano(),
			})
		case "probe":
			// 有人刚上线，立刻单播回一个 hello
			d.sendTo(d.buildMsg("hello"), src)
			// 同时记录对方
			d.app.peers.Upsert(&Peer{
				ID:       m.ID,
				Name:     m.Name,
				IP:       src.IP.String(),
				Port:     m.Port,
				OS:       m.OS,
				lastSeen: time.Now().UnixNano(),
			})
		case "bye":
			d.app.peers.Remove(m.ID)
		}
	}
}
