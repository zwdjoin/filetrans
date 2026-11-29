package main

import (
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
	if rel == "" {
		return nil, fmt.Errorf("文件名无效")
	}

	ti, known := off.lookTarget(rel)
	if !known {
		// 兼容未协商的老客户端：按名字现算一个落点
		dst, o0 := a.resolveTarget(rel, -1)
		ti = targetInfo{Dst: dst, Offset: o0, Expected: -1}
	}
	if err := os.MkdirAll(filepath.Dir(ti.Dst), 0o755); err != nil {
		return nil, fmt.Errorf("无法创建目录: %v", err)
	}
	tmp := ti.Dst + partialSuffix

	// 客户端可显式声明续传起点，否则使用协商结果
	start := ti.Offset
	if v := strings.TrimSpace(offsetHeader); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			start = n
		}
	}
	if start > 0 {
		if st, err := os.Stat(tmp); err != nil || st.Size() != start {
			start = 0 // 断点已失效，从头开始
		}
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
	n, cerr := io.Copy(f, body)
	_ = f.Sync()
	f.Close()
	if cerr != nil {
		return nil, fmt.Errorf("传输中断（已保留断点，重发可继续）: %v", cerr)
	}
	if chunked && !final {
		// 分块传输的中间块：先留在临时文件里，等最后一块再落定
		return &saveResult{Name: filepath.Base(ti.Dst), Size: start + n, Rel: rel, Resumed: start > 0, Pending: true}, nil
	}
	if ti.Expected >= 0 && start+n != ti.Expected {
		return nil, fmt.Errorf("文件未收完（%d/%d 字节），已保留断点，重新发送可续传", start+n, ti.Expected)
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
			writeErr(w, 500, err.Error())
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
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, 400, "读取上传数据失败: "+err.Error())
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
			writeErr(w, 500, err.Error())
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
