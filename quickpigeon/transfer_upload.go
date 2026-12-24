package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	maxUploadMultipartOverhead int64 = 8 << 20
	maxUploadTimeout                 = 2 * time.Hour
	maxOfferBodyTimeout              = 30 * time.Second
	maxUploadChunkBytes        int64 = 16 << 20
)

var (
	errUploadConflict = errors.New("upload offset or target changed; request a fresh offer")
	errUploadTooLarge = errors.New("upload body exceeds the accepted file size or request limit")
	errUploadPath     = errors.New("relative upload path exceeds length limits or is invalid")
)

func scheduleBodyClose(body io.Closer, after time.Duration) (<-chan struct{}, func()) {
	expired := make(chan struct{})
	timer := time.AfterFunc(after, func() {
		close(expired)
		_ = body.Close()
	})
	return expired, func() { timer.Stop() }
}

func uploadRequestLimit(off *Offer) int64 {
	var total int64
	for _, file := range off.Files {
		if file.Size < 0 || file.Size > maxOfferTotalBytes-total {
			return maxOfferTotalBytes + maxUploadMultipartOverhead
		}
		total += file.Size
	}
	return total + maxUploadMultipartOverhead
}

func writeUploadError(w http.ResponseWriter, err error, timeout <-chan struct{}) {
	status := http.StatusInternalServerError
	var maxBytesErr *http.MaxBytesError
	switch {
	case isClosed(timeout):
		status = http.StatusRequestTimeout
	case errors.Is(err, errUploadTooLarge), errors.As(err, &maxBytesErr):
		status = http.StatusRequestEntityTooLarge
	case errors.Is(err, errUploadConflict):
		status = http.StatusConflict
	case errors.Is(err, errUploadPath):
		status = http.StatusBadRequest
	}
	writeErr(w, status, err.Error())
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func uploadTargetExists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func uniqueUploadTarget(dst, rel string) (string, error) {
	dir := filepath.Dir(dst)
	name := filepath.Base(dst)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		candidateName := fmt.Sprintf("%s (%d)%s", base, i, ext)
		candidateRel := filepath.ToSlash(filepath.Join(filepath.Dir(filepath.FromSlash(rel)), candidateName))
		if len(candidateName) > maxPathSegmentBytes || !validTransferPath(candidateRel) {
			return "", fmt.Errorf("无法安全生成不冲突的文件名")
		}
		candidate := filepath.Join(dir, candidateName)
		finalExists, err := uploadTargetExists(candidate)
		if err != nil {
			return "", err
		}
		partialExists, err := uploadTargetExists(candidate + partialSuffix)
		if err != nil {
			return "", err
		}
		if !finalExists && !partialExists {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("无法找到可用的重名文件路径")
}

type uploadFileWriter struct {
	file *os.File
	err  error
}

func (w *uploadFileWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	if err != nil {
		w.err = err
	}
	return n, err
}

// saveResult 是单个文件的落盘结果。
type saveResult struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Rel     string `json:"path"`
	Resumed bool   `json:"resumed"`
	Pending bool   `json:"pending,omitempty"` // 分块传输中，文件尚未落定
}

// saveStream 把一段字节流写入目标位置，支持从已收字节数续传。
// 数据不完整或中断时保留 .qpdownloading 临时文件，并返回错误（客户端可据此续传）。
func (a *App) saveStream(off *Offer, rel string, body io.Reader, fromName, host, offsetHeader string,
	chunked, final bool) (*saveResult, error) {
	rel = sanitizeRelPath(rel)
	if !validTransferPath(rel) {
		return nil, errUploadPath
	}

	ti, known := off.lookTarget(rel)
	if !known {
		// 兼容未协商的老客户端：按名字现算一个落点
		dst, o0 := a.resolveTarget(rel, -1)
		ti = targetInfo{Dst: dst, Offset: o0, Expected: -1}
	}
	unlockTarget := a.lockTarget(ti.Dst)
	defer func() {
		if unlockTarget != nil {
			unlockTarget()
		}
	}()

	// Offers can be prepared concurrently before any upload has created its final
	// file. Recheck under the target lock so a later request cannot overwrite it.
	for {
		info, err := os.Lstat(ti.Dst)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("无法检查目标文件: %v", err)
			}
			break
		}
		if info.Mode().IsRegular() && ti.Expected >= 0 && info.Size() == ti.Expected {
			return &saveResult{Name: filepath.Base(ti.Dst), Size: info.Size(), Rel: rel, Resumed: true}, nil
		}
		next, err := uniqueUploadTarget(ti.Dst, rel)
		if err != nil {
			return nil, fmt.Errorf("无法避开已有文件: %v", err)
		}
		unlockTarget()
		ti.Dst = next
		unlockTarget = a.lockTarget(ti.Dst)
	}
	if err := os.MkdirAll(filepath.Dir(ti.Dst), 0o755); err != nil {
		return nil, fmt.Errorf("无法创建目录: %v", err)
	}
	tmp := ti.Dst + partialSuffix

	// 客户端可显式声明续传起点，否则使用协商结果
	start := ti.Offset
	explicitOffset := strings.TrimSpace(offsetHeader) != ""
	if explicitOffset {
		n, err := strconv.ParseInt(strings.TrimSpace(offsetHeader), 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%w: offset is invalid", errUploadConflict)
		}
		start = n
	}
	if start < 0 || (ti.Expected >= 0 && start > ti.Expected) {
		return nil, fmt.Errorf("%w: offset exceeds expected file size", errUploadConflict)
	}
	partial, err := os.Lstat(tmp)
	if err == nil {
		if !partial.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: partial target is not a regular file", errUploadConflict)
		}
		if ti.Expected >= 0 && partial.Size() > ti.Expected {
			return nil, fmt.Errorf("%w: partial file exceeds expected size", errUploadConflict)
		}
		if explicitOffset && partial.Size() != start {
			return nil, fmt.Errorf("%w: offset does not match partial size", errUploadConflict)
		}
		if !explicitOffset {
			start = partial.Size()
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("无法检查临时文件: %v", err)
	} else if explicitOffset && start > 0 {
		return nil, fmt.Errorf("%w: partial file is missing", errUploadConflict)
	} else if !explicitOffset {
		start = 0
	}

	flags := os.O_CREATE | os.O_WRONLY
	if start > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(tmp, flags, 0o644)
	if err != nil {
		return nil, fmt.Errorf("无法写入文件: %v", err)
	}
	limit := maxOfferTotalBytes - start
	if ti.Expected >= 0 {
		limit = ti.Expected - start
	}
	if chunked && limit > maxUploadChunkBytes {
		limit = maxUploadChunkBytes
	}
	fileWriter := &uploadFileWriter{file: f}
	n, copyErr := io.Copy(fileWriter, io.LimitReader(body, limit+1))
	if n > limit {
		truncateErr := f.Truncate(start)
		syncErr := f.Sync()
		closeErr := f.Close()
		if truncateErr != nil {
			return nil, fmt.Errorf("请求超限，且无法回滚临时文件: %v", truncateErr)
		}
		if syncErr != nil {
			return nil, fmt.Errorf("请求超限，且无法同步临时文件: %v", syncErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("请求超限，且无法关闭临时文件: %v", closeErr)
		}
		return nil, errUploadTooLarge
	}
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		if fileWriter.err != nil {
			return nil, fmt.Errorf("写入临时文件失败（已保留断点）: %w", fileWriter.err)
		}
		var maxBytesErr *http.MaxBytesError
		if errors.As(copyErr, &maxBytesErr) {
			return nil, copyErr
		}
		return nil, fmt.Errorf("传输中断（已保留断点，重发可继续）: %v", copyErr)
	}
	if syncErr != nil {
		return nil, fmt.Errorf("同步临时文件失败（已保留断点）: %v", syncErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("关闭临时文件失败（已保留断点）: %v", closeErr)
	}
	if chunked && !final {
		// 分块传输的中间块：先留在临时文件里，等最后一块再落定
		return &saveResult{Name: filepath.Base(ti.Dst), Size: start + n, Rel: rel, Resumed: start > 0, Pending: true}, nil
	}
	if ti.Expected >= 0 && start+n != ti.Expected {
		return nil, fmt.Errorf("文件未收完（%d/%d 字节），已保留断点，重新发送可续传", start+n, ti.Expected)
	}
	if _, err := os.Lstat(ti.Dst); err == nil {
		return nil, fmt.Errorf("%w: destination appeared before finalization", errUploadConflict)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("无法检查目标文件: %v", err)
	}
	if err := os.Rename(tmp, ti.Dst); err != nil {
		return nil, fmt.Errorf("保存文件失败: %v", err)
	}

	rec := &FileRec{
		ID:   randID(6),
		Name: filepath.Base(ti.Dst),
		Size: start + n,
		From: fromName,
		IP:   host,
		Time: time.Now().Unix(),
		Path: ti.Dst,
	}
	a.filesMu.Lock()
	a.files = append(a.files, rec)
	a.filesMu.Unlock()

	return &saveResult{Name: rec.Name, Size: rec.Size, Rel: rel, Resumed: start > 0}, nil
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}

	// 必须先经过 /api/offer 协商并被接受，避免任意网页直接写入文件
	offerID := r.URL.Query().Get("offer")
	if offerID == "" {
		writeErr(w, 403, "缺少传输请求（offer），请通过快鸽客户端发送")
		return
	}
	off, ok := a.getOffer(offerID)
	if !ok {
		writeErr(w, 400, "传输请求不存在")
		return
	}
	if off.getStatus() != "accepted" {
		writeErr(w, 403, "对方未接受此次传输")
		return
	}
	if !a.beginUpload() {
		writeErr(w, http.StatusTooManyRequests, "并发上传已达上限，请稍后重试")
		return
	}
	defer a.endUpload()
	requestLimit := uploadRequestLimit(off)
	if r.ContentLength > requestLimit {
		writeErr(w, http.StatusRequestEntityTooLarge, "上传请求超过已协商的请求体上限")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, requestLimit)
	bodyTimedOut, stopBodyTimer := scheduleBodyClose(r.Body, maxUploadTimeout)
	defer stopBodyTimer()

	fromName := r.Header.Get("X-QP-Name")
	if u, err := url.QueryUnescape(fromName); err == nil && strings.TrimSpace(u) != "" {
		fromName = strings.TrimSpace(u)
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if fromName == "" {
		fromName = host
	}
	if off.FromName != "" {
		fromName = off.FromName
	}

	ct := r.Header.Get("Content-Type")
	relHeader := r.Header.Get("X-QP-Rel")
	if u, err := url.QueryUnescape(relHeader); err == nil {
		relHeader = u
	}

	// 原始流模式：一次一个文件，请求体就是文件内容（大文件零拷贝、无临时中转）
	if relHeader != "" && !strings.HasPrefix(ct, "multipart/") {
		res, err := a.saveStream(off, relHeader, r.Body, fromName, host, r.Header.Get("X-QP-Offset"),
			r.Header.Get("X-QP-Chunked") == "1", r.Header.Get("X-QP-Final") == "1")
		if err != nil {
			writeUploadError(w, err, bodyTimedOut)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "files": []*saveResult{res}})
		return
	}

	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, "请求格式错误: "+err.Error())
		return
	}

	saved := make([]*saveResult, 0, 4)
	parts := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeUploadError(w, fmt.Errorf("读取上传数据失败: %w", err), bodyTimedOut)
			return
		}
		parts++
		if parts > maxOfferFiles {
			writeErr(w, http.StatusRequestEntityTooLarge, "multipart 文件数超过上限")
			return
		}
		if part.FileName() == "" {
			_ = part.Close()
			continue
		}

		// 相对路径优先取 part 头，其次请求头，最后退回文件名
		rel := part.Header.Get("X-QP-Path")
		if rel == "" {
			rel = relHeader
		}
		if rel == "" {
			rel = part.FileName()
		}
		if u, err := url.QueryUnescape(rel); err == nil {
			rel = u
		}
		if rel == "" || sanitizeRelPath(rel) == "" {
			rel = part.FileName()
		}

		offsetHdr := part.Header.Get("X-QP-Offset")
		if offsetHdr == "" && relHeader != "" {
			offsetHdr = r.Header.Get("X-QP-Offset")
		}

		res, err := a.saveStream(off, rel, part, fromName, host, offsetHdr, false, true)
		_ = part.Close()
		if err != nil {
			writeUploadError(w, err, bodyTimedOut)
			return
		}
		saved = append(saved, res)
	}

	if len(saved) == 0 {
		writeErr(w, 400, "没有收到文件")
		return
	}
	writeJSON(w, map[string]any{"ok": true, "files": saved})
}
