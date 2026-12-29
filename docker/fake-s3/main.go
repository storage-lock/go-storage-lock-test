// 最小 S3 兼容服务，用于验证 storage-lock 的 S3 族存储实现。
//
// 只实现分布式锁测试真正用到的那部分 S3 API：
//
//	HEAD /{bucket}             → BucketExists
//	PUT  /{bucket}             → MakeBucket
//	PUT  /{bucket}/{key}       → PutObject（支持 If-None-Match / If-Match）
//	GET  /{bucket}/{key}       → GetObject
//	HEAD /{bucket}/{key}       → StatObject
//	DELETE /{bucket}/{key}     → RemoveObject
//	GET  /{bucket}?list-type=2 → ListObjectsV2
//
// 条件写是**原子**的（单把互斥锁保护），这正是被测实现所依赖的语义：
// If-None-Match: * 只有在对象不存在时写入；If-Match: <etag> 只有 ETag 匹配时覆盖。
// 不符合条件时返回 S3 标准的 412 PreconditionFailed。
//
// 这是测试替身，不是生产服务器：不做鉴权、不做分片、不做版本控制。
package main

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type object struct {
	data  []byte
	etag  string
	mtime time.Time
}

type store struct {
	mu      sync.RWMutex
	buckets map[string]map[string]*object
}

func newStore() *store { return &store{buckets: map[string]map[string]*object{}} }

func etagOf(b []byte) string {
	sum := md5.Sum(b)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// listenAddr 默认只绑回环地址 127.0.0.1:9000（本仓红线：测试替身不得对公网监听）；
// 需要换端口时用环境变量 FAKE_S3_ADDR（例如外接 docker 网络时设 0.0.0.0:9000）。
func listenAddr() string {
	if v := os.Getenv("FAKE_S3_ADDR"); v != "" {
		return v
	}
	return "127.0.0.1:9000"
}

func main() {
	s := newStore()
	addr := listenAddr()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.EscapedPath()
		log.Printf("REQ %s %s host=%s list=%s", r.Method, path, r.Host, r.URL.Query().Get("list-type"))
		// list-type=2 列表请求
		if r.URL.Query().Get("list-type") == "2" {
			s.list(w, r)
			return
		}
		bucket, key, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
		bucket, _ = url.PathUnescape(bucket)
		key, _ = url.PathUnescape(key)

		switch {
		case key == "" && r.Method == http.MethodHead:
			s.bucketExists(w, bucket)
		case key == "" && r.Method == http.MethodPut:
			s.makeBucket(w, bucket)
		case r.Method == http.MethodPut:
			s.put(w, r, bucket, key)
		case r.Method == http.MethodGet:
			s.get(w, bucket, key)
		case r.Method == http.MethodHead:
			s.stat(w, bucket, key)
		case r.Method == http.MethodDelete:
			s.remove(w, bucket, key)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	log.Printf("fake-s3 listening on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}

// readBody 读取请求体，处理 AWS V4 流式签名（aws-chunked）编码。
//
// minio-go 上传时默认用 Content-Encoding: aws-chunked：每一块形如
//
//	<hex 长度>;chunk-signature=<sig>\r\n<数据>\r\n
//
// 最后一块长度是 0。这里按块解码拼回原始内容，否则拿到的是被签名元数据污染的数据。
func readBody(r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(r.Header.Get("Content-Encoding"), "aws-chunked") {
		return raw, nil
	}
	var out []byte
	for len(raw) > 0 {
		nl := strings.IndexByte(string(raw), '\n')
		if nl < 0 {
			break
		}
		line := strings.TrimSpace(string(raw[:nl]))
		raw = raw[nl+1:]
		sizeStr, _, _ := strings.Cut(line, ";")
		n, perr := strconv.ParseInt(strings.TrimSpace(sizeStr), 16, 64)
		if perr != nil {
			return nil, perr
		}
		if n == 0 {
			break
		}
		if int64(len(raw)) < n {
			return nil, fmt.Errorf("truncated chunk: want %d have %d", n, len(raw))
		}
		out = append(out, raw[:n]...)
		raw = raw[n:]
		// 跳过块尾的 \r\n
		for len(raw) > 0 && (raw[0] == '\r' || raw[0] == '\n') {
			raw = raw[1:]
		}
	}
	return out, nil
}

func (s *store) bucketExists(w http.ResponseWriter, bucket string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.buckets[bucket]; !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *store) makeBucket(w http.ResponseWriter, bucket string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.buckets[bucket]; ok {
		w.WriteHeader(http.StatusOK)
		return
	}
	s.buckets[bucket] = map[string]*object{}
	w.WriteHeader(http.StatusOK)
}

func (s *store) put(w http.ResponseWriter, r *http.Request, bucket, key string) {
	data, err := readBody(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	etag := etagOf(data)
	ifNone := r.Header.Get("If-None-Match")
	ifMatch := r.Header.Get("If-Match")

	// 关键：条件判断与写入在同一个临界区内完成，保证原子性。
	s.mu.Lock()
	defer s.mu.Unlock()
	objs, ok := s.buckets[bucket]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	cur, exists := objs[key]

	if ifNone == "*" && exists {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if ifMatch != "" {
		if !exists || cur.etag != ifMatch {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
	}
	objs[key] = &object{data: data, etag: etag, mtime: time.Now().UTC()}
	w.Header().Set("ETag", etag)
	w.WriteHeader(http.StatusOK)
}

func (s *store) get(w http.ResponseWriter, bucket, key string) {
	s.mu.RLock()
	objs, ok := s.buckets[bucket]
	var ob *object
	if ok {
		ob = objs[key]
	}
	s.mu.RUnlock()
	if ob == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("ETag", ob.etag)
	w.Header().Set("Last-Modified", ob.mtime.Format(http.TimeFormat))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(ob.data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(ob.data)
}

func (s *store) stat(w http.ResponseWriter, bucket, key string) {
	s.mu.RLock()
	objs, ok := s.buckets[bucket]
	var ob *object
	if ok {
		ob = objs[key]
	}
	s.mu.RUnlock()
	if ob == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("ETag", ob.etag)
	w.Header().Set("Content-Length", strconv.Itoa(len(ob.data)))
	w.Header().Set("Last-Modified", ob.mtime.Format(http.TimeFormat))
	w.WriteHeader(http.StatusOK)
}

func (s *store) remove(w http.ResponseWriter, bucket, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if objs, ok := s.buckets[bucket]; ok {
		delete(objs, key)
	}
	w.WriteHeader(http.StatusNoContent)
}

// list 返回 ListObjectsV2 的 XML（minio-go 需要它来实现 List）。
func (s *store) list(w http.ResponseWriter, r *http.Request) {
	// 路径可能是 /{bucket} 或 /{bucket}/：去掉尾部斜杠再取 bucket 名。
	bucket, _ := url.PathUnescape(strings.Trim(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/"))
	prefix := r.URL.Query().Get("prefix")

	s.mu.RLock()
	defer s.mu.RUnlock()
	objs, ok := s.buckets[bucket]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><Name>%s</Name><Prefix>%s</Prefix><KeyCount>0</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated>`, bucket, prefix)
	for k, ob := range objs {
		if prefix != "" && !strings.HasPrefix(k, prefix) {
			continue
		}
		fmt.Fprintf(w, `<Contents><Key>%s</Key><Size>%d</Size><ETag>%s</ETag><LastModified>%s</LastModified></Contents>`,
			k, len(ob.data), ob.etag, ob.mtime.Format(time.RFC3339Nano))
	}
	fmt.Fprint(w, `</ListBucketResult>`)
}
