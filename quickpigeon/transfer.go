package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ---------------- 传输协商 ----------------

type OfferFile struct {
	Name string `json:"name"`
	Path string `json:"path"` // 相对路径，含子目录；为空时等同 Name
	Size int64  `json:"size"`
	// Offset 由接收方在协商时填写：该文件已经收下的字节数，发送方从这里续传
	Offset int64 `json:"offset"`
}

// partialSuffix 未完成文件的临时后缀，同名文件重发时可据此续传
const partialSuffix = ".qpdownloading"

const (
	maxOfferBodyBytes    int64 = 4 << 20
	maxOfferFiles              = 2000
	maxPendingOffers           = 16
	maxOfferRecords            = 64
	maxOfferTotalBytes   int64 = 1 << 40
	maxRelativePathBytes       = 1024
	maxPathSegmentBytes        = 255
	maxConcurrentUploads       = 16
)

type targetLock struct {
	mu         sync.Mutex
	users      int
	key        string
	parentInfo os.FileInfo
}

// targetLockKey resolves symlinks in the destination's parent. Different
// relative paths can still reach the same file through a directory symlink;
// locking their lexical paths separately would allow concurrent writes to the
// same .qpdownloading file.
func targetLockKey(dst string) string {
	abs, err := filepath.Abs(dst)
	if err != nil {
		return filepath.Clean(dst)
	}
	abs = filepath.Clean(abs)

	// Resolve the nearest existing ancestor, then append any missing suffix.
	// resolveTargetIn normally creates the parent already, but the fallback
	// also handles a parent removed after an offer was created.
	parent := filepath.Dir(abs)
	missing := make([]string, 0, 2)
	resolved := parent
	for {
		resolved, err = filepath.EvalSymlinks(resolved)
		if err == nil {
			break
		}
		next := filepath.Dir(resolved)
		if next == resolved {
			return abs
		}
		missing = append(missing, filepath.Base(resolved))
		resolved = next
	}
	for i := len(missing) - 1; i >= 0; i-- {
		resolved = filepath.Join(resolved, missing[i])
	}
	// Fold case on every platform. This can serialize distinct case-sensitive
	// names, but prevents case-only aliases from bypassing the lock on default
	// case-insensitive Windows and macOS filesystems.
	return strings.ToLower(filepath.Join(resolved, filepath.Base(abs)))
}

func (a *App) lockTarget(dst string) func() {
	key := targetLockKey(dst)
	parentInfo, _ := os.Stat(filepath.Dir(dst))
	a.targetLocksMu.Lock()
	if a.targetLocks == nil {
		a.targetLocks = make(map[string]*targetLock)
	}
	lock := a.targetLocks[key]
	if lock == nil && parentInfo != nil {
		// Lock by the actual parent directory as well as by the lexical target.
		// Filesystems may treat distinct Unicode/case spellings as one basename,
		// which cannot be detected reliably from path strings alone.
		for _, candidate := range a.targetLocks {
			if candidate.parentInfo != nil && os.SameFile(parentInfo, candidate.parentInfo) {
				lock = candidate
				break
			}
		}
	}
	if lock == nil {
		lock = &targetLock{key: key, parentInfo: parentInfo}
		a.targetLocks[key] = lock
	}
	lock.users++
	a.targetLocksMu.Unlock()

	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		a.targetLocksMu.Lock()
		lock.users--
		if lock.users == 0 {
			delete(a.targetLocks, lock.key)
		}
		a.targetLocksMu.Unlock()
	}
}

func (a *App) beginUpload() bool {
	a.uploadsMu.Lock()
	defer a.uploadsMu.Unlock()
	if a.uploads >= maxConcurrentUploads {
		return false
	}
	a.uploads++
	return true
}

func (a *App) endUpload() {
	a.uploadsMu.Lock()
	if a.uploads > 0 {
		a.uploads--
	}
	a.uploadsMu.Unlock()
}

type targetInfo struct {
	Dst      string
	Offset   int64
	Expected int64
}

type senderInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	OS   string `json:"os"`
}

type Offer struct {
	ID       string      `json:"id"`
	FromID   string      `json:"from_id"`
	FromName string      `json:"from_name"`
	FromOS   string      `json:"from_os"`
	FromIP   string      `json:"from_ip"`
	Files    []OfferFile `json:"files"`
	Created  int64       `json:"created"`

	targets map[string]targetInfo // 相对路径 -> 落盘位置与续传位置
	dir     string                // 本批的落盘根目录；空表示用全局默认

	mu     sync.Mutex
	status string // pending | accepted | rejected | expired | cancelled
	hook   chan string
}

// lookTarget 取某个相对路径的落点。targets 可能在用户选目录后被整体替换，
// 因此统一走锁读。
func (o *Offer) lookTarget(rel string) (targetInfo, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ti, ok := o.targets[rel]
	return ti, ok
}

// retarget 把整批文件重新落到 base 目录下，并重算每个文件的续传起点。
// 必须在 decide("accepted") 之前调用，上传阶段只读不写。
func (o *Offer) retarget(base string) {
	targets := make(map[string]targetInfo, len(o.Files))
	for i := range o.Files {
		rel := o.Files[i].Path
		if rel == "" {
			rel = o.Files[i].Name
		}
		dst, off := resolveTargetIn(base, rel, o.Files[i].Size)
		o.Files[i].Offset = off
		targets[rel] = targetInfo{Dst: dst, Offset: off, Expected: o.Files[i].Size}
	}
	o.mu.Lock()
	o.targets = targets
	o.dir = base
	o.mu.Unlock()
}

// cleanSaveDir 校验并规范化用户指定的保存目录，必要时创建。
func cleanSaveDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", fmt.Errorf("目录为空")
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(dir, "~"), "/"))
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("目录无效: %v", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", fmt.Errorf("无法创建目录: %v", err)
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("不是一个目录: %s", abs)
	}
	// 试写一个临时文件确认可写
	probe := filepath.Join(abs, ".qp-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return "", fmt.Errorf("目录不可写: %v", err)
	}
	_ = os.Remove(probe)
	return abs, nil
}

func (o *Offer) getStatus() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.status
}

func (o *Offer) decide(st string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.status != "pending" {
		return false
	}
	o.status = st
	select {
	case o.hook <- st:
	default:
	}
	return true
}

func (a *App) cleanupOffersLocked(now time.Time) {
	for id, x := range a.offers {
		if now.Sub(time.Unix(x.Created, 0)) > 10*time.Minute {
			delete(a.offers, id)
		}
	}
	if a.offers == nil {
		a.offers = make(map[string]*Offer)
	}
}

func (a *App) reserveOfferSlot() uint64 {
	a.offersMu.Lock()
	defer a.offersMu.Unlock()
	a.cleanupOffersLocked(time.Now())
	if len(a.offers)+len(a.offerReservations) >= maxOfferRecords {
		return 0
	}
	pending := 0
	for _, existing := range a.offers {
		if existing.getStatus() == "pending" {
			pending++
		}
	}
	if pending+len(a.offerReservations) >= maxPendingOffers {
		return 0
	}
	a.nextOfferReservation++
	if a.nextOfferReservation == 0 {
		a.nextOfferReservation++
	}
	if a.offerReservations == nil {
		a.offerReservations = make(map[uint64]struct{})
	}
	a.offerReservations[a.nextOfferReservation] = struct{}{}
	return a.nextOfferReservation
}

func (a *App) releaseOfferSlot(reservation uint64) {
	a.offersMu.Lock()
	delete(a.offerReservations, reservation)
	a.offersMu.Unlock()
}

func (a *App) addReservedOffer(reservation uint64, o *Offer) bool {
	a.offersMu.Lock()
	defer a.offersMu.Unlock()
	if _, ok := a.offerReservations[reservation]; !ok || a.offers[o.ID] != nil {
		return false
	}
	delete(a.offerReservations, reservation)
	a.offers[o.ID] = o
	return true
}

func (a *App) addOffer(o *Offer) bool {
	reservation := a.reserveOfferSlot()
	if reservation == 0 {
		return false
	}
	if a.addReservedOffer(reservation, o) {
		return true
	}
	a.releaseOfferSlot(reservation)
	return false
}

func (a *App) getOffer(id string) (*Offer, bool) {
	a.offersMu.Lock()
	defer a.offersMu.Unlock()
	o, ok := a.offers[id]
	return o, ok
}

// handleOffer 由发送方调用：登记一次传输请求，等待本机用户确认。
func (a *App) handleOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	offerTimedOut, stopOfferTimer := scheduleBodyClose(r.Body, maxOfferBodyTimeout)
	defer stopOfferTimer()
	var req struct {
		From  senderInfo  `json:"from"`
		Files []OfferFile `json:"files"`
	}
	if err := readJSON(r, &req); err != nil {
		if isClosed(offerTimedOut) {
			writeErr(w, http.StatusRequestTimeout, "传输请求正文读取超时")
			return
		}
		writeJSONReadError(w, err)
		return
	}
	if len(req.Files) == 0 {
		writeErr(w, 400, "没有待传输的文件")
		return
	}
	if len(req.Files) > maxOfferFiles {
		writeErr(w, 413, fmt.Sprintf("一次最多 %d 个文件", maxOfferFiles))
		return
	}
	var totalSize int64
	// 规范化相对路径，并算出每个文件落到哪里、能从哪里续传
	targets := make(map[string]targetInfo, len(req.Files))
	for i := range req.Files {
		if req.Files[i].Size < 0 || req.Files[i].Size > maxOfferTotalBytes-totalSize {
			writeErr(w, 413, "传输总大小不能超过 1 TiB，且文件大小不能为负数")
			return
		}
		totalSize += req.Files[i].Size
		rel := sanitizeRelPath(req.Files[i].Path)
		if rel == "" {
			rel = sanitizeName(req.Files[i].Name)
		}
		if !validTransferPath(rel) {
			writeErr(w, 400, "相对路径超过长度限制")
			return
		}
		req.Files[i].Path = rel
		req.Files[i].Name = filepath.Base(rel)
	}
	reservation := a.reserveOfferSlot()
	if reservation == 0 {
		writeErr(w, http.StatusTooManyRequests, "当前传输请求过多，请稍后重试")
		return
	}
	reserved := true
	defer func() {
		if reserved {
			a.releaseOfferSlot(reservation)
		}
	}()
	for i := range req.Files {
		rel := req.Files[i].Path
		dst, off := a.resolveTarget(rel, req.Files[i].Size)
		req.Files[i].Offset = off
		targets[rel] = targetInfo{Dst: dst, Offset: off, Expected: req.Files[i].Size}
	}

	host, _, _ := net.SplitHostPort(r.RemoteAddr)

	a.mu.RLock()
	auto := a.autoAccept
	a.mu.RUnlock()

	o := &Offer{
		ID:       randID(6),
		FromID:   req.From.ID,
		FromName: req.From.Name,
		FromOS:   req.From.OS,
		FromIP:   host,
		Files:    req.Files,
		Created:  time.Now().Unix(),
		targets:  targets,
		status:   "pending",
		hook:     make(chan string, 1),
	}
	if o.FromName == "" {
		o.FromName = host
	}
	if !a.addReservedOffer(reservation, o) {
		writeErr(w, http.StatusConflict, "传输请求状态冲突，请重新发送")
		return
	}
	reserved = false

	if auto {
		o.decide("accepted")
	} else {
		waitSec := a.askTimeout
		if waitSec <= 0 {
			waitSec = defaultAskTimeout
		}
		select {
		case <-o.hook:
		case <-time.After(time.Duration(waitSec) * time.Second):
			o.decide("expired")
		case <-r.Context().Done():
			o.decide("cancelled")
		}
	}

	writeJSON(w, map[string]any{
		"ok":       true,
		"offer_id": o.ID,
		"status":   o.getStatus(),
		"files":    o.Files, // 含每个文件的续传起点 offset
	})
}

// handleOffers 返回当前待确认的请求，供接收方界面弹窗。
func (a *App) handleOffers(w http.ResponseWriter, r *http.Request) {
	a.offersMu.Lock()
	list := make([]map[string]any, 0, len(a.offers))
	for _, o := range a.offers {
		if o.getStatus() != "pending" {
			continue
		}
		list = append(list, map[string]any{
			"offer_id":  o.ID,
			"from_name": o.FromName,
			"from_os":   o.FromOS,
			"from_ip":   o.FromIP,
			"files":     o.Files,
			"created":   o.Created,
		})
	}
	a.offersMu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "offers": list})
}

// handleDecision 由接收方界面调用：接受或拒绝。
func (a *App) handleDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	var req struct {
		OfferID string `json:"offer_id"`
		Action  string `json:"action"`
		Dir     string `json:"dir"` // 可选：本批保存到这，空则用全局默认目录
	}
	if err := readJSON(r, &req); err != nil {
		writeJSONReadError(w, err)
		return
	}
	o, ok := a.getOffer(req.OfferID)
	if !ok {
		writeErr(w, 404, "请求不存在或已过期")
		return
	}
	st := "rejected"
	if req.Action == "accept" {
		st = "accepted"
		if strings.TrimSpace(req.Dir) != "" {
			dir, err := cleanSaveDir(req.Dir)
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			o.retarget(dir) // 必须在 decide 之前，上传阶段只读
		}
	}
	if !o.decide(st) {
		writeErr(w, 409, "该请求已处理")
		return
	}
	writeJSON(w, map[string]any{"ok": true, "status": st})
}

// ---------------- 文件上传 ----------------

func (a *App) handleFiles(w http.ResponseWriter, r *http.Request) {
	a.filesMu.RLock()
	out := make([]*FileRec, len(a.files))
	copy(out, a.files)
	a.filesMu.RUnlock()
	// 新的在前
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	writeJSON(w, map[string]any{"ok": true, "files": out})
}

func (a *App) handleDownload(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	a.filesMu.RLock()
	var target string
	for _, f := range a.files {
		if f.Name == name {
			target = f.Path
			break
		}
	}
	a.filesMu.RUnlock()
	if target == "" {
		http.Error(w, "文件不存在", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", urlEncode(name)))
	http.ServeFile(w, r, target)
}

func (a *App) handleReveal(w http.ResponseWriter, r *http.Request) {
	var target string
	if r.Method == http.MethodPost {
		var req struct {
			Name string `json:"name"`
		}
		if err := readJSON(r, &req); err != nil {
			writeJSONReadError(w, err)
			return
		}
		a.filesMu.RLock()
		for _, f := range a.files {
			if f.Name == req.Name {
				target = f.Path
				break
			}
		}
		a.filesMu.RUnlock()
	} else {
		target = a.saveDir
	}
	if target == "" {
		target = a.saveDir
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", target)
	case "windows":
		cmd = exec.Command("explorer", "/select,", target)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(target))
	}
	if err := cmd.Start(); err != nil {
		writeErr(w, 500, "无法打开目录: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ---------------- 工具 ----------------

func sanitizeName(n string) string {
	n = strings.ReplaceAll(n, "\\", "/")
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	n = strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*', 0:
			return '_'
		}
		if r < 32 {
			return -1
		}
		return r
	}, n)
	n = strings.TrimSpace(n)
	n = strings.Trim(n, ".")
	if n == "" {
		n = "unnamed_" + time.Now().Format("150405")
	}
	if len([]rune(n)) > 180 {
		ext := filepath.Ext(n)
		base := strings.TrimSuffix(n, ext)
		r := []rune(base)
		if len(r) > 160 {
			base = string(r[:160])
		}
		n = base + ext
	}
	return n
}

// sanitizeRelPath 把客户端给的相对路径规范化：
// 去掉盘符、绝对路径前缀、.. 段，逐段清理非法字符，最多保留 16 层。
func sanitizeRelPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimSpace(p)
	if len(p) > 1 && p[1] == ':' {
		p = p[2:]
	}
	p = strings.TrimLeft(p, "/")
	parts := strings.Split(p, "/")
	var out []string
	for _, seg := range parts {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		seg = sanitizeName(seg)
		out = append(out, seg)
	}
	if len(out) == 0 {
		return ""
	}
	if len(out) > 16 {
		out = out[len(out)-16:]
	}
	return strings.Join(out, "/")
}

func validTransferPath(rel string) bool {
	if rel == "" || len(rel) > maxRelativePathBytes {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || len(part) > maxPathSegmentBytes {
			return false
		}
	}
	return true
}

// resolveTarget 决定一个相对路径最终落在哪里，以及可以从哪个字节继续。
// size < 0 表示未知大小，此时不做续传判断。
func (a *App) resolveTarget(rel string, size int64) (string, int64) {
	return resolveTargetIn(a.saveDir, rel, size)
}

// resolveTargetIn 与 resolveTarget 相同，但落盘根目录由调用方给定。
func resolveTargetIn(base, rel string, size int64) (string, int64) {
	dst := filepath.Join(base, filepath.FromSlash(rel))
	tmp := dst + partialSuffix
	if size >= 0 {
		if st, err := os.Lstat(dst); err == nil {
			if st.Mode().IsRegular() && st.Size() == size {
				_ = os.Remove(tmp)
				return dst, size // 已经完整收过
			}
			if next, nextErr := uniqueUploadTarget(dst, rel); nextErr == nil {
				dst = next
			} else {
				dst = uniquePathRel(base, rel)
			}
		} else if partial, err := os.Lstat(tmp); err == nil {
			if partial.Mode().IsRegular() && partial.Size() < size {
				_ = os.MkdirAll(filepath.Dir(dst), 0o755)
				return dst, partial.Size()
			}
			// A stale partial at or above the new expected size cannot be resumed
			// safely. Preserve it and choose another final path.
			if next, nextErr := uniqueUploadTarget(dst, rel); nextErr == nil {
				dst = next
			} else {
				dst = uniquePathRel(base, rel)
			}
		}
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	return dst, 0
}

// uniquePathRel 与 uniquePath 相同，但保留子目录结构。
func uniquePathRel(dir, rel string) string {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	d := filepath.Dir(p)
	name := filepath.Base(p)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		q := filepath.Join(d, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(q); os.IsNotExist(err) {
			return q
		}
	}
	return filepath.Join(d, fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext))
}

func uniquePath(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext))
}

func urlEncode(s string) string {
	// 只编码非 ASCII 与少数保留字符，保留可读性
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteString(fmt.Sprintf("%%%02X", c))
		}
	}
	return b.String()
}
