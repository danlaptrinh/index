package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/indexnow"
	"homeproxy-reseller/internal/instantindexer"
	"homeproxy-reseller/internal/oneindexer"

	"github.com/jackc/pgx/v5/pgxpool"
)

type QueueHandler struct {
	pool     *pgxpool.Pool
	googleH  *GoogleIndexHandler
	iiClient *instantindexer.Client
	inClient *indexnow.Client
}

func NewQueueHandler(
	pool *pgxpool.Pool,
	googleH *GoogleIndexHandler,
	iiClient *instantindexer.Client,
	inClient *indexnow.Client,
) *QueueHandler {
	return &QueueHandler{
		pool:     pool,
		googleH:  googleH,
		iiClient: iiClient,
		inClient: inClient,
	}
}

type QueueJobDTO struct {
	ID             string    `json:"id"`
	Provider       string    `json:"provider"`
	TargetURL      string    `json:"targetUrl"`
	Status         string    `json:"status"`
	Attempts       int       `json:"attempts"`
	LastHTTPStatus int       `json:"lastHttpStatus"`
	LastMessage    string    `json:"lastMessage"`
	NextRunAt      time.Time `json:"nextRunAt"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func (h *QueueHandler) StartWorker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.processBatch(ctx)
			}
		}
	}()
}

type dueJob struct {
	id        string
	userID    string
	provider  string
	targetURL string
	options   json.RawMessage
	attempts  int
}

func (h *QueueHandler) processBatch(ctx context.Context) {
	rows, err := h.pool.Query(ctx, `
		WITH picked AS (
			SELECT id
			FROM index_queue_jobs
			WHERE status IN ('pending', 'quota_wait') AND next_run_at <= NOW()
			ORDER BY next_run_at ASC, created_at ASC
			LIMIT 10
			FOR UPDATE SKIP LOCKED
		)
		UPDATE index_queue_jobs j
		SET status = 'processing', attempts = j.attempts + 1, updated_at = NOW()
		FROM picked
		WHERE j.id = picked.id
		RETURNING j.id::text, j.user_id::text, j.provider, j.target_url, j.options, j.attempts
	`)
	if err != nil {
		return
	}

	var jobs []dueJob
	for rows.Next() {
		var j dueJob
		if scanErr := rows.Scan(&j.id, &j.userID, &j.provider, &j.targetURL, &j.options, &j.attempts); scanErr == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()

	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		h.executeJob(ctx, job)
	}
}

func (h *QueueHandler) executeJob(ctx context.Context, job dueJob) {
	var opts map[string]any
	_ = json.Unmarshal(job.options, &opts)

	switch job.provider {
	case "google":
		actionType, _ := opts["actionType"].(string)
		if actionType != "URL_DELETED" {
			actionType = "URL_UPDATED"
		}
		accEmail, code, msg, quotaExhausted, err := h.googleH.PublishWithRotation(ctx, job.userID, job.targetURL, actionType)
		if quotaExhausted {
			_, _ = h.pool.Exec(ctx, `
				UPDATE index_queue_jobs
				SET status = 'quota_wait', last_http_status = 429, last_message = $1,
				    next_run_at = NOW() + INTERVAL '1 hour', updated_at = NOW()
				WHERE id = $2::uuid
			`, msg, job.id)
			return
		}
		if err == nil && code >= 200 && code < 300 {
			doneMsg := msg
			if accEmail != "" {
				doneMsg = msg + " (" + accEmail + ")"
			}
			_, _ = h.pool.Exec(ctx, `
				UPDATE index_queue_jobs
				SET status = 'done', last_http_status = $1, last_message = $2, updated_at = NOW()
				WHERE id = $3::uuid
			`, code, doneMsg, job.id)
			return
		}
		h.markRetryOrFail(ctx, job, code, msg)

	case "instantindexer":
		project, _ := opts["project"].(string)
		instantFlag, _ := opts["instant"].(bool)
		res, code, err := h.iiClient.SubmitURLs(ctx, project, []string{job.targetURL}, instantFlag)
		if err == nil && res != nil {
			_, _ = h.pool.Exec(ctx, `
				UPDATE index_queue_jobs
				SET status = 'done', last_http_status = $1, last_message = $2, updated_at = NOW()
				WHERE id = $3::uuid
			`, code, res.Message, job.id)
			return
		}
		msg := "Lỗi InstantIndexer"
		if err != nil {
			msg = err.Error()
		}
		h.markRetryOrFail(ctx, job, code, msg)

	case "indexnow":
		host, _ := opts["host"].(string)
		apiKey, _ := opts["apiKey"].(string)
		keyLocation, _ := opts["keyLocation"].(string)
		engine, _ := opts["engine"].(string)
		res, err := h.inClient.Submit(ctx, engine, host, apiKey, keyLocation, []string{job.targetURL})
		if err == nil && res != nil {
			_, _ = h.pool.Exec(ctx, `
				UPDATE index_queue_jobs
				SET status = 'done', last_http_status = $1, last_message = $2, updated_at = NOW()
				WHERE id = $3::uuid
			`, res.HTTPStatus, res.Message, job.id)
			return
		}
		code := 502
		if res != nil && res.HTTPStatus > 0 {
			code = res.HTTPStatus
		}
		msg := "Lỗi IndexNow"
		if err != nil {
			msg = err.Error()
		}
		h.markRetryOrFail(ctx, job, code, msg)

	default:
		log.Printf("unknown queue provider %q for job %s", job.provider, job.id)
		_, _ = h.pool.Exec(ctx, `
			UPDATE index_queue_jobs SET status = 'failed', last_message = 'Provider không hợp lệ', updated_at = NOW()
			WHERE id = $1::uuid
		`, job.id)
	}
}

func (h *QueueHandler) markRetryOrFail(ctx context.Context, job dueJob, code int, msg string) {
	if job.attempts < 3 {
		_, _ = h.pool.Exec(ctx, `
			UPDATE index_queue_jobs
			SET status = 'pending', last_http_status = $1, last_message = $2,
			    next_run_at = NOW() + INTERVAL '5 minutes', updated_at = NOW()
			WHERE id = $3::uuid
		`, code, msg, job.id)
		return
	}
	_, _ = h.pool.Exec(ctx, `
		UPDATE index_queue_jobs
		SET status = 'failed', last_http_status = $1, last_message = $2, updated_at = NOW()
		WHERE id = $3::uuid
	`, code, msg, job.id)
}

func (h *QueueHandler) Enqueue(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		Provider  string         `json:"provider"`
		LinksText string         `json:"linksText"`
		Options   map[string]any `json:"options"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu đưa vào hàng đợi không hợp lệ")
		return
	}

	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider != "google" && provider != "instantindexer" && provider != "indexnow" {
		writeError(w, http.StatusBadRequest, "Provider hàng đợi phải là google, instantindexer hoặc indexnow")
		return
	}

	urls := oneindexer.ParseLinks(req.LinksText)
	if len(urls) == 0 {
		writeError(w, http.StatusBadRequest, "Cần ít nhất 1 URL hợp lệ")
		return
	}
	if len(urls) > 2000 {
		writeError(w, http.StatusBadRequest, "Mỗi lần đưa tối đa 2.000 URL vào hàng đợi")
		return
	}

	if req.Options == nil {
		req.Options = map[string]any{}
	}
	optBytes, _ := json.Marshal(req.Options)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể mở giao dịch hàng đợi")
		return
	}
	defer tx.Rollback(r.Context())

	for _, u := range urls {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO index_queue_jobs (user_id, provider, target_url, options, status)
			VALUES ($1::uuid, $2, $3, $4::jsonb, 'pending')
		`, claims.UserID, provider, u, string(optBytes)); err != nil {
			writeError(w, http.StatusInternalServerError, "Không thể thêm URL vào hàng đợi")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể lưu hàng đợi")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"queuedCount": len(urls),
	})
}

func (h *QueueHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var pending, quotaWait, done, failed int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			COUNT(*) FILTER (WHERE status IN ('pending', 'processing')),
			COUNT(*) FILTER (WHERE status = 'quota_wait'),
			COUNT(*) FILTER (WHERE status = 'done'),
			COUNT(*) FILTER (WHERE status = 'failed')
		FROM index_queue_jobs
		WHERE user_id = $1::uuid
	`, claims.UserID).Scan(&pending, &quotaWait, &done, &failed)

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, provider, target_url, status, attempts, last_http_status, last_message, next_run_at, created_at, updated_at
		FROM index_queue_jobs
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 100
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được danh sách hàng đợi")
		return
	}
	defer rows.Close()

	jobs := make([]QueueJobDTO, 0)
	for rows.Next() {
		var j QueueJobDTO
		if err := rows.Scan(
			&j.ID, &j.Provider, &j.TargetURL, &j.Status, &j.Attempts,
			&j.LastHTTPStatus, &j.LastMessage, &j.NextRunAt, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu hàng đợi")
			return
		}
		jobs = append(jobs, j)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"counts": map[string]int{
			"pending":   pending,
			"quotaWait": quotaWait,
			"done":      done,
			"failed":    failed,
		},
		"jobs": jobs,
	})
}

func (h *QueueHandler) RetryFailed(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE index_queue_jobs
		SET status = 'pending', attempts = 0, next_run_at = NOW(), updated_at = NOW()
		WHERE user_id = $1::uuid AND status IN ('failed', 'quota_wait')
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể thử lại các mục lỗi")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"retriedCount": tag.RowsAffected(),
	})
}

func (h *QueueHandler) ClearCompleted(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM index_queue_jobs WHERE user_id = $1::uuid AND status = 'done'
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể dọn các mục đã xong")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"deletedCount": tag.RowsAffected(),
	})
}
