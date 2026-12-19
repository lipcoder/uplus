package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
)

// optimize 是给移动端 / Cloudflare 准备的传输优化中间件：
//   - 缓冲 JSON 响应，按 Accept-Encoding 做 gzip 压缩（OkHttp、URLSession 默认都会解压）；
//   - 对 GET 200 响应生成 ETag，客户端带 If-None-Match 且内容没变时返回 304，不传正文。
//
// 所有接口的响应都很小（十几 KB 以内），整包缓冲不会带来内存问题，还能顺便设置准确的 Content-Length。
func optimize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &bufferedResponse{header: make(http.Header)}
		rec.header.Set("Vary", "Accept-Encoding")
		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		body := rec.body.Bytes()

		if r.Method == http.MethodGet && status == http.StatusOK {
			sum := sha256.Sum256(body)
			etag := `"` + hex.EncodeToString(sum[:12]) + `"`
			rec.header.Set("ETag", etag)
			if etagMatches(r.Header.Get("If-None-Match"), etag) {
				rec.header.Del("Content-Length")
				copyHeader(w.Header(), rec.header)
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}

		if acceptsGzip(r.Header.Get("Accept-Encoding")) && len(body) > 0 && status != http.StatusNotModified {
			var compressed bytes.Buffer
			gz := gzip.NewWriter(&compressed)
			_, _ = gz.Write(body)
			_ = gz.Close()
			body = compressed.Bytes()
			rec.header.Set("Content-Encoding", "gzip")
		}

		rec.header.Set("Content-Length", strconv.Itoa(len(body)))
		copyHeader(w.Header(), rec.header)
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
	})
}

// bufferedResponse 在内存里收集 handler 的输出，等 optimize 处理完再写回真正的 ResponseWriter。
type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponse) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

func copyHeader(dst, src http.Header) {
	for key, values := range src {
		dst[key] = append([]string(nil), values...)
	}
}

func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		encoding := strings.SplitN(part, ";", 2)[0]
		if strings.EqualFold(strings.TrimSpace(encoding), "gzip") {
			// 明确拒绝（q=0）时不压缩。
			if idx := strings.Index(part, "q="); idx >= 0 {
				if q, err := strconv.ParseFloat(strings.TrimSpace(part[idx+2:]), 64); err == nil && q <= 0 {
					continue
				}
			}
			return true
		}
	}
	return false
}

// etagMatches 实现 If-None-Match 的常见形式：多个值、W/ 弱校验和 *。
func etagMatches(header, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == etag {
			return true
		}
	}
	return false
}
