// Package httpapi 提供 HTTP API 层：路由、中间件与处理器。
package httpapi

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"time"

	"task232-tonereview/internal/service"
)

// frontendFiles embeds the small review page so the service remains a
// self-contained Web application in the container.
//
//go:embed web/*
var frontendFiles embed.FS

// Server 持有服务与路由。
type Server struct {
	svc  *service.Service
	addr string
	db   string
	mux  *http.ServeMux
}

// New 构造 HTTP 服务。
func New(svc *service.Service, addr, db string) *Server {
	s := &Server{svc: svc, addr: addr, db: db, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Start 启动 HTTP 服务（阻塞）。
func (s *Server) Start() error {
	srv := &http.Server{
		Addr:              s.addr,
		Handler:           s.withMiddleware(s.mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return srv.ListenAndServe()
}

// routes 注册全部 API 路由（统一 /api 前缀）。
func (s *Server) routes() {
	frontend, err := fs.Sub(frontendFiles, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServer(http.FS(frontend)))
	// 批次
	s.mux.HandleFunc("POST /api/batches", s.handleCreateBatch)
	s.mux.HandleFunc("GET /api/batches", s.handleListBatches)
	s.mux.HandleFunc("GET /api/batches/{id}", s.handleGetBatch)
	s.mux.HandleFunc("PATCH /api/batches/{id}/status", s.handleTransitionBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/archive", s.handleArchiveBatch)
	s.mux.HandleFunc("GET /api/batches/{id}/stats", s.handleBatchStats)
	// 说话人
	s.mux.HandleFunc("POST /api/batches/{id}/speakers", s.handleCreateSpeaker)
	s.mux.HandleFunc("GET /api/batches/{id}/speakers", s.handleListSpeakers)
	s.mux.HandleFunc("POST /api/speakers/{id}/baseline/recompute", s.handleRecomputeBaseline)
	// 片段
	s.mux.HandleFunc("POST /api/batches/{id}/utterances", s.handleCreateUtterance)
	s.mux.HandleFunc("GET /api/batches/{id}/utterances", s.handleListUtterances)
	s.mux.HandleFunc("GET /api/utterances/{id}", s.handleGetUtterance)
	s.mux.HandleFunc("PATCH /api/utterances/{id}/status", s.handleTransitionUtterance)
	s.mux.HandleFunc("POST /api/utterances/{id}/f0", s.handleSaveF0)
	// 归一化
	s.mux.HandleFunc("POST /api/batches/{id}/normalize", s.handleNormalizeBatch)
	s.mux.HandleFunc("GET /api/utterances/{id}/normalized", s.handleNormalized)
	// 对立
	s.mux.HandleFunc("POST /api/batches/{id}/oppositions/generate", s.handleGenerateOppositions)
	s.mux.HandleFunc("GET /api/batches/{id}/oppositions", s.handleListOppositions)
	s.mux.HandleFunc("GET /api/oppositions/{id}", s.handleGetOpposition)
	s.mux.HandleFunc("POST /api/oppositions/{id}/rule", s.handleRuleOpposition)
	// 版本
	s.mux.HandleFunc("POST /api/batches/{id}/versions", s.handleCreateVersion)
	s.mux.HandleFunc("GET /api/batches/{id}/versions", s.handleListVersions)
	s.mux.HandleFunc("GET /api/versions/{id}", s.handleGetVersion)
	s.mux.HandleFunc("POST /api/versions/{id}/freeze", s.handleFreezeVersion)
	s.mux.HandleFunc("POST /api/versions/{id}/supersede", s.handleSupersedeVersion)
	// 健康
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
}

// withMiddleware 统一日志、恢复与 JSON 头。
func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeJSON(sw, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start))
		}()
		next.ServeHTTP(sw, r)
	})
}

// statusWriter 记录响应状态码。
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// pathID 从请求路径取 {id} 参数并解析为 int64。
func pathID(r *http.Request, key string) (int64, error) {
	return parseID(r.PathValue(key))
}

func parseID(s string) (int64, error) {
	var id int64
	_, err := fmtSscan(s, &id)
	return id, err
}

// decodeJSON 解析请求体并限制大小。
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
